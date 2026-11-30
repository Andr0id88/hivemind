package sweep

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/brain/commit"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

const flakyNote = "---\nname: flaky\ndescription: 'CI races'\n---\n\n# Flaky\n\nTestCancel races on CI.\n\nRerun the failed job.\n"

// gitVault makes the sweeper's vault a git repository holding flaky.md,
// everything committed, and the session already swept: a Tick then only
// applies.
func gitVault(t *testing.T, s *Sweeper, st *fakeStore) string {
	t.Helper()
	v, err := s.Vault()
	if err != nil {
		t.Fatal(err)
	}
	root := v.Root
	os.WriteFile(filepath.Join(root, "flaky.md"), []byte(flakyNote), 0o644)
	git(t, root, "init", "-q", "-b", "main")
	git(t, root, "config", "user.email", "t@example.com")
	git(t, root, "config", "user.name", "T")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "base")
	st.ss = nil
	return root
}

const sid = "0123456789abcdef"

// seed adds pending candidates, as Check and finish leave them.
func seed(t *testing.T, s *Sweeper, cs ...*Candidate) {
	t.Helper()
	err := s.State.Update(func(x *State) error {
		for i, c := range cs {
			c.Agent, c.Session, c.State = "claude", sid, "pending"
			c.Created = now.Add(-time.Duration(len(cs)-i) * time.Minute)
			if c.Type == "" {
				c.Type = "feedback"
			}
			c.ID = CandidateID(sid, c.Slug, c.Body)
			x.Candidates = append(x.Candidates, c)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func cand(t *testing.T, s *Sweeper, slug string) *Candidate {
	t.Helper()
	st, err := s.State.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Candidates {
		if c.Slug == slug {
			return c
		}
	}
	t.Fatalf("no candidate %s", slug)
	return nil
}

func read(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, rel))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// keepsLines is whether every non-blank line of old is in new, in order.
func keepsLines(old, new string) bool {
	nl := strings.Split(new, "\n")
	j := 0
	for _, l := range strings.Split(old, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		for j < len(nl) && nl[j] != l {
			j++
		}
		if j == len(nl) {
			return false
		}
		j++
	}
	return true
}

func TestApplyWritesAndCommitsANewNote(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	due := st.ss
	root := gitVault(t, s, st)
	st.ss = due // the session is due: Tick reads it, then applies
	tick(t, s)
	c := cand(t, s, "rerun-ci")
	head := git(t, root, "rev-parse", "HEAD")
	if c.State != "applied" || c.Commit != head || c.Path != "rerun-ci.md" || !c.AppliedAt.Equal(now) || c.Appended {
		t.Fatalf("%+v", c)
	}
	if msg := git(t, root, "log", "-1", "--format=%B"); msg != "brain: add rerun-ci (session s1)" {
		t.Fatalf("message %q", msg)
	}
	if files := git(t, root, "show", "--name-only", "--format=", "HEAD"); files != "MEMORY.md\nrerun-ci.md" {
		t.Fatalf("committed %q", files)
	}
	if !strings.Contains(read(t, root, "MEMORY.md"), "- [rerun-ci](rerun-ci.md) — Rerun CI on races") {
		t.Fatal("the index line is added")
	}
	if out := git(t, root, "status", "--porcelain"); out != "" {
		t.Fatalf("left behind: %q", out)
	}
	// Applied once: the next Tick, with nothing due, leaves it alone.
	tick(t, s)
	if git(t, root, "rev-parse", "HEAD") != head || cand(t, s, "rerun-ci").State != "applied" {
		t.Fatal("applied twice")
	}
}

func TestApplyMediumAndDropLow(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	s.State.Update(func(x *State) error {
		x.Sessions[Key("claude", sid)] = &Session{Agent: "claude", ID: sid, Status: "done", Found: 2}
		return nil
	})
	seed(t, s,
		&Candidate{Action: "new", Slug: "mid", Description: "Medium fact", Body: "m", Confidence: "medium"},
		&Candidate{Action: "new", Slug: "weak", Description: "Weak fact", Body: "w", Confidence: "low"})
	tick(t, s)
	if c := cand(t, s, "mid"); c.State != "applied" || c.Commit == "" {
		t.Fatalf("medium is applied: %+v", c)
	}
	if c := cand(t, s, "weak"); c.State != "dropped" || c.Commit != "" || c.Path != "" {
		t.Fatalf("low is dropped: %+v", c)
	}
	if _, err := os.Stat(filepath.Join(root, "weak.md")); err == nil {
		t.Fatal("a low-confidence note is never written")
	}
	x, _ := s.State.Read()
	if ss := x.Sessions[Key("claude", sid)]; ss.Dropped != 1 || ss.Found != 1 || ss.Status != "done" || ss.DropReasons["low-confidence"] != 1 {
		t.Fatalf("counted in the session's dropped: %+v", ss)
	}
}

func checkAppend(t *testing.T, s *Sweeper, root, slug string) string {
	t.Helper()
	c := cand(t, s, slug)
	got := read(t, root, "flaky.md")
	if c.State != "applied" || !c.Appended || c.Path != "flaky.md" || c.Commit != git(t, root, "rev-parse", "HEAD") {
		t.Fatalf("%+v", c)
	}
	if !keepsLines(flakyNote, got) {
		t.Fatalf("an old line was lost or moved:\n%s", got)
	}
	if !strings.HasPrefix(got, flakyNote) {
		t.Fatalf("the new text goes below the old:\n%s", got)
	}
	if msg := git(t, root, "log", "-1", "--format=%B"); msg != "brain: append "+slug+" (session 01234567)" {
		t.Fatalf("message %q", msg)
	}
	if files := git(t, root, "show", "--name-only", "--format=", "HEAD"); files != "flaky.md" {
		t.Fatalf("committed %q", files)
	}
	return got
}

// A model's rewrite of a note is not applied: only its new paragraphs go
// below the note as it is.
func TestApplyAppendsAModelUpdate(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	seed(t, s, &Candidate{Action: "update", Slug: "flaky", Target: "flaky.md", Description: "CI races",
		Body: "# Flaky\n\nTestCancel   races on   CI.\n\nRerun the failed job, then tag on green.", Why: "Tags on red ship a race.", Confidence: "high"})
	tick(t, s)
	got := checkAppend(t, s, root, "flaky")
	add := strings.TrimPrefix(got, flakyNote)
	if add != "\nRerun the failed job, then tag on green.\n\n**Why:** Tags on red ship a race.\n" {
		t.Fatalf("only the new paragraphs are added: %q", add)
	}
}

// A model's update that adds one bullet to a list appends that bullet
// alone, not the list again.
func TestApplyAppendsOnlyTheNewLinesOfAModelUpdate(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	old := "---\nname: list\ndescription: 'A list'\n---\n\n- a\n- b\n- c\n"
	os.WriteFile(filepath.Join(root, "list.md"), []byte(old), 0o644)
	git(t, root, "add", "list.md")
	git(t, root, "commit", "-q", "-m", "list")
	seed(t, s, &Candidate{Action: "update", Slug: "list", Target: "list.md", Description: "A list", Body: "- a\n-   B\n- c\n- new", Confidence: "high"})
	tick(t, s)
	if c := cand(t, s, "list"); c.State != "applied" || c.Commit == "" {
		t.Fatalf("%+v", c)
	}
	if got := read(t, root, "list.md"); got != old+"\n- new\n" {
		t.Fatalf("only the new line is added: %q", got)
	}
}

// Structure the note already has is not taken out of what is new: a code
// block keeps its fences, a "**Why:**" line its label.
func TestNewLinesKeepsStructure(t *testing.T) {
	for _, tc := range []struct{ name, note, update, want string }{
		{"list", "- a\n- b\n- c\n", "- a\n-   B\n- c\n- new", "- new"},
		{"fence", "# N\n\nRun:\n\n```bash\nkubectl get pods\n```\n", "Also:\n\n```bash\nkubectl get nodes\n```",
			"Also:\n\n```bash\nkubectl get nodes\n```"},
		{"fence with a blank line", "```\na\n```\n", "```\na\n\nb\n```", "```\na\n\nb\n```"},
		{"why", "Fact one.\n\n**Why:**\nreason one\n", "Fact one.\n\n**Why:**\nreason two", "**Why:**\nreason two"},
		{"repeated in the update", "x\n", "---\nfirst\n\n---\nsecond", "---\nfirst\n\n---\nsecond"},
		{"nothing new", "Fact one.\n\n- a\n- b\n", "fact ONE.\n\n- a\n- b", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := strings.Join(newLines(tc.note, tc.update), "\n\n"); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestApplyAppendsAConvertedNearDuplicate(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	seed(t, s, &Candidate{Action: "update", Converted: true, Slug: "cancel-race", Target: "flaky.md", Description: "TestCancel races",
		Body: "The race is the TempDir cleanup.", How: "Rerun the failed job.", Confidence: "high"})
	tick(t, s)
	add := strings.TrimPrefix(checkAppend(t, s, root, "cancel-race"), flakyNote)
	if add != "\nThe race is the TempDir cleanup.\n\n**How to apply:** Rerun the failed job.\n" {
		t.Fatalf("%q", add)
	}
}

func TestApplyNothingNewIsAppliedWithoutACommit(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	head := git(t, root, "rev-parse", "HEAD")
	seed(t, s, &Candidate{Action: "update", Slug: "flaky", Target: "flaky.md", Description: "CI races", Body: "rerun   THE failed job.", Confidence: "high"})
	tick(t, s)
	c := cand(t, s, "flaky")
	if c.State != "applied" || c.Commit != "" || c.Reason != "already in flaky.md" || git(t, root, "rev-parse", "HEAD") != head {
		t.Fatalf("%+v", c)
	}
	if read(t, root, "flaky.md") != flakyNote {
		t.Fatal("the note is untouched")
	}
}

func TestApplyNewWhosePathExistsAppends(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	seed(t, s, &Candidate{Action: "new", Slug: "flaky", Description: "Flaky again", Body: "A third fact.", Confidence: "high"})
	tick(t, s)
	if add := strings.TrimPrefix(checkAppend(t, s, root, "flaky"), flakyNote); add != "\nA third fact.\n" {
		t.Fatalf("%q", add)
	}
}

// Changes nobody committed in a file the sweep writes (an agent's memory
// save keeps MEMORY.md dirty) are committed first, those files alone, in a
// snapshot commit of their own; then the sweep writes and commits its own
// lines. Everything else stays as it was, and undoing the sweep's commit
// leaves the snapshot's content.
func TestApplySnapshotsTheTouchedDirtyFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		c       *Candidate
		touched string // the dirty files the write touches, as the snapshot holds them
		written string // the file the sweep writes its lines to
		status  string // what stays dirty after both commits
	}{
		// A new note: its MEMORY.md is dirty; the agent's own new note in
		// the folder and flaky.md are not the sweep's to commit.
		{"new", &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"},
			"MEMORY.md", "fresh.md", " M flaky.md\n?? agent-note.md\n"},
		// Added below the agent's new note, which is untracked: it is added
		// to the snapshot; the dirty MEMORY.md is not touched.
		{"append", &Candidate{Action: "update", Converted: true, Slug: "more", Target: "agent-note.md", Description: "More", Body: "More.", Confidence: "high"},
			"agent-note.md", "agent-note.md", " M MEMORY.md\n M flaky.md\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, st, _ := setup(t, oneCandidate)
			root := gitVault(t, s, st)
			head := git(t, root, "rev-parse", "HEAD")
			index := read(t, root, "MEMORY.md") + "- [Agent note](agent-note.md) — an agent's save\n"
			os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte(index), 0o644)
			note := "---\nname: agent-note\ndescription: 'an agent saved this'\n---\n\nSaved by an agent.\n"
			os.WriteFile(filepath.Join(root, "agent-note.md"), []byte(note), 0o644)
			flaky := read(t, root, "flaky.md") + "my own line\n"
			os.WriteFile(filepath.Join(root, "flaky.md"), []byte(flaky), 0o644)
			saved := read(t, root, tc.touched)
			seed(t, s, tc.c)
			tick(t, s)

			c := cand(t, s, tc.c.Slug)
			if c.State != "applied" || c.Reason != "" || c.Commit != git(t, root, "rev-parse", "HEAD") {
				t.Fatalf("%+v", c)
			}
			snap := git(t, root, "rev-parse", "HEAD^")
			if git(t, root, "rev-parse", "HEAD^^") != head {
				t.Fatal("two commits: the snapshot, then the sweep's")
			}
			if msg := git(t, root, "log", "-1", "--format=%B", snap); msg != "vault: save changes before the sweep (1 file)" {
				t.Fatalf("snapshot message %q", msg)
			}
			if files := git(t, root, "show", "--name-only", "--format=", snap); files != tc.touched {
				t.Fatalf("snapshot holds %q", files)
			}
			if got := git(t, root, "show", snap+":"+tc.touched); got != strings.TrimRight(saved, "\n") {
				t.Fatalf("snapshot of %s is as it was on disk: %q", tc.touched, got)
			}
			if !strings.Contains(git(t, root, "show", "--name-only", "--format=", "HEAD"), tc.written) {
				t.Fatal("the sweep's commit holds its write")
			}
			if out, _ := exec.Command("git", "-C", root, "status", "--porcelain").Output(); string(out) != tc.status {
				t.Fatalf("left as it was:\n%s", out)
			}
			if read(t, root, "flaky.md") != flaky {
				t.Fatal("the unrelated edit stays on disk")
			}

			if err := commit.Undo(root, c.Commit); err != nil {
				t.Fatal(err)
			}
			if read(t, root, tc.touched) != saved {
				t.Fatalf("undo leaves the snapshot's %s", tc.touched)
			}
			if git(t, root, "rev-parse", "HEAD~2") != snap || git(t, root, "log", "-1", "--format=%s") != "brain: undo "+c.Commit[:7] {
				t.Fatal("the undo is a commit of its own; the snapshot commit stays")
			}
		})
	}
}

// A snapshot that cannot be made leaves the candidate pending with why, and
// nothing written; the next look, once git lets go, applies it.
func TestApplySnapshotFailureWaits(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	head := git(t, root, "rev-parse", "HEAD")
	mine := read(t, root, "MEMORY.md") + "- [Agent note](agent-note.md) — an agent's save\n"
	os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte(mine), 0o644)
	lock := filepath.Join(root, ".git", "index.lock")
	os.WriteFile(lock, nil, 0o644)
	seed(t, s, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"})
	tick(t, s)
	c := cand(t, s, "fresh")
	if c.State != "pending" || !strings.HasPrefix(c.Reason, "waiting: could not save the changes in MEMORY.md before writing") {
		t.Fatalf("%+v", c)
	}
	if git(t, root, "rev-parse", "HEAD") != head || read(t, root, "MEMORY.md") != mine {
		t.Fatal("nothing committed or written")
	}
	if _, err := os.Stat(filepath.Join(root, "fresh.md")); err == nil {
		t.Fatal("the note is not written")
	}
	if sw, _ := s.Status(); sw.Waiting != 1 {
		t.Fatalf("waiting = %d", sw.Waiting)
	}
	os.Remove(lock)
	tick(t, s)
	if c := cand(t, s, "fresh"); c.State != "applied" || c.Reason != "" {
		t.Fatalf("%+v", c)
	}
}

func TestApplyWithoutGitProposes(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	st.ss = nil
	seed(t, s, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"})
	tick(t, s)
	v, _ := s.Vault()
	if c := cand(t, s, "fresh"); c.State != "open" || c.Commit != "" {
		t.Fatalf("%+v", c)
	}
	if _, err := os.Stat(filepath.Join(v.Root, "fresh.md")); err == nil {
		t.Fatal("nothing is written without git")
	}
}

func TestApplyLeavesUndoneAlone(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	seed(t, s, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"})
	s.State.Update(func(x *State) error { x.Candidates[0].State = "undone"; return nil })
	head := git(t, root, "rev-parse", "HEAD")
	tick(t, s)
	if c := cand(t, s, "fresh"); c.State != "undone" || git(t, root, "rev-parse", "HEAD") != head {
		t.Fatalf("an undone candidate is never applied again: %+v", c)
	}
}

// An undone note teaches like a dismissed one: it is calibration for the
// model, and a new proposal saying the same is dropped, not written again.
func TestUndoneIsCalibrationAndNotProposedAgain(t *testing.T) {
	s, _, r := setup(t, oneCandidate)
	s.State.Update(func(x *State) error {
		x.Candidates = append(x.Candidates, &Candidate{ID: "old", Agent: "claude", Session: "s0", Action: "new", Slug: "rerun-ci-races",
			Description: "Rerun CI on races", State: "undone", Commit: "abc1234"})
		return nil
	})
	tick(t, s)
	cal := r.prompts[0][strings.Index(r.prompts[0], "## Calibration"):]
	if !strings.Contains(cal, "- Rerun CI on races") {
		t.Fatal("an undone note is in the calibration list")
	}
	x, _ := s.State.Read()
	if len(x.Candidates) != 1 {
		t.Fatalf("not proposed again: %+v", x.Candidates)
	}
	if ss := x.Sessions["claude/s1"]; ss.Found != 0 || ss.Dropped != 1 || ss.Status != "dropped" || ss.DropReasons["undone"] != 1 {
		t.Fatalf("counted as dropped: %+v", ss)
	}
}

// A commit that fails takes the write back: nothing of the sweep's is left
// uncommitted for later candidates to wait on.
func TestApplyCommitFailureRollsBack(t *testing.T) {
	for _, c := range []*Candidate{
		{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"},
		{Action: "update", Converted: true, Slug: "more", Target: "flaky.md", Description: "More", Body: "More.", Confidence: "high"},
	} {
		t.Run(c.Action, func(t *testing.T) {
			s, st, _ := setup(t, oneCandidate)
			root := gitVault(t, s, st)
			index, note := read(t, root, "MEMORY.md"), read(t, root, "flaky.md")
			git(t, root, "config", "user.name", "") // the commit refuses an empty name
			seed(t, s, c)
			tick(t, s)
			got := cand(t, s, c.Slug)
			if got.State != "failed" || !strings.HasPrefix(got.Reason, "not written: the commit failed: ") || got.Commit != "" {
				t.Fatalf("%+v", got)
			}
			if _, err := os.Stat(filepath.Join(root, "fresh.md")); err == nil {
				t.Fatal("the new note is removed")
			}
			if read(t, root, "MEMORY.md") != index || read(t, root, "flaky.md") != note {
				t.Fatal("the files are as they were, byte for byte")
			}
			if out := git(t, root, "status", "--porcelain"); out != "" {
				t.Fatalf("left behind: %q", out)
			}
		})
	}
}

// A file edited between the write and the failed commit is not put back:
// that would throw away the edit.
func TestApplyRollbackLeavesAFileChangedSince(t *testing.T) {
	for _, tc := range []struct {
		file string
		c    *Candidate
	}{
		{"fresh.md", &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"}},
		{"flaky.md", &Candidate{Action: "update", Converted: true, Slug: "more", Target: "flaky.md", Description: "More", Body: "More.", Confidence: "high"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			s, st, _ := setup(t, oneCandidate)
			root := gitVault(t, s, st)
			was := commitFiles
			t.Cleanup(func() { commitFiles = was })
			commitFiles = func(root string, files []string, msg string) (string, error) {
				f, _ := os.OpenFile(filepath.Join(root, tc.file), os.O_APPEND|os.O_WRONLY, 0)
				f.WriteString("mine\n")
				f.Close()
				return "", errors.New("no commit")
			}
			seed(t, s, tc.c)
			tick(t, s)
			c := cand(t, s, tc.c.Slug)
			if c.State != "failed" || !strings.HasPrefix(c.Reason, "the commit failed and "+tc.file+" changed since; check it by hand") {
				t.Fatalf("%+v", c)
			}
			if !strings.HasSuffix(read(t, root, tc.file), "mine\n") {
				t.Fatal("the edit is kept")
			}
		})
	}
}

func TestApplyWriteErrorFails(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	gitVault(t, s, st)
	seed(t, s, &Candidate{Action: "update", Converted: true, Slug: "gone", Target: "gone.md", Description: "Gone", Body: "g", Confidence: "high"})
	tick(t, s)
	if c := cand(t, s, "gone"); c.State != "failed" || c.Reason == "" {
		t.Fatalf("%+v", c)
	}
}

// recLock records what happened while it was held.
type recLock struct {
	mu   sync.Mutex
	log  []string
	root string
	t    *testing.T
}

func (l *recLock) Lock() {
	l.mu.Lock()
	l.log = append(l.log, "lock:"+git(l.t, l.root, "log", "-1", "--format=%s"))
}

func (l *recLock) Unlock() {
	l.log = append(l.log, "unlock:"+git(l.t, l.root, "log", "-1", "--format=%s"))
	l.mu.Unlock()
}

func TestApplyHoldsTheLock(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	l := &recLock{root: root, t: t}
	s.Lock = l
	seed(t, s, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"},
		&Candidate{Action: "new", Slug: "second", Description: "Second", Body: "s", Confidence: "high"})
	tick(t, s)
	// Taken per candidate, so a manual accept or undo can go in between.
	if got := strings.Join(l.log, ","); got != "lock:base,unlock:brain: add fresh (session 01234567),"+
		"lock:brain: add fresh (session 01234567),unlock:brain: add second (session 01234567)" {
		t.Fatalf("each write and commit happens inside the lock: %s", got)
	}
}

// An undo between two candidates: the second is read again under the
// lock, so one taken back meanwhile is not written.
func TestApplyReadsEachCandidateAgainUnderTheLock(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	root := gitVault(t, s, st)
	seed(t, s, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"},
		&Candidate{Action: "new", Slug: "second", Description: "Second", Body: "s", Confidence: "high"})
	n := 0
	s.Lock = lockFunc(func() {
		if n++; n == 2 { // as a dismiss would, between the two
			s.State.Update(func(x *State) error { x.Candidates[1].State = "dismissed"; return nil })
		}
	})
	tick(t, s)
	if cand(t, s, "second").State != "dismissed" {
		t.Fatal("left as it was changed")
	}
	if _, err := os.Stat(filepath.Join(root, "second.md")); err == nil {
		t.Fatal("not written")
	}
}

type lockFunc func()

func (f lockFunc) Lock()   { f() }
func (f lockFunc) Unlock() {}

// "Already in" is applied but added nothing: it does not count as added.
func TestStatusAppliedAndWaiting(t *testing.T) {
	s, _, _ := setup(t, oneCandidate)
	s.State.Update(func(x *State) error {
		x.Candidates = []*Candidate{{ID: "a", State: "applied", Commit: "1"}, {ID: "b", State: "applied", Commit: "2"}, {ID: "c", State: "undone"},
			{ID: "f", State: "applied", Reason: "already in a.md"},
			{ID: "d", State: "pending", Reason: "waiting: could not save the changes in MEMORY.md before writing (git add: index.lock)"}, {ID: "e", State: "pending"}}
		return nil
	})
	got, err := s.Status()
	if err != nil || got.Applied != 2 || got.Waiting != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}

// A new error, or its end, is news for the window; the same error again is not.
func TestTickTellsWhenItsErrorChanges(t *testing.T) {
	s, st, _ := setup(t, `{"candidates":[]}`)
	st.ss = nil
	n := 0
	s.Changed = func() { n++ }
	open := s.Vault
	s.Vault = func() (*brain.Vault, error) { return nil, errors.New("no vault") }
	s.Tick(context.Background())
	s.Tick(context.Background())
	if n != 1 {
		t.Fatalf("told %d times of one error", n)
	}
	s.Vault = open
	tick(t, s)
	if n != 2 {
		t.Fatalf("told %d times", n)
	}
}

// A Tick's error is kept for Status until a Tick goes through.
func TestStatusLastError(t *testing.T) {
	s, _, _ := setup(t, `{"candidates":[]}`)
	open := s.Vault
	s.Vault = func() (*brain.Vault, error) { return nil, errors.New("no vault at /x") }
	if _, err := s.Tick(context.Background()); err == nil {
		t.Fatal("expected an error")
	}
	if got, _ := s.Status(); got.LastError != "no vault at /x" {
		t.Fatalf("lastError %q", got.LastError)
	}
	s.Vault = open
	tick(t, s)
	if got, _ := s.Status(); got.LastError != "" {
		t.Fatalf("cleared: %q", got.LastError)
	}
}

func TestTickTellsOfAChange(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	gitVault(t, s, st)
	n := 0
	s.Changed = func() { n++ }
	tick(t, s)
	if n != 0 {
		t.Fatal("nothing changed")
	}
	seed(t, s, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"})
	tick(t, s)
	if n != 1 {
		t.Fatalf("told %d times", n)
	}
}

// A file that changes between the sweep's read and its write (an agent's
// save to MEMORY.md, say) is a race, not a fault: the candidate stays
// pending and the next look writes it. Other write errors still fail it.
func TestApplyChangedSinceThePreviewIsRetried(t *testing.T) {
	for _, tc := range []struct {
		file string
		c    *Candidate
	}{
		{"MEMORY.md", &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"}},
		{"flaky.md", &Candidate{Action: "update", Converted: true, Slug: "more", Target: "flaky.md", Description: "More", Body: "More.", Confidence: "high"}},
	} {
		t.Run(tc.file, func(t *testing.T) {
			s, st, _ := setup(t, oneCandidate)
			root := gitVault(t, s, st)
			os.WriteFile(filepath.Join(root, tc.file), []byte(read(t, root, tc.file)+"an agent's line\n"), 0o644)
			was := snapshot
			t.Cleanup(func() { snapshot = was })
			snapshot = func(root string, files []string) (string, error) {
				sha, err := was(root, files)
				f, _ := os.OpenFile(filepath.Join(root, tc.file), os.O_APPEND|os.O_WRONLY, 0)
				f.WriteString("another agent's line\n") // just after the snapshot
				f.Close()
				return sha, err
			}
			seed(t, s, tc.c)
			tick(t, s)
			c := cand(t, s, tc.c.Slug)
			if c.State != "pending" || !strings.HasPrefix(c.Reason, "waiting: "+tc.file+" changed while the sweep wrote") {
				t.Fatalf("%+v", c)
			}
			if _, err := os.Stat(filepath.Join(root, "fresh.md")); err == nil {
				t.Fatal("nothing written")
			}
			snapshot = was
			tick(t, s)
			if c := cand(t, s, tc.c.Slug); c.State != "applied" || c.Reason != "" {
				t.Fatalf("%+v", c)
			}
			if !strings.Contains(read(t, root, tc.file), "another agent's line\n") {
				t.Fatal("the agent's line stays")
			}
		})
	}
}

// A MEMORY.md with no room for another line under the budget keeps its
// size: the note is written and committed alone, and the candidate says
// why it has no line.
func TestApplyLeavesAFullIndexAlone(t *testing.T) {
	for name, index := range map[string]string{
		"lines": strings.Repeat("- [Flaky](flaky.md)\n", brain.IndexBudgetLines),
		"bytes": "- [Flaky](flaky.md)\n" + strings.Repeat("x", brain.IndexBudgetBytes-30) + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			s, st, _ := setup(t, "")
			root := gitVault(t, s, st)
			os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte(index), 0o644)
			git(t, root, "commit", "-qam", "full")
			seed(t, s, &Candidate{Action: "new", Slug: "rerun-ci", Description: "Rerun CI on races", Body: "b", Confidence: "high"})
			tick(t, s)
			c := cand(t, s, "rerun-ci")
			if c.State != "applied" || c.Commit != git(t, root, "rev-parse", "HEAD") || c.Path != "rerun-ci.md" {
				t.Fatalf("%+v", c)
			}
			if !strings.HasPrefix(c.Reason, "index full: MEMORY.md is at ") || !strings.Contains(c.Reason, " lines / ") || !strings.HasSuffix(c.Reason, " KB") {
				t.Fatalf("reason %q", c.Reason)
			}
			if files := git(t, root, "show", "--name-only", "--format=", "HEAD"); files != "rerun-ci.md" {
				t.Fatalf("committed %q", files)
			}
			if read(t, root, "MEMORY.md") != index {
				t.Fatal("a full index grew")
			}
			if out := git(t, root, "status", "--porcelain"); out != "" {
				t.Fatalf("left behind: %q", out)
			}
		})
	}
}

// One line short of the budget, the line still goes in.
func TestApplyFillsAnIndexUpToItsBudget(t *testing.T) {
	s, st, _ := setup(t, "")
	root := gitVault(t, s, st)
	os.WriteFile(filepath.Join(root, "MEMORY.md"), []byte(strings.Repeat("- [Flaky](flaky.md)\n", brain.IndexBudgetLines-1)), 0o644)
	git(t, root, "commit", "-qam", "nearly full")
	seed(t, s, &Candidate{Action: "new", Slug: "rerun-ci", Description: "Rerun CI on races", Body: "b", Confidence: "high"})
	tick(t, s)
	if c := cand(t, s, "rerun-ci"); c.State != "applied" || c.Reason != "" || !strings.Contains(read(t, root, "MEMORY.md"), "(rerun-ci.md)") {
		t.Fatalf("%+v", c)
	}
}
