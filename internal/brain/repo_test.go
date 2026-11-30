package brain

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// A repository with a worktree inside it (.claude/worktrees) and one far
// away (as Hivemind's own worktrees are), and a directory in no repository.
func repos(t *testing.T) (repo, inner, outer, plain string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo = filepath.Join(base, "repo", "my-app") // a dash: the encoded name cannot be guessed back
	os.MkdirAll(filepath.Join(repo, "internal", "pkg"), 0o755)
	git(t, repo, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(repo, "README.md"), []byte("x\n"), 0o644)
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-q", "-m", "x")
	inner = filepath.Join(repo, ".claude", "worktrees", "fix")
	git(t, repo, "worktree", "add", "-q", "-b", "fix", inner)
	outer = filepath.Join(base, "share", "hivemind", "worktrees", "app", "task-1")
	os.MkdirAll(filepath.Dir(outer), 0o755)
	git(t, repo, "worktree", "add", "-q", "-b", "task-1", outer)
	plain = filepath.Join(base, "notes")
	os.MkdirAll(plain, 0o755)
	return
}

func TestRepoRootFollowsGit(t *testing.T) {
	repo, inner, outer, plain := repos(t)
	for dir, want := range map[string]string{
		repo:                                    repo,
		filepath.Join(repo, "internal", "pkg"):  repo,
		inner:                                   repo,
		filepath.Join(inner, "README.md", ".."): repo,
		outer:                                   repo,
		filepath.Join(repo, ".claude", "worktrees", "gone"): repo, // a worktree since removed
		plain: "",
	} {
		if got := RepoRoot(dir); got != want {
			t.Errorf("RepoRoot(%s) = %q, want %q", dir, got, want)
		}
	}
}

func TestFolderForMapsWorktreesAndSubdirsToTheRepo(t *testing.T) {
	repo, inner, outer, plain := repos(t)
	maps := []Mapping{
		{Folder: "projects/app", Project: repo},
		{Folder: "projects/notes", Project: plain},
		{Folder: "", Project: filepath.Dir(plain)}, // the vault root, for the dir above
	}
	for dir, want := range map[string]string{
		repo:                                   "projects/app",
		inner:                                  "projects/app",
		outer:                                  "projects/app",
		filepath.Join(repo, "internal", "pkg"): "projects/app",
		plain:                                  "projects/notes",
		filepath.Join(plain, "sub"):            "", // not a repo: only an exact match counts, as before
	} {
		if got, ok := FolderFor(maps, dir); got != want || (want != "" && !ok) {
			t.Errorf("FolderFor(%s) = %q, %v, want %q", dir, got, ok, want)
		}
	}
	if _, ok := FolderFor(maps, filepath.Join(plain, "sub")); ok {
		t.Error("a dir in no repo and with no mapping has no folder")
	}
}

func TestMappingsNameTheRepoOfAWorktreeSession(t *testing.T) {
	repo, inner, _, _ := repos(t)
	home := t.TempDir()
	vault := filepath.Join(home, "vault")
	os.MkdirAll(filepath.Join(vault, "projects", "app"), 0o755)
	// Claude Code's folder for the repository, named as it names it; the
	// session ran only in the worktree, so its name comes from git.
	proj := filepath.Join(home, ".claude", "projects", encode(repo))
	os.MkdirAll(proj, 0o755)
	os.Symlink(filepath.Join(vault, "projects", "app"), filepath.Join(proj, "memory"))
	ms := Mappings(filepath.Join(home, ".claude"), vault, []string{inner})
	if len(ms) != 1 || ms[0].Project != repo || ms[0].Folder != "projects/app" {
		t.Fatalf("mappings = %+v", ms)
	}
}

// A Hivemind worktree is removed when its task ends, hours before the
// sweep reads its session: Hivemind's task store still names its repo.
func TestWhereFindsTheRepoOfARemovedHivemindWorktree(t *testing.T) {
	repo, _, _, _ := repos(t)
	gone := filepath.Join(t.TempDir(), "share", "hivemind", "worktrees", "my-app-1a2b")
	maps := []Mapping{
		{Folder: "projects/app", Project: repo},
		{Folder: "projects/stray", Project: gone}, // Claude Code's folder for the worktree itself
	}
	w := Where{Maps: maps, Owner: func(dir string) string {
		if dir == gone || strings.HasPrefix(dir, gone+"/") {
			return repo
		}
		return ""
	}}
	for _, dir := range []string{gone, filepath.Join(gone, "internal")} {
		if f, ok := w.Folder(dir); f != "projects/app" || !ok {
			t.Errorf("Folder(%s) = %q, %v", dir, f, ok)
		}
	}
}

// A directory that is gone, in no repository anyone knows, is not held to
// a stray exact-path folder: one with no MEMORY.md is never loaded by
// Claude Code. With no folder, the sweep treats the session as catch-all.
func TestWhereSkipsAStrayFolderOfARemovedDir(t *testing.T) {
	_, _, _, plain := repos(t)
	v := tidyVault(t, map[string]string{
		"projects/stray/note.md":  "x\n",
		"projects/kept/MEMORY.md": "- [a](a.md)\n",
		"projects/live/note.md":   "x\n",
	})
	gone, goneKept := filepath.Join(plain, "gone"), filepath.Join(plain, "gone-kept")
	maps := []Mapping{
		{Folder: "projects/stray", Project: gone},
		{Folder: "projects/kept", Project: goneKept},
		{Folder: "projects/live", Project: plain},
		{Folder: ".", Project: filepath.Dir(plain)},
	}
	w := Where{Maps: maps, Vault: v}
	for dir, want := range map[string]struct {
		folder string
		ok     bool
	}{
		gone:                {"", false},
		goneKept:            {"projects/kept", true},
		plain:               {"projects/live", true}, // there: as before, index or not
		filepath.Dir(plain): {"", true},              // the vault root is "", not "."
	} {
		if f, ok := w.Folder(dir); f != want.folder || ok != want.ok {
			t.Errorf("Folder(%s) = %q, %v, want %q, %v", dir, f, ok, want.folder, want.ok)
		}
	}
}
