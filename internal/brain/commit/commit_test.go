package commit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// status is `git status --porcelain` untrimmed, so " M a.md" keeps its space.
func status(t *testing.T, dir string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func repo(t *testing.T) string {
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "config", "user.email", "t@example.com")
	git(t, dir, "config", "user.name", "T")
	write(t, dir, "a.md", "a\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func TestCommitOnlyTheWrittenFiles(t *testing.T) {
	dir := repo(t)
	write(t, dir, "new.md", "n\n")
	write(t, dir, "a.md", "my own edit\n") // the user's own, uncommitted
	write(t, dir, "staged.md", "s\n")
	git(t, dir, "add", "staged.md") // the user staged this themselves
	sha, err := Commit(dir, []string{"new.md"}, "brain: add new (session abc)")
	if err != nil {
		t.Fatal(err)
	}
	if files := git(t, dir, "show", "--name-only", "--format=", sha); files != "new.md" {
		t.Fatalf("commit holds %q", files)
	}
	if st := status(t, dir); !strings.Contains(st, " M a.md") || !strings.Contains(st, "A  staged.md") {
		t.Fatalf("the user's changes must stay as they were:\n%s", st)
	}
	if msg := git(t, dir, "log", "-1", "--format=%B"); strings.Contains(msg, "Co-Authored-By") {
		t.Fatal("no attribution trailer")
	}
}

// Dirty names the files, of those asked about, that hold changes not
// committed: edited, staged or untracked. Paths are literal.
func TestDirty(t *testing.T) {
	dir := repo(t)
	write(t, dir, "b.md", "b\n")
	write(t, dir, "a[1].md", "x\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "more")
	write(t, dir, "a.md", "edited\n")
	write(t, dir, "u.md", "untracked\n")
	write(t, dir, "a1.md", "would match a[1].md as a glob\n")
	got, err := Dirty(dir, []string{"a.md", "b.md", "u.md", "a[1].md", "missing.md"})
	if err != nil || strings.Join(got, ",") != "a.md,u.md" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := Dirty(dir, []string{"b.md"}); err != nil || len(got) != 0 {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := Dirty(t.TempDir(), []string{"a.md"}); !errors.Is(err, ErrNoGit) {
		t.Fatalf("no git: %v", err)
	}
}

func TestUndo(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "updated\n")
	sha, err := Commit(dir, []string{"a.md"}, "brain: update a (session abc)")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "n.md", "n\n")
	sha2, err := Commit(dir, []string{"n.md"}, "brain: add n (session abc)")
	if err != nil {
		t.Fatal(err)
	}
	if err := Undo(dir, sha); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(b) != "a\n" {
		t.Fatalf("a.md = %q", b)
	}
	if err := Undo(dir, sha2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "n.md")); !os.IsNotExist(err) {
		t.Fatal("undoing an add removes the note")
	}
}

func TestUndoRefusesAfterALaterChange(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "updated\n")
	sha, err := Commit(dir, []string{"a.md"}, "brain: update a")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.md", "edited after\n")
	if err := Undo(dir, sha); err == nil {
		t.Fatal("an uncommitted change since the accept must block undo")
	}
}

func TestNoGit(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", "a\n")
	if _, err := Commit(dir, []string{"a.md"}, "m"); !errors.Is(err, ErrNoGit) {
		t.Fatalf("err = %v", err)
	}
	inner := filepath.Join(repo(t), "sub")
	os.MkdirAll(inner, 0o755)
	if _, err := Commit(inner, []string{"x.md"}, "m"); !errors.Is(err, ErrNoGit) {
		t.Fatal("a vault inside another repository is not its own repository")
	}
}

func TestSpaceInName(t *testing.T) {
	dir := repo(t)
	write(t, dir, "my note.md", "n\n")
	sha, err := Commit(dir, []string{"my note.md"}, "brain: add my note")
	if err != nil {
		t.Fatal(err)
	}
	if files := git(t, dir, "show", "--name-only", "--format=", sha); files != "my note.md" {
		t.Fatalf("commit holds %q", files)
	}
	if err := Undo(dir, sha); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "my note.md")); !os.IsNotExist(err) {
		t.Fatal("note should be gone")
	}
}

