// Package gitroot finds working trees without executing Git or repository configuration.
package gitroot

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Read only short metadata files, never devices or FIFOs in a project.
func line(path string) string {
	const limit = 8192
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(b) > limit {
		return ""
	}
	return strings.TrimRight(string(b), "\r\n")
}

func resolve(dir, name string) string {
	if filepath.IsAbs(name) {
		return filepath.Clean(name)
	}
	return filepath.Join(dir, name)
}

// Metadata returns the Git directory for a worktree, or "" for an empty
// marker or a broken link. Both regular and linked worktrees have a HEAD.
func Metadata(dir string) string {
	git := filepath.Join(dir, ".git")
	st, err := os.Lstat(git)
	if err != nil {
		return ""
	}
	if !st.IsDir() {
		name, ok := strings.CutPrefix(line(git), "gitdir: ")
		if !ok || name == "" {
			return ""
		}
		git = resolve(dir, name)
	}
	if head, err := os.Stat(filepath.Join(git, "HEAD")); err == nil && head.Mode().IsRegular() {
		return git
	}
	return ""
}

// Find returns the nearest worktree and its main worktree. A submodule or
// a linked checkout of a bare repo has no other main worktree to name.
func Find(dir string) (worktree, main string) {
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if git := Metadata(d); git != "" {
			if common := line(filepath.Join(git, "commondir")); common != "" {
				if root := resolve(git, common); filepath.Base(root) == ".git" {
					return d, filepath.Dir(root)
				}
			}
			return d, d
		}
		if filepath.Dir(d) == d {
			return "", ""
		}
	}
}
