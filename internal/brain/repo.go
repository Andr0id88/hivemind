package brain

import (
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/Andr0id88/hivemind/internal/gitroot"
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
	_, r := gitroot.Find(dir)
	repoRoots.Store(dir, r)
	return r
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