func TestGlobNameIsLiteral(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a1.md", "one\n")
	git(t, dir, "add", "a1.md")
	git(t, dir, "commit", "-q", "-m", "a1")
	write(t, dir, "a1.md", "my edit\n")
	write(t, dir, "a[1].md", "n\n")
	sha, err := Commit(dir, []string{"a[1].md"}, "brain: add glob")
	if err != nil {
		t.Fatal(err)
	}
	if files := git(t, dir, "show", "--name-only", "--format=", sha); files != "a[1].md" {
		t.Fatalf("commit holds %q", files)
	}
	if st := status(t, dir); !strings.Contains(st, " M a1.md") {
		t.Fatalf("a1.md must stay modified and unstaged:\n%s", st)
	}
	if err := Undo(dir, sha); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a1.md")); string(b) != "my edit\n" {
		t.Fatalf("a1.md = %q", b)
	}
}

func TestUndoRefusesAfterALaterCommit(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "updated\n")
	sha, err := Commit(dir, []string{"a.md"}, "brain: update a")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.md", "later\n")
	git(t, dir, "commit", "-q", "-am", "later")
	if err := Undo(dir, sha); err == nil {
		t.Fatal("a later commit must block undo")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(b) != "later\n" {
		t.Fatalf("a.md = %q", b)
	}
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Two notes added in one folder: each add also appends a line to its
// MEMORY.md. The first is undone after the second: its note and its line
// go, the second's stay.
func TestUndoAnEarlierAddInTheSameFolder(t *testing.T) {
	dir := repo(t)
	write(t, dir, "MEMORY.md", "# Index\n")
	git(t, dir, "add", "MEMORY.md")
	git(t, dir, "commit", "-q", "-m", "index")
	write(t, dir, "one.md", "one\n")
	write(t, dir, "MEMORY.md", "# Index\n- [one](one.md)\n")
	first, err := Commit(dir, []string{"one.md", "MEMORY.md"}, "brain: add one")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "two.md", "two\n")
	write(t, dir, "MEMORY.md", "# Index\n- [one](one.md)\n- [two](two.md)\n")
	if _, err := Commit(dir, []string{"two.md", "MEMORY.md"}, "brain: add two"); err != nil {
		t.Fatal(err)
	}
	if err := Undo(dir, first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "one.md")); !os.IsNotExist(err) {
		t.Fatal("the first note is gone")
	}
	if got := read(t, dir, "MEMORY.md"); got != "# Index\n- [two](two.md)\n" {
		t.Fatalf("MEMORY.md = %q", got)
	}
	if read(t, dir, "two.md") != "two\n" || status(t, dir) != "" {
		t.Fatal("the second note stays, and all is committed")
	}
	if msg := git(t, dir, "log", "-1", "--format=%s"); msg != "brain: undo "+first[:7] {
		t.Fatalf("message %q", msg)
	}
}

// An append, then a later append to the same note: undoing the first takes
// out exactly its lines.
func TestUndoAnEarlierAppend(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "a\n\nfirst fact\n")
	first, err := Commit(dir, []string{"a.md"}, "brain: append a")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.md", "a\n\nfirst fact\n\nsecond fact\n")
	if _, err := Commit(dir, []string{"a.md"}, "brain: append a"); err != nil {
		t.Fatal(err)
	}
	if err := Undo(dir, first); err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, "a.md"); got != "a\n\nsecond fact\n" {
		t.Fatalf("a.md = %q", got)
	}
}

func TestUndoRefusesWhenTheLinesAreGone(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "a\nadded\n")
	first, err := Commit(dir, []string{"a.md"}, "brain: append a")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "a.md", "a\nadded, then edited\nmore\n")
	git(t, dir, "commit", "-q", "-am", "edit")
	if err := Undo(dir, first); err == nil {
		t.Fatal("the appended line was changed since: undo by hand")
	}
	if got := read(t, dir, "a.md"); got != "a\nadded, then edited\nmore\n" {
		t.Fatalf("a.md = %q", got)
	}
}

// A line or block the file now holds twice may be the user's copy: undo
// does not guess which to take out.
func TestUndoRefusesWhenItsLinesAreThereTwice(t *testing.T) {
	for _, tc := range []struct{ name, file, base, added, later string }{
		{"index", "MEMORY.md", "# Index\n", "# Index\n- [one](one.md)\n", "# Index\n- [one](one.md)\n- [one](one.md)\n- [two](two.md)\n"},
		{"note", "b.md", "b\n", "b\n\nfact\n", "b\n\nfact\n\nfact\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := repo(t)
			write(t, dir, tc.file, tc.base)
			git(t, dir, "add", tc.file)
			git(t, dir, "commit", "-q", "-m", "base")
			write(t, dir, tc.file, tc.added)
			first, err := Commit(dir, []string{tc.file}, "brain: add")
			if err != nil {
				t.Fatal(err)
			}
			write(t, dir, tc.file, tc.later)
			git(t, dir, "commit", "-q", "-am", "later")
			if err := Undo(dir, first); err == nil || !strings.Contains(err.Error(), "undo it by hand") {
				t.Fatalf("err = %v", err)
			}
			if read(t, dir, tc.file) != tc.later {
				t.Fatal("untouched")
			}
		})
	}
}

