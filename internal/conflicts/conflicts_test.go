package conflicts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/tasks"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func setup(t *testing.T) (*tasks.Store, string) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.org", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.org", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"} {
		t.Setenv(k, v)
	}
	r := t.TempDir()
	git(t, r, "init", "-q", "-b", "main")
	var lines []string
	for i := 1; i <= 40; i++ {
		lines = append(lines, "line")
	}
	os.WriteFile(filepath.Join(r, "store.go"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
	os.WriteFile(filepath.Join(r, "other.go"), []byte("x\n"), 0o644)
	git(t, r, "add", ".")
	git(t, r, "commit", "-qm", "first")
	return tasks.Open(filepath.Join(t.TempDir(), "data")), r
}

// edit replaces lines from..to (1-based) of file in a worktree.
func edit(t *testing.T, wt, file string, from, to int) {
	b, _ := os.ReadFile(filepath.Join(wt, file))
	ls := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for i := from - 1; i < to && i < len(ls); i++ {
		ls[i] = "changed " + wt
	}
	os.WriteFile(filepath.Join(wt, file), []byte(strings.Join(ls, "\n")+"\n"), 0o644)
}

func TestSameLinesSameFileAndApart(t *testing.T) {
	s, r := setup(t)
	a, _ := s.Start(r, "claude", "task a", "")
	b, _ := s.Start(r, "codex", "task b", "")
	c, _ := s.Start(r, "copilot", "task c", "")
	edit(t, a.Worktree, "store.go", 10, 15)
	edit(t, b.Worktree, "store.go", 12, 20) // overlaps a
	edit(t, c.Worktree, "store.go", 30, 32) // same file, apart
	git(t, c.Worktree, "commit", "-qam", "committed work counts too")
	f := New(s)
	got := f.Find()
	var ab, ac *Conflict
	for i := range got {
		k := got[i].A.ID + got[i].B.ID
		switch {
		case strings.Contains(k, a.ID) && strings.Contains(k, b.ID):
			ab = &got[i]
		case strings.Contains(k, a.ID) && strings.Contains(k, c.ID):
			ac = &got[i]
		}
	}
	if ab == nil || ab.File != "store.go" || !ab.Overlap || ab.Lines != "12-15" {
		t.Errorf("a and b = %+v, want an overlap on lines 12-15", ab)
	}
	if ac == nil || ac.Overlap {
		t.Errorf("a and c = %+v, want the same file without overlapping lines", ac)
	}
	if !strings.Contains(ab.Message(), "Claude Code") || !strings.Contains(ab.Message(), "lines 12-15") {
		t.Errorf("message = %q", ab.Message())
	}
}

func TestDifferentFilesAndOtherReposDoNotConflict(t *testing.T) {
	s, r := setup(t)
	a, _ := s.Start(r, "claude", "task a", "")
	b, _ := s.Start(r, "codex", "task b", "")
	edit(t, a.Worktree, "store.go", 1, 2)
	os.WriteFile(filepath.Join(b.Worktree, "other.go"), []byte("y\n"), 0o644)
	if got := New(s).Find(); len(got) != 0 {
		t.Errorf("different files: %+v", got)
	}
}

func TestCachedUntilSomethingChanges(t *testing.T) {
	s, r := setup(t)
	a, _ := s.Start(r, "claude", "task a", "")
	b, _ := s.Start(r, "codex", "task b", "")
	edit(t, a.Worktree, "store.go", 5, 5)
	f := New(s)
	f.Find()
	diffs := f.diffs
	f.Find()
	if f.diffs != diffs {
		t.Errorf("nothing changed, yet %d more diffs were read", f.diffs-diffs)
	}
	edit(t, b.Worktree, "store.go", 5, 5)
	if len(f.Find()) != 1 || f.diffs == diffs {
		t.Error("a change was not seen")
	}
}

func pair(got []Conflict, a, b string) *Conflict {
	for i := range got {
		k := got[i].A.ID + got[i].B.ID
		if strings.Contains(k, a) && strings.Contains(k, b) {
			return &got[i]
		}
	}
	return nil
}

func TestAnEditToAnAlreadyChangedFileIsSeen(t *testing.T) {
	s, r := setup(t)
	a, _ := s.Start(r, "claude", "a", "")
	b, _ := s.Start(r, "codex", "b", "")
	edit(t, a.Worktree, "store.go", 1, 2)
	edit(t, b.Worktree, "store.go", 30, 31)
	f := New(s)
	if c := pair(f.Find(), a.ID, b.ID); c == nil || c.Overlap {
		t.Fatalf("apart: %+v", c)
	}
	time.Sleep(10 * time.Millisecond)
	edit(t, a.Worktree, "store.go", 30, 30) // same status line, new lines
	if c := pair(f.Find(), a.ID, b.ID); c == nil || !c.Overlap {
		t.Errorf("a second edit to an already changed file was missed: %+v", c)
	}
}

func TestDeletedAndBinaryFilesConflict(t *testing.T) {
	s, r := setup(t)
	os.WriteFile(filepath.Join(r, "logo.png"), []byte{0x89, 'P', 'N', 'G', 0, 0, 1, 2}, 0o644)
	git(t, r, "add", ".")
	git(t, r, "commit", "-qm", "logo")
	a, _ := s.Start(r, "claude", "a", "")
	b, _ := s.Start(r, "codex", "b", "")
	os.Remove(filepath.Join(a.Worktree, "other.go"))
	os.WriteFile(filepath.Join(b.Worktree, "other.go"), []byte("y\n"), 0o644)
	os.WriteFile(filepath.Join(a.Worktree, "logo.png"), []byte{0x89, 'P', 'N', 'G', 0, 0, 9, 9}, 0o644)
	os.WriteFile(filepath.Join(b.Worktree, "logo.png"), []byte{0x89, 'P', 'N', 'G', 0, 0, 7, 7}, 0o644)
	got := New(s).Find()
	files := map[string]bool{}
	for _, c := range got {
		if c.Overlap {
			files[c.File] = true
		}
	}
	if !files["other.go"] || !files["logo.png"] {
		t.Errorf("deleted vs edited and binary vs binary should overlap: %+v", got)
	}
}

func TestAdjacentHunksAndNewFilesAndSpacedNames(t *testing.T) {
	s, r := setup(t)
	a, _ := s.Start(r, "claude", "a", "")
	b, _ := s.Start(r, "codex", "b", "")
	edit(t, a.Worktree, "store.go", 10, 15)
	edit(t, b.Worktree, "store.go", 16, 20) // touching: git conflicts on merge
	os.WriteFile(filepath.Join(a.Worktree, "new file.go"), []byte("a\n"), 0o644)
	git(t, a.Worktree, "add", ".")
	git(t, a.Worktree, "commit", "-qm", "committed new")
	os.WriteFile(filepath.Join(b.Worktree, "new file.go"), []byte("b\n"), 0o644) // untracked
	got := New(s).Find()
	var store, nf *Conflict
	for i := range got {
		switch got[i].File {
		case "store.go":
			store = &got[i]
		case "new file.go":
			nf = &got[i]
		}
	}
	if store == nil || !store.Overlap {
		t.Errorf("adjacent hunks = %+v, want an overlap", store)
	}
	if nf == nil || !nf.Overlap {
		t.Errorf("one committed and one untracked new file with a space = %+v", nf)
	}
}

func TestDifferentStartingPointsCompareFilesOnly(t *testing.T) {
	s, r := setup(t)
	a, _ := s.Start(r, "claude", "a", "")
	os.WriteFile(filepath.Join(r, "unrelated.go"), []byte("u\n"), 0o644)
	git(t, r, "add", ".")
	git(t, r, "commit", "-qm", "main moved")
	b, _ := s.Start(r, "codex", "b", "")
	edit(t, a.Worktree, "store.go", 10, 12)
	edit(t, b.Worktree, "store.go", 30, 31)
	c := pair(New(s).Find(), a.ID, b.ID)
	if c == nil || c.Lines != "" || !strings.Contains(c.Message(), "different starting points") {
		t.Errorf("tasks from different commits = %+v (%s)", c, c.Message())
	}
}

func TestChangedLinesAreNeverTakenForHeaders(t *testing.T) {
	ch := parse("diff --git a/x.md b/x.md\nindex 1..2 100644\n--- a/x.md\n+++ b/x.md\n@@ -3 +3 @@\n-old\n+++ b/evil.go\n@@ -9,0 +10 @@\n+--- a/other\n" +
		"diff --git a/sp ace.go b/sp ace.go\n--- a/sp ace.go\t\n+++ b/sp ace.go\t\n@@ -0,0 +1 @@\n+x\n")
	if len(ch) != 2 || ch["x.md"] == nil || ch["sp ace.go"] == nil {
		t.Fatalf("files = %v", ch)
	}
	if got := ch["x.md"].spans; len(got) != 2 || got[0] != (span{3, 3}) || got[1] != (span{9, 9}) {
		t.Errorf("spans = %v", got)
	}
	if lines([]span{{1, 1}}, []span{{1, 1}}) == "0" {
		t.Error("lines 0")
	}
}
