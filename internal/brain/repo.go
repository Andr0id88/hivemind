package brain

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

// repoRoots caches RepoRoot per directory: a session's directory is asked
// about on every sweep and every view.
var repoRoots sync.Map // string -> string

// RepoRoot is the main worktree of the git repository dir is in, "" when
// it is in none: what Claude Code keys a project's memory folder on, so a
// worktree or a subdirectory shares its repository's. Read from the files
// git keeps, without running git. A directory since removed (a worktree
// cleaned up) is the repository of the nearest directory above it that is
// still there.
func RepoRoot(dir string) string {
	dir = filepath.Clean(dir)
	if r, ok := repoRoots.Load(dir); ok {
		return r.(string)
	}
	r := repoRoot(dir)
	repoRoots.Store(dir, r)
	return r
}

func repoRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		fi, err := os.Lstat(filepath.Join(d, ".git"))
		switch {
		case err == nil && fi.IsDir():
			return d
		case err == nil && fi.Mode().IsRegular():
			return linkedRoot(d)
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// linkedRoot is the main worktree of the worktree at d, whose .git is a
// file naming its git dir. A git dir with no commondir (a submodule's) is
// its own repository: d.
func linkedRoot(d string) string {
	b, err := os.ReadFile(filepath.Join(d, ".git"))
	if err != nil {
		return d
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return d
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(d, gitdir)
	}
	c, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
	if err != nil {
		return d
	}
	common := strings.TrimSpace(string(c))
	if !filepath.IsAbs(common) {
		common = filepath.Join(gitdir, common)
	}
	common = filepath.Clean(common)
	if filepath.Base(common) != ".git" {
		return d // a bare repository has no main worktree to name
	}
	return filepath.Dir(common)
}

// FolderFor is Where{Maps: maps}.Folder(dir).
func FolderFor(maps []Mapping, dir string) (string, bool) { return Where{Maps: maps}.Folder(dir) }

// Where finds the vault folder a session's directory writes its memory to.
type Where struct {
	Maps []Mapping
	// Vault tells whether a folder holds a MEMORY.md; nil is a vault with
	// none.
	Vault *Vault
	// Owner is the repository of a Hivemind worktree, from its task, also
	// once the worktree is removed; "" for any other directory. Nil for
	// none.
	Owner func(dir string) string
}

// Folder is the vault folder a session in dir writes its memory to, as
// Claude Code picks it: its git repository's folder, for a worktree or a
// subdirectory too, else the folder mapped to dir itself ("" for the vault
// root). ok is false when there is none. A directory since removed, in no
// repository git or Hivemind knows, keeps its own folder only when that
// holds a MEMORY.md: a stray folder of a removed worktree is never loaded
// by Claude Code, so the session is better read as being about anything.
func (w Where) Folder(dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	dir = filepath.Clean(dir)
	root := RepoRoot(dir)
	if root == "" && w.Owner != nil {
		root = w.Owner(dir)
	}
	if root != "" {
		for _, m := range w.Maps {
			if m.Project != "" && filepath.Clean(m.Project) == filepath.Clean(root) {
				return folderName(m.Folder), true
			}
		}
	}
	_, statErr := os.Stat(dir)
	for _, m := range w.Maps {
		if m.Project == "" || filepath.Clean(m.Project) != dir {
			continue
		}
		f := folderName(m.Folder)
		if statErr != nil && root == "" && (w.Vault == nil || w.Vault.Note(path.Join(f, "MEMORY.md")) == nil) {
			return "", false
		}
		return f, true
	}
	return "", false
}

// folderName is a mapping's folder as the vault's paths name it: the
// root is "", not ".".
func folderName(f string) string {
	if f == "." {
		return ""
	}
	return f
}