// A note the commit made, changed by a later commit, is not deleted.
func TestUndoRefusesAChangedCreatedNote(t *testing.T) {
	dir := repo(t)
	write(t, dir, "n.md", "n\n")
	first, err := Commit(dir, []string{"n.md"}, "brain: add n")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "n.md", "n\nmine\n")
	git(t, dir, "commit", "-q", "-am", "mine")
	if err := Undo(dir, first); err == nil {
		t.Fatal("a note edited since is kept")
	}
	if read(t, dir, "n.md") != "n\nmine\n" {
		t.Fatal("untouched")
	}
}

func TestUndoKeepsUsersStagedFile(t *testing.T) {
	dir := repo(t)
	write(t, dir, "n.md", "n\n")
	sha, err := Commit(dir, []string{"n.md"}, "brain: add n")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "staged.md", "s\n")
	git(t, dir, "add", "staged.md")
	if err := Undo(dir, sha); err != nil {
		t.Fatal(err)
	}
	if st := status(t, dir); st != "A  staged.md\n" {
		t.Fatalf("status:\n%s", st)
	}
}

func TestCommitFailureLeavesIndexAlone(t *testing.T) {
	dir := repo(t)
	write(t, dir, "new.md", "n\n")

	git(t, dir, "config", "user.name", "") // commit refuses an empty name
	if _, err := Commit(dir, []string{"new.md"}, "brain: add new"); err == nil {
		t.Fatal("expected the commit to fail")
	}
	if staged := git(t, dir, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("index holds %q", staged)
	}

	git(t, dir, "config", "user.name", "T")
	lock := filepath.Join(dir, ".git", "index.lock")
	write(t, filepath.Join(dir, ".git"), "index.lock", "")
	if _, err := Commit(dir, []string{"new.md"}, "brain: add new"); err == nil {
		t.Fatal("expected the add to fail")
	}
	os.Remove(lock)
	if staged := git(t, dir, "diff", "--cached", "--name-only"); staged != "" {
		t.Fatalf("index holds %q", staged)
	}
}

func TestUndoWithShortSHA(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "updated\n")
	sha, err := Commit(dir, []string{"a.md"}, "brain: update a")
	if err != nil {
		t.Fatal(err)
	}
	if err := Undo(dir, "--all"); err == nil {
		t.Fatal("an option is not a commit")
	}
	if err := Undo(dir, sha[:7]); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(b) != "a\n" {
		t.Fatalf("a.md = %q", b)
	}
}

// Snapshot commits the files it is given as they are on disk, an untracked
// one too, in a commit of their own; every other change, staged or not,
// stays as it was.
func TestSnapshotCommitsOnlyTheGivenFiles(t *testing.T) {
	dir := repo(t)
	write(t, dir, "b.md", "b\n")
	git(t, dir, "add", "b.md")
	git(t, dir, "commit", "-q", "-m", "b")
	write(t, dir, "a.md", "an agent's edit\n")    // touched, dirty
	write(t, dir, "u[1].md", "an agent's note\n") // touched, untracked
	write(t, dir, "b.md", "unrelated edit\n")     // not touched
	write(t, dir, "staged.md", "s\n")
	git(t, dir, "add", "staged.md")
	write(t, dir, "loose.md", "l\n") // untracked, not touched
	sha, err := Snapshot(dir, []string{"a.md", "u[1].md"})
	if err != nil {
		t.Fatal(err)
	}
	if sha != git(t, dir, "rev-parse", "HEAD") {
		t.Fatal("the snapshot is HEAD")
	}
	if files := git(t, dir, "show", "--name-only", "--format=", sha); files != "a.md\nu[1].md" {
		t.Fatalf("snapshot holds %q", files)
	}
	if msg := git(t, dir, "log", "-1", "--format=%B"); msg != "vault: save changes before the sweep (2 files)" {
		t.Fatalf("message %q", msg)
	}
	if got := git(t, dir, "show", sha+":a.md"); got != "an agent's edit" {
		t.Fatalf("a.md as on disk: %q", got)
	}
	if st := status(t, dir); st != " M b.md\nA  staged.md\n?? loose.md\n" {
		t.Fatalf("everything else stays as it was:\n%s", st)
	}
	if _, err := Snapshot(t.TempDir(), []string{"a.md"}); !errors.Is(err, ErrNoGit) {
		t.Fatalf("no git: %v", err)
	}
	write(t, dir, "a.md", "again\n")
	if _, err := Snapshot(dir, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if msg := git(t, dir, "log", "-1", "--format=%B"); msg != "vault: save changes before the sweep (1 file)" {
		t.Fatalf("message %q", msg)
	}
}

// A snapshot that cannot be made (another git holds the index) is an
// error, and leaves the index as it was.
func TestSnapshotFailure(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "edit\n")
	head := git(t, dir, "rev-parse", "HEAD")
	write(t, filepath.Join(dir, ".git"), "index.lock", "")
	if _, err := Snapshot(dir, []string{"a.md"}); err == nil {
		t.Fatal("expected an error")
	}
	os.Remove(filepath.Join(dir, ".git", "index.lock"))
	if git(t, dir, "rev-parse", "HEAD") != head || status(t, dir) != " M a.md\n" {
		t.Fatal("nothing committed or staged")
	}
}

