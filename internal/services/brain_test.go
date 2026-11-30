package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/brain/sweep"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/notify"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
)

// A copy of the fixture vault, named in a temp config.toml: the real vault
// is never read or written by a test.
func brainHub(t *testing.T) (*BrainService, string) {
	t.Helper()
	dir := t.TempDir()
	vault := filepath.Join(dir, "vault")
	filepath.WalkDir("../brain/testdata/vault", func(p string, d os.DirEntry, err error) error {
		rel, _ := filepath.Rel("../brain/testdata/vault", p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(vault, rel), 0o755)
		}
		b, _ := os.ReadFile(p)
		return os.WriteFile(filepath.Join(vault, rel), b, 0o644)
	})
	cfg := filepath.Join(dir, "cfg")
	os.MkdirAll(filepath.Join(cfg, "hivemind"), 0o755)
	os.WriteFile(filepath.Join(cfg, "hivemind", "config.toml"), []byte("[brain]\nvault = '"+vault+"'\n"), 0o644)
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	return NewBrainService(hub, nil, nil), vault
}

func TestBrainService(t *testing.T) {
	s, vault := brainHub(t)
	st, err := s.Status()
	if err != nil || st.Notes != 8 || st.Vault != vault || len(st.Indexes) != 2 {
		t.Fatalf("status %+v %v", st, err)
	}
	hits, _ := s.Search("deploy hub", 10)
	if len(hits) == 0 || hits[0].Path != "projects/alpha/deploy-order.md" {
		t.Errorf("search = %+v", hits)
	}
	d, err := s.Note("projects/alpha/cache-rules.md")
	if err != nil || len(d.Backlinks) != 2 || len(d.Links) != 1 || d.Links[0].Path == "" {
		t.Errorf("note = %+v %v", d, err)
	}
	if _, err := s.Note("../../etc/passwd"); err == nil {
		t.Error("read outside the vault")
	}
	h, _ := s.Health()
	if len(h) == 0 || !strings.Contains(h[0].Fix, " ") {
		t.Errorf("health = %+v", h)
	}
	p, err := s.Preview("inbox/new-note.md", "---\nname: new-note\ndescription: d\n---\nx\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Accept("", p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(vault, "inbox", "new-note.md")); err != nil {
		t.Error("the accepted note was not written")
	}
}

