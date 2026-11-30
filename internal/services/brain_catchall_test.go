package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/tasks"
)

// brain.sweep_catchall_folders is folders split on commas, "." the vault
// root; its default is the root alone.
func TestCatchAllFolders(t *testing.T) {
	for in, want := range map[string][]string{
		".,projects/repo":           {"", "projects/repo"},
		" . , projects/repo/ ,, x ": {"", "projects/repo", "x"},
		"":                          {},
	} {
		if got := catchAll(in); !slices.Equal(got, want) {
			t.Errorf("catchAll(%q) = %q, want %q", in, got, want)
		}
	}
	if got := (&BrainService{}).sweepSettings().CatchAll; !slices.Equal(got, []string{""}) {
		t.Errorf("default catch-alls = %q", got)
	}
}

// A session in a Hivemind worktree removed since (its task ended) maps to
// its repository's folder, from the task store.
func TestSweepFolderOfARemovedHivemindWorktree(t *testing.T) {
	s, vault := brainHub(t)
	data := s.data()
	repo := filepath.Join(data, "repos", "my-app")
	os.MkdirAll(repo, 0o755)
	wt := filepath.Join(data, "worktrees", "my-app-1a2b") // removed: never made
	b, _ := json.Marshal([]tasks.Task{{ID: "t1", Repo: repo, Worktree: wt, State: tasks.Merged}})
	os.WriteFile(filepath.Join(data, "tasks.json"), b, 0o600)
	home, _ := os.UserHomeDir()
	link := filepath.Join(home, ".claude", "projects", regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-"))
	os.MkdirAll(link, 0o755)
	os.Symlink(filepath.Join(vault, "projects", "alpha"), filepath.Join(link, "memory"))
	for dir, want := range map[string]string{wt: repo, filepath.Join(wt, "sub"): repo, filepath.Join(data, "worktrees"): "", "/elsewhere": ""} {
		if got := s.owner(dir); got != want {
			t.Errorf("owner(%s) = %q, want %q", dir, got, want)
		}
	}
	v, err := s.open()
	if err != nil {
		t.Fatal(err)
	}
	if f, ok := s.lazySweeper().Folder(v, wt); f != "projects/alpha" || !ok {
		t.Fatalf("folder of a removed worktree = %q, %v", f, ok)
	}
}

// Home.md and "_" folders are not counted as notes.
func TestStatusCountsMemoriesOnly(t *testing.T) {
	s, vault := brainHub(t)
	before, _ := s.Status()
	os.WriteFile(filepath.Join(vault, "Home.md"), []byte("# Home\n"), 0o644)
	os.MkdirAll(filepath.Join(vault, "_templates"), 0o755)
	os.WriteFile(filepath.Join(vault, "_templates", "memory.md"), []byte("---\ntype: user\n---\nx\n"), 0o644)
	after, err := s.Status()
	if err != nil || after.Notes != before.Notes || after.Types["user"] != before.Types["user"] {
		t.Fatalf("before %+v, after %+v (%v)", before, after, err)
	}
}