// Agents' memory saves keep MEMORY.md dirty: undoing a sweep's add first
// saves those changes in a commit of their own, then takes out only the
// sweep's lines. The agent's line stays, committed.
func TestUndoSavesDirtyFilesFirst(t *testing.T) {
	dir := repo(t)
	write(t, dir, "MEMORY.md", "- [A](a.md)\n")
	git(t, dir, "add", "MEMORY.md")
	git(t, dir, "commit", "-q", "-m", "index")
	write(t, dir, "n.md", "n\n")
	write(t, dir, "MEMORY.md", "- [A](a.md)\n- [N](n.md) — the sweep's\n")
	sha, err := Commit(dir, []string{"n.md", "MEMORY.md"}, "brain: add n")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "MEMORY.md", "- [A](a.md)\n- [N](n.md) — the sweep's\n- [Agent](agent.md) — an agent's save\n")
	write(t, dir, "elsewhere.md", "not the undo's\n")
	if err := Undo(dir, sha); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "n.md")); err == nil {
		t.Fatal("the sweep's note is gone")
	}
	if got := read(t, dir, "MEMORY.md"); got != "- [A](a.md)\n- [Agent](agent.md) — an agent's save\n" {
		t.Fatalf("MEMORY.md = %q", got)
	}
	if msg := git(t, dir, "log", "-1", "--format=%s", "HEAD^"); msg != "vault: save changes before undo (1 file)" {
		t.Fatalf("snapshot message %q", msg)
	}
	if files := git(t, dir, "show", "--name-only", "--format=", "HEAD^"); files != "MEMORY.md" {
		t.Fatalf("snapshot holds %q", files)
	}
	if !strings.Contains(git(t, dir, "show", "HEAD^:MEMORY.md"), "an agent's save") {
		t.Fatal("the agent's line is committed in the snapshot")
	}
	if st := status(t, dir); st != "?? elsewhere.md\n" {
		t.Fatalf("status:\n%s", st)
	}
}

// A snapshot that cannot be made refuses the undo, and changes nothing.
func TestUndoSnapshotFailureRefuses(t *testing.T) {
	dir := repo(t)
	write(t, dir, "n.md", "n\n")
	sha, err := Commit(dir, []string{"n.md"}, "brain: add n")
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "n.md", "n\nmine\n")
	write(t, filepath.Join(dir, ".git"), "index.lock", "")
	err = Undo(dir, sha)
	os.Remove(filepath.Join(dir, ".git", "index.lock"))
	if err == nil || !strings.Contains(err.Error(), "could not save the changes in n.md before undoing") {
		t.Fatalf("err = %v", err)
	}
	if read(t, dir, "n.md") != "n\nmine\n" || git(t, dir, "rev-parse", "HEAD") != sha || status(t, dir) != " M n.md\n" {
		t.Fatal("nothing changed")
	}
}

// A path asked about twice is one file, counted once.
func TestDirtyAndSnapshotCountEachFileOnce(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.md", "edit\n")
	if got, err := Dirty(dir, []string{"a.md", "a.md", "./a.md"}); err != nil || len(got) != 1 {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := Snapshot(dir, []string{"a.md", "a.md"}); err != nil {
		t.Fatal(err)
	}
	if msg := git(t, dir, "log", "-1", "--format=%s"); msg != "vault: save changes before the sweep (1 file)" {
		t.Fatalf("message %q", msg)
	}
}
