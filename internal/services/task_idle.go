package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Serializes in-process task launch and guarded task metadata/files changes.
// Other processes and manual terminal commands remain outside this lock.
var taskWorktreeMu sync.Mutex

// Terminal cwd values normally use physical paths. Task metadata can retain a
// symlink alias, including a symlink in an ancestor of the data directory.
// Resolve both sides before comparing; an unreadable identity is not evidence
// that a terminal belongs to an unrelated worktree.
func taskDirectoryIdentity(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("directory identity requires an absolute path")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New("directory identity is not a directory")
	}
	return resolved, nil
}

func stoppedTaskWorktree(terminals *TerminalService, inbox *InboxService, dir string) error {
	if terminals == nil || terminals.ws == nil || terminals.mgr == nil || inbox == nil {
		return errors.New("cannot verify worktree terminals")
	}
	worktree, err := taskDirectoryIdentity(dir)
	if err != nil {
		return fmt.Errorf("cannot verify task worktree identity: %w", err)
	}
	match := func(candidate string) (bool, error) {
		resolved, err := taskDirectoryIdentity(candidate)
		if err != nil {
			return false, fmt.Errorf("cannot verify terminal directory identity %q: %w", candidate, err)
		}
		rel, err := filepath.Rel(worktree, resolved)
		if err != nil {
			return false, err
		}
		return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
	}
	panes, err := terminals.ws.PanesChecked()
	if err != nil {
		return fmt.Errorf("cannot verify workspace panes: %w", err)
	}
	for _, p := range panes {
		if p.Dead {
			continue
		}
		matched, err := match(p.Dir)
		if err != nil {
			return err
		}
		if matched {
			return errors.New("a terminal remains in this worktree; close it before changing task launch or files")
		}
	}
	for _, tab := range terminals.mgr.List() {
		matched, err := match(tab.Dir)
		if err != nil {
			return err
		}
		if matched {
			return errors.New("a managed terminal remains in this worktree; close it first")
		}
	}
	for _, it := range inbox.Get() {
		matched, err := match(it.Project)
		if err != nil {
			return err
		}
		if matched {
			return errors.New("a session remains associated with this worktree; stop it and refresh first")
		}
	}
	return nil
}