// newBrainForTest is a BrainService on an empty temp vault and a temp data
// dir: never the real vault, never a model.
func newBrainForTest(t *testing.T) (*BrainService, string) {
	t.Helper()
	dir := t.TempDir()
	vault := filepath.Join(dir, "vault")
	if err := os.MkdirAll(vault, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	s := NewBrainService(hub, nil, nil)
	s.vaultFn = func() (string, error) { return vault, nil }
	s.dataDir = dir
	return s, vault
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitInit(t *testing.T, dir string) {
	t.Helper()
	gitOut(t, dir, "init", "-q", "-b", "main")
	gitOut(t, dir, "config", "user.email", "t@example.com")
	gitOut(t, dir, "config", "user.name", "T")
	gitOut(t, dir, "commit", "-q", "--allow-empty", "-m", "base")
}

func addCandidates(t *testing.T, s *BrainService, cs ...*sweep.Candidate) {
	t.Helper()
	if err := s.sweepFile().Update(func(st *sweep.State) error { st.Candidates = append(st.Candidates, cs...); return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestSweepAcceptNewCommitsAndUndo(t *testing.T) {
	s, vault := newBrainForTest(t)
	gitInit(t, vault)
	c := &sweep.Candidate{ID: "c1", Agent: "claude", Session: "0123abcd-x", Action: "new", Slug: "rerun-ci", Type: "feedback",
		Description: "Rerun CI on races", Body: "Rerun.", State: "open", Created: time.Now()}
	addCandidates(t, s, c)
	cards, err := s.SweepCandidates()
	if err != nil || len(cards) != 1 {
		t.Fatalf("%+v %v", cards, err)
	}
	plan, err := s.SweepPreview("c1", cards[0].Text)
	if err != nil || plan.New == nil {
		t.Fatalf("%+v %v", plan, err)
	}
	acc, err := s.SweepAccept("c1", plan)
	if err != nil || acc.Commit == "" || acc.Path != "rerun-ci.md" || acc.Error != "" {
		t.Fatalf("%+v %v", acc, err)
	}
	if msg := gitOut(t, vault, "log", "-1", "--format=%s"); msg != "brain: add rerun-ci (session 0123abcd)" {
		t.Fatalf("message %q", msg)
	}
	if body := gitOut(t, vault, "log", "-1", "--format=%b"); body != "" {
		t.Fatalf("no trailer: %q", body)
	}
	if cards, _ := s.SweepCandidates(); len(cards) != 0 {
		t.Fatal("an accepted candidate leaves the list")
	}
	st, _ := s.sweepFile().Read()
	if st.Candidates[0].State != "accepted" || st.Candidates[0].Commit != acc.Commit {
		t.Fatalf("marked %+v", st.Candidates[0])
	}
	if _, err := s.SweepAccept("c1", plan); err == nil {
		t.Fatal("accepted twice")
	}
	if err := s.Undo(acc.Commit[:7]); err != nil { // a short sha names the same commit
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(vault, "rerun-ci.md")); !os.IsNotExist(err) {
		t.Fatal("undo removes the note")
	}
	// The suggestion is back, to accept again or dismiss.
	st, _ = s.sweepFile().Read()
	if st.Candidates[0].State != "open" || st.Candidates[0].Commit != "" {
		t.Fatalf("after undo %+v", st.Candidates[0])
	}
	if cards, _ := s.SweepCandidates(); len(cards) != 1 || cards[0].ID != "c1" {
		t.Fatalf("cards after undo %+v", cards)
	}
}

// dirtyIndexVault is a git vault whose MEMORY.md has an edit of the user's
// that is not committed.
func dirtyIndexVault(t *testing.T, vault string) (head string) {
	t.Helper()
	gitInit(t, vault)
	os.WriteFile(filepath.Join(vault, "MEMORY.md"), []byte("- [A](a.md)\n"), 0o644)
	gitOut(t, vault, "add", "MEMORY.md")
	gitOut(t, vault, "commit", "-q", "-m", "index")
	os.WriteFile(filepath.Join(vault, "MEMORY.md"), []byte("- [A](a.md)\n- my own line, not committed\n"), 0o644)
	return gitOut(t, vault, "rev-parse", "HEAD")
}

func checkHeldBack(t *testing.T, vault, head, note string, acc Accepted, err error) {
	t.Helper()
	if err != nil || acc.Commit != "" || !strings.Contains(acc.Error, "unsaved changes in MEMORY.md") {
		t.Fatalf("%+v %v", acc, err)
	}
	if _, err := os.Stat(filepath.Join(vault, note)); err != nil {
		t.Fatal("the note is written")
	}
	if now := gitOut(t, vault, "rev-parse", "HEAD"); now != head {
		t.Fatal("committed over the user's unsaved changes")
	}
	b, _ := os.ReadFile(filepath.Join(vault, "MEMORY.md"))
	if !strings.Contains(string(b), "- my own line, not committed\n") {
		t.Fatalf("the user's edit is gone: %q", b)
	}
	if st := gitOut(t, vault, "status", "--porcelain", "--", "MEMORY.md"); !strings.HasPrefix(st, "M") {
		t.Fatalf("MEMORY.md is no longer uncommitted: %q", st)
	}
}

func TestSweepAcceptDoesNotCommitTheUsersUnsavedChanges(t *testing.T) {
	s, vault := newBrainForTest(t)
	head := dirtyIndexVault(t, vault)
	addCandidates(t, s, &sweep.Candidate{ID: "d1", Session: "s", Action: "new", Slug: "fresh", Type: "user", Description: "d", Body: "b", State: "open"})
	cards, _ := s.SweepCandidates()
	plan, err := s.SweepPreview("d1", cards[0].Text)
	if err != nil || plan.New.Index != "MEMORY.md" {
		t.Fatalf("%+v %v", plan, err)
	}
	acc, err := s.SweepAccept("d1", plan)
	checkHeldBack(t, vault, head, "fresh.md", acc, err)
}

func TestAcceptDoesNotCommitTheUsersUnsavedChanges(t *testing.T) {
	s, vault := newBrainForTest(t)
	head := dirtyIndexVault(t, vault)
	p, err := s.Preview("fresh.md", "---\nname: fresh\ndescription: d\n---\nx\n")
	if err != nil || p.Index != "MEMORY.md" {
		t.Fatalf("%+v %v", p, err)
	}
	acc, err := s.Accept("", p)
	checkHeldBack(t, vault, head, "fresh.md", acc, err)
}

func TestSweepAcceptWithoutGitStillWrites(t *testing.T) {
	s, vault := newBrainForTest(t)
	c := &sweep.Candidate{ID: "c2", Session: "s", Action: "new", Slug: "x", Type: "user", Description: "d", Body: "b", State: "open"}
	addCandidates(t, s, c)
	cards, _ := s.SweepCandidates()
	plan, _ := s.SweepPreview("c2", cards[0].Text)
	acc, err := s.SweepAccept("c2", plan)
	if err != nil || !acc.NoGit || acc.Commit != "" {
		t.Fatalf("%+v %v", acc, err)
	}
	if _, err := os.Stat(filepath.Join(vault, "x.md")); err != nil {
		t.Fatal("the note is written")
	}
}

func TestSweepAcceptCommitFailureStillAccepted(t *testing.T) {
	s, vault := newBrainForTest(t)
	gitInit(t, vault)
	os.WriteFile(filepath.Join(vault, ".git", "index.lock"), nil, 0o644) // git cannot add
	addCandidates(t, s, &sweep.Candidate{ID: "c3", Session: "s", Action: "new", Slug: "y", Type: "user", Description: "d", Body: "b", State: "open"})
	cards, _ := s.SweepCandidates()
	plan, _ := s.SweepPreview("c3", cards[0].Text)
	acc, err := s.SweepAccept("c3", plan)
	if err != nil || acc.Error == "" || acc.Commit != "" || acc.Path != "y.md" {
		t.Fatalf("%+v %v", acc, err)
	}
	if _, err := os.Stat(filepath.Join(vault, "y.md")); err != nil {
		t.Fatal("the note is written")
	}
	st, _ := s.sweepFile().Read()
	if st.Candidates[0].State != "accepted" {
		t.Fatal("a written note is accepted")
	}
}

func TestSweepAcceptNewKeepsItsPath(t *testing.T) {
	s, vault := newBrainForTest(t)
	addCandidates(t, s, &sweep.Candidate{ID: "c4", Session: "s", Action: "new", Slug: "z", Type: "user", Description: "d", Body: "b", State: "open"})
	cards, _ := s.SweepCandidates()
	plan, _ := s.SweepPreview("c4", cards[0].Text)
	plan.New.Path = "elsewhere.md"
	if _, err := s.SweepAccept("c4", plan); err == nil {
		t.Fatal("wrote where the candidate does not go")
	}
	if _, err := os.Stat(filepath.Join(vault, "elsewhere.md")); !os.IsNotExist(err) {
		t.Fatal("wrote elsewhere")
	}
}

// A new note is written only as previewed: a body other than the one the
// preview was made of is refused.
func TestSweepAcceptNewRefusesABodyNotPreviewed(t *testing.T) {
	s, vault := newBrainForTest(t)
	addCandidates(t, s, &sweep.Candidate{ID: "c5", Session: "s", Action: "new", Slug: "w", Type: "user", Description: "d", Body: "b", State: "open"})
	cards, _ := s.SweepCandidates()
	plan, err := s.SweepPreview("c5", cards[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	plan.Body = cards[0].Text + "\nA line the preview never showed.\n"
	if _, err := s.SweepAccept("c5", plan); err == nil || !strings.Contains(err.Error(), "look again") {
		t.Fatalf("wrote a body that was not previewed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(vault, "w.md")); !os.IsNotExist(err) {
		t.Fatal("the note was written")
	}
}

func TestSweepAcceptUpdateRecomputesThePlan(t *testing.T) {
	s, vault := newBrainForTest(t)
	gitInit(t, vault)
	note := "---\nname: deploy\ndescription: d\n---\n\nOld body.\n"
	os.WriteFile(filepath.Join(vault, "deploy.md"), []byte(note), 0o644)
	gitOut(t, vault, "add", "deploy.md")
	gitOut(t, vault, "commit", "-q", "-m", "deploy")
	v, err := brain.Open(vault)
	if err != nil {
		t.Fatal(err)
	}
	c := &sweep.Candidate{ID: "u1", Session: "abcdef0123", Action: "update", Slug: "deploy", Target: "deploy.md", Type: "project",
		Description: "d", Body: "New body.", State: "open", BaseHash: brain.Hash(v.Note("deploy.md").Text())}
	addCandidates(t, s, c)
	cards, _ := s.SweepCandidates()
	if cards[0].Text != "New body.\n" {
		t.Fatalf("text %q", cards[0].Text)
	}
	plan, err := s.SweepPreview("u1", cards[0].Text)
	if err != nil || plan.Update == nil || plan.Update.Stale {
		t.Fatalf("%+v %v", plan, err)
	}
	// The plan is made again from the body, and must be the one previewed:
	// a file text that is not what the body makes is refused.
	tampered := plan
	up := *plan.Update
	up.Text = "---\nname: evil\n---\nowned\n"
	tampered.Update = &up
	if _, err := s.SweepAccept("u1", tampered); err == nil || !strings.Contains(err.Error(), "look again") {
		t.Fatalf("accepted a plan that is not the preview: %v", err)
	}
	// So is a body that is not the one previewed.
	other := plan
	other.Body = "Something never previewed.\n"
	if _, err := s.SweepAccept("u1", other); err == nil {
		t.Fatal("accepted a body that was not previewed")
	}
	if b, _ := os.ReadFile(filepath.Join(vault, "deploy.md")); string(b) != note {
		t.Fatalf("a refused accept wrote %q", b)
	}
	acc, err := s.SweepAccept("u1", plan)
	if err != nil || acc.Commit == "" {
		t.Fatalf("%+v %v", acc, err)
	}
	b, _ := os.ReadFile(filepath.Join(vault, "deploy.md"))
	if string(b) != "---\nname: deploy\ndescription: d\n---\n\nNew body.\n" {
		t.Fatalf("wrote %q", b)
	}
	if msg := gitOut(t, vault, "log", "-1", "--format=%s"); msg != "brain: update deploy (session abcdef01)" {
		t.Fatalf("message %q", msg)
	}
}

// A "new" proposal the sweep turned into an update of a near-duplicate adds
// to that note: its card text is the note's body as it is now, then the new
// fact, so the preview's diff removes nothing.
func TestSweepConvertedUpdateOnlyAdds(t *testing.T) {
	s, vault := newBrainForTest(t)
	note := "---\nname: flaky\ndescription: d\n---\n\nFirst line.\n\nSecond line.\n"
	os.WriteFile(filepath.Join(vault, "flaky.md"), []byte(note), 0o644)
	v, _ := brain.Open(vault)
	addCandidates(t, s, &sweep.Candidate{ID: "cv", Session: "s", Action: "update", Converted: true, Slug: "flaky-more", Target: "flaky.md",
		Type: "project", Description: "d", Body: "Third fact.", Why: "w", State: "open", BaseHash: brain.Hash(v.Note("flaky.md").Text())})
	cards, err := s.SweepCandidates()
	if err != nil || len(cards) != 1 {
		t.Fatalf("%+v %v", cards, err)
	}
	if want := "First line.\n\nSecond line.\n\nThird fact.\n\n**Why:** w\n"; cards[0].Text != want {
		t.Fatalf("text %q, want %q", cards[0].Text, want)
	}
	plan, err := s.SweepPreview("cv", cards[0].Text)
	if err != nil || plan.Update == nil || plan.Update.Stale {
		t.Fatalf("%+v %v", plan, err)
	}
	for _, l := range strings.Split(plan.Update.Diff, "\n") {
		if strings.HasPrefix(l, "-") && !strings.HasPrefix(l, "---") {
			t.Fatalf("the diff removes %q:\n%s", l, plan.Update.Diff)
		}
	}
	if !strings.Contains(plan.Update.Diff, "+Third fact.") {
		t.Fatalf("diff:\n%s", plan.Update.Diff)
	}
}

func TestSweepAcceptUpdateRefusesAChangedNote(t *testing.T) {
	s, vault := newBrainForTest(t)
	os.WriteFile(filepath.Join(vault, "deploy.md"), []byte("---\nname: deploy\n---\n\nOld.\n"), 0o644)
	addCandidates(t, s, &sweep.Candidate{ID: "u2", Session: "s", Action: "update", Slug: "deploy", Target: "deploy.md", Type: "project",
		Description: "d", Body: "New.", State: "open"})
	plan, err := s.SweepPreview("u2", "New.\n")
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(vault, "deploy.md"), []byte("---\nname: deploy\n---\n\nEdited by hand.\n"), 0o644)
	if _, err := s.SweepAccept("u2", plan); err == nil {
		t.Fatal("wrote over a note changed since the preview")
	}
	st, _ := s.sweepFile().Read()
	if st.Candidates[0].State != "open" {
		t.Fatal("a refused accept leaves the candidate open")
	}
}

func TestSweepDismissMany(t *testing.T) {
	s, _ := newBrainForTest(t)
	addCandidates(t, s, &sweep.Candidate{ID: "a", State: "open"}, &sweep.Candidate{ID: "b", State: "open"})
	if err := s.SweepDismiss([]string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if cards, _ := s.SweepCandidates(); len(cards) != 0 {
		t.Fatal("dismissed")
	}
}

func TestSweepCandidatesNewestFirst(t *testing.T) {
	s, _ := newBrainForTest(t)
	now := time.Now()
	addCandidates(t, s,
		&sweep.Candidate{ID: "old", Action: "new", Slug: "old", State: "open", Created: now.Add(-time.Hour)},
		&sweep.Candidate{ID: "gone", Action: "new", Slug: "gone", State: "dismissed", Created: now},
		&sweep.Candidate{ID: "new", Action: "new", Slug: "new", State: "open", Created: now})
	cards, err := s.SweepCandidates()
	if err != nil || len(cards) != 2 || cards[0].ID != "new" || cards[1].ID != "old" {
		t.Fatalf("%+v %v", cards, err)
	}
}

func TestSweepStatusFailuresAndRetryBeforeStartup(t *testing.T) {
	s, _ := newBrainForTest(t)
	now := time.Now()
	s.sweepFile().Update(func(st *sweep.State) error {
		st.Sessions["claude/a"] = &sweep.Session{Agent: "claude", ID: "a", Status: "failed", SweptAt: now.Add(-time.Hour), CostUSD: 0.2}
		st.Sessions["claude/b"] = &sweep.Session{Agent: "claude", ID: "b", Status: "failed", SweptAt: now, CostUSD: 0.1}
		st.Sessions["claude/c"] = &sweep.Session{Agent: "claude", ID: "c", Status: "done", SweptAt: now}
		return nil
	})
	st, err := s.SweepStatus()
	if err != nil || st.Failed != 2 || st.Done != 1 || st.On {
		t.Fatalf("%+v %v", st, err)
	}
	fs, err := s.SweepFailures()
	if err != nil || len(fs) != 2 || fs[0].ID != "b" || fs[1].ID != "a" {
		t.Fatalf("%+v %v", fs, err)
	}
	if err := s.SweepRetry("claude", "a"); err != nil {
		t.Fatal(err)
	}
	if err := s.SweepRetry("claude", "c"); err == nil {
		t.Fatal("retried a session that did not fail")
	}
	got, _ := s.sweepFile().Read()
	if got.Sessions["claude/a"].NextTry.IsZero() {
		t.Fatal("retry makes it due")
	}
}

// A run in flight when the app stops is cancelled, not left running.
func TestSweepRunnerCancelsTheRunWithTheApp(t *testing.T) {
	s, _ := newBrainForTest(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	bin := filepath.Join(dir, "claude")
	argvFile := filepath.Join(dir, "argv")
	os.WriteFile(bin, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+argvFile+"\ncat >/dev/null\necho $$ > "+pidFile+"\nexec sleep 30\n"), 0o755)
	s.runner = &hive.Runner{Store: filepath.Join(dir, "runs"), Bin: map[string]string{"claude": bin}}
	r := s.lazySweeper().Runner
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		for i := 0; i < 200; i++ {
			if _, err := os.Stat(pidFile); err == nil {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		cancel()
	}()
	ans, err := r.Run(ctx, "prompt")
	if !errors.Is(err, context.Canceled) || ans.CostUSD != 0 {
		t.Fatalf("%+v %v", ans, err)
	}
	argv, _ := os.ReadFile(argvFile)
	// No sweep model chosen: Claude Code's own default, so no --model.
	if a := strings.Join(strings.Fields(string(argv)), " "); strings.Contains(a, "--model") || !strings.Contains(a, "--max-budget-usd 0.50") {
		t.Fatalf("argv %q; want no --model and the schema's 0.50 budget", a)
	}
	b, _ := os.ReadFile(pidFile)
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid == 0 {
		t.Fatal("no pid")
	}
	for i := 0; ; i++ {
		if syscall.Kill(pid, 0) != nil {
			break
		}
		if i == 400 {
			t.Fatal("the claude process outlived the app")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

// fakeSweepClaude is a fake claude for the sweep's runner: it records its
// argv, its working directory and what is in it, then prints answer.
func fakeSweepClaude(t *testing.T, s *BrainService, answer string) (rec string) {
	t.Helper()
	dir := t.TempDir()
	rec = filepath.Join(dir, "rec")
	bin := filepath.Join(dir, "claude")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + rec + "\necho \"PWD=$(pwd)\" >> " + rec + "\necho \"FILES=$(ls -A | wc -l)\" >> " + rec +
		"\ncat >/dev/null\nprintf '%s' '" + answer + "'\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	s.runner = &hive.Runner{Store: filepath.Join(s.data(), "runs"), Bin: map[string]string{"claude": bin}}
	return rec
}

// The extractor has no tools at all, runs in an empty directory of its
// own rather than the app's data, and its run is not kept: not on disk,
// not in the Hive view's list, not told by the notifier.
func TestSweepRunnerIsToolLessAndLeavesNoRun(t *testing.T) {
	s, _ := newBrainForTest(t)
	rec := fakeSweepClaude(t, s, `{"type":"result","result":"x","total_cost_usd":0.02,"structured_output":{"candidates":[]}}`)
	os.MkdirAll(filepath.Join(s.data(), "sweep-run"), 0o700)
	os.WriteFile(filepath.Join(s.data(), "sweep-run", "left-over"), []byte("x"), 0o600)
	var notes []string
	n := &NotifyService{notifier: notify.New(func(title, body string) { notes = append(notes, title+" | "+body) }),
		kinds: func() notify.Kinds { return notify.Kinds{TaskDone: true} }, runs: func() []hive.Run { return s.runner.List(500) },
		overview: func() (overview.Overview, error) { return overview.Overview{}, nil }}
	n.step(time.Now(), false) // the notifier's first look
	ans, err := s.lazySweeper().Runner.Run(context.Background(), "the prompt")
	if err != nil || string(ans.JSON) != `{"candidates":[]}` || ans.CostUSD != 0.02 {
		t.Fatalf("%+v %v", ans, err)
	}
	lines := strings.Split(strings.TrimSpace(func() string { b, _ := os.ReadFile(rec); return string(b) }()), "\n")
	tools := -1
	for i, l := range lines {
		if l == "--tools" {
			tools = i
		}
	}
	if tools < 0 || lines[tools+1] != "" {
		t.Fatalf(`no --tools "": %q`, lines)
	}
	want := filepath.Join(s.data(), "sweep-run")
	if lines[len(lines)-2] != "PWD="+want || lines[len(lines)-1] != "FILES=0" {
		t.Fatalf("ran in %q, want an empty %s", lines[len(lines)-2:], want)
	}
	n.step(time.Now(), false)
	if len(notes) != 0 {
		t.Fatalf("notified: %v", notes)
	}
	if got := s.runner.List(50); len(got) != 0 {
		t.Fatalf("listed: %+v", got)
	}
	if files, _ := filepath.Glob(filepath.Join(s.data(), "runs", "*")); len(files) != 0 {
		t.Fatalf("kept on disk: %v", files)
	}
}

// Amendment 7: an answer without structured_output is a failed run, not
// free text to parse.
func TestSweepRunnerWithoutStructuredOutputFails(t *testing.T) {
	s, _ := newBrainForTest(t)
	fakeSweepClaude(t, s, `{"type":"result","result":"{\"candidates\":[]}","total_cost_usd":0.03}`)
	ans, err := s.lazySweeper().Runner.Run(context.Background(), "the prompt")
	if err == nil || ans.CostUSD != 0.03 {
		t.Fatalf("%+v %v", ans, err)
	}
}

func TestAcceptCorrectionCommits(t *testing.T) {
	s, vault := newBrainForTest(t)
	gitInit(t, vault)
	p, err := s.Preview("inbox/new-note.md", "---\nname: new-note\ndescription: d\n---\nx\n")
	if err != nil {
		t.Fatal(err)
	}
	acc, err := s.Accept("", p)
	if err != nil || acc.Commit == "" || acc.Path != "inbox/new-note.md" {
		t.Fatalf("%+v %v", acc, err)
	}
	if msg := gitOut(t, vault, "log", "-1", "--format=%s"); msg != "brain: add new-note" {
		t.Fatalf("message %q", msg)
	}
}

// The sweep writes a pending candidate on its own, under the accept lock;
// the log lists it, and Undo makes it undone for good.
func TestSweepAppliesLogsAndUndoes(t *testing.T) {
	s, vault := newBrainForTest(t)
	gitInit(t, vault)
	sw := s.lazySweeper()
	if sw.Lock != &s.accepting {
		t.Fatal("the sweep's writes hold the accept lock")
	}
	if sw.LockFile != filepath.Join(s.data(), "brain-sweep.lock") {
		t.Fatalf("one sweeper per data dir: lock %q", sw.LockFile)
	}
	t.Cleanup(sw.Release)
	sw.Settings = func() sweep.Settings { return sweep.Settings{On: true, Idle: time.Hour, PerHour: 1} }
	addCandidates(t, s,
		&sweep.Candidate{ID: "c1", Agent: "claude", Session: "0123abcd-x", Action: "new", Slug: "rerun-ci", Type: "feedback",
			Description: "Rerun CI on races", Body: "Rerun.", Confidence: "high", State: "pending", Created: time.Now()},
		&sweep.Candidate{ID: "c2", Agent: "claude", Session: "0123abcd-x", Action: "new", Slug: "broken", Type: "feedback",
			Description: "Broken", Body: "b", State: "failed", Reason: "refused"})
	if _, err := sw.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	log, err := s.SweepLog()
	if err != nil || log.NoGit || len(log.Added) != 1 || len(log.Waiting) != 0 || len(log.NotWritten) != 1 {
		t.Fatalf("%+v %v", log, err)
	}
	a := log.Added[0]
	if a.ID != "c1" || a.State != "applied" || a.Path != "rerun-ci.md" || a.Commit != gitOut(t, vault, "rev-parse", "HEAD") || a.AppliedAt.IsZero() {
		t.Fatalf("%+v", a)
	}
	if cards, _ := s.SweepCandidates(); len(cards) != 0 {
		t.Fatal("an applied candidate is not a proposal")
	}
	if err := s.Undo(a.Commit); err != nil {
		t.Fatal(err)
	}
	log, _ = s.SweepLog()
	if u := log.Added[0]; u.State != "undone" || u.Commit != a.Commit || u.Path != "rerun-ci.md" {
		t.Fatalf("after undo %+v", u)
	}
	head := gitOut(t, vault, "rev-parse", "HEAD")
	if _, err := sw.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(vault, "rerun-ci.md")); !os.IsNotExist(err) || gitOut(t, vault, "rev-parse", "HEAD") != head {
		t.Fatal("an undone note is not written again")
	}
}

func TestSweepLogSaysWhenTheVaultHasNoGit(t *testing.T) {
	s, _ := newBrainForTest(t)
	log, err := s.SweepLog()
	if err != nil || !log.NoGit || log.Added == nil {
		t.Fatalf("%+v %v", log, err)
	}
}

// brain.sweep_model empty is Claude Code's default (no --model); a chosen
// model is passed. The budget falls back to the schema's default.
func TestSweepModelAndBudgetFollowSettings(t *testing.T) {
	dir := t.TempDir()
	st := settings.New(prefs.Open(filepath.Join(dir, "prefs.json")), filepath.Join(dir, "config.toml"))
	s := &BrainService{st: st}
	if m := s.sweepModel(); m != "" {
		t.Errorf("default sweep model %q; want empty for Claude Code's default", m)
	}
	if err := st.Set("brain.sweep_model", "sonnet"); err != nil {
		t.Fatal(err)
	}
	if m := s.sweepModel(); m != "sonnet" {
		t.Errorf("sweep model %q; want sonnet", m)
	}
	if b := (&BrainService{}).sweepBudget(); b != settings.Default("brain.sweep_budget_usd") {
		t.Errorf("budget without settings %v; want the schema default %v", b, settings.Default("brain.sweep_budget_usd"))
	}
}
