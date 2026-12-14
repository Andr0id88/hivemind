package tasks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Loss is what discarding a task throws away, and a fingerprint of it: a
// discard of anything else (an agent committed since) is refused.
type Loss struct {
	Commits     []string `json:"commits"`     // on the task's branch only
	Uncommitted []string `json:"uncommitted"` // changed or new files in its worktree
	Ignored     []string `json:"ignored"`     // files git ignores (.env, build output), removed with the worktree
	Fingerprint string   `json:"fingerprint"`
}

// Losses fails rather than say "nothing" when git cannot tell.
func (s *Store) Losses(id string) (Loss, error) {
	t, err := s.Get(id)
	if err != nil {
		return Loss{}, err
	}
	return discardLosses(t)
}

// Discard must review exactly the task it validated under the operation lock.
func discardLosses(t Task) (Loss, error) {
	var l Loss
	tip, err := git(t.Repo, "rev-parse", "refs/heads/"+t.Branch)
	if err != nil {
		return Loss{}, err
	}
	out, err := git(t.Repo, "log", "--format=%h %s", tip, "--not", "refs/heads/"+t.Base)
	if err != nil {
		return Loss{}, fmt.Errorf("cannot tell what is on %s and nowhere else: %v", t.Branch, err)
	}
	l.Commits = lines(out)
	h := sha256.New()
	// The base can move independently of the task. Bind the review to the
	// commits that would be lost, even when the task tip stays put.
	identity, _ := json.Marshal([]string{t.ID, t.Repo, t.Worktree, t.Branch, t.Base, t.BaseCommit, tip, out})
	h.Write(identity)
	if _, err := os.Stat(t.Worktree); err == nil {
		if err := l.reviewWorktree(h, t.Worktree); err != nil {
			return Loss{}, err
		}
	} else if !os.IsNotExist(err) {
		return Loss{}, err
	}
	l.Fingerprint = hex.EncodeToString(h.Sum(nil)[:8])
	return l, nil
}

// reviewWorktree uses the same status records for the displayed losses and
// their fingerprint. Staged content lives in the index and may differ from
// both HEAD and the working file, even when the status letters are unchanged.
func (l *Loss) reviewWorktree(h io.Writer, dir string) error {
	status, err := taskStatus(dir, "--ignored")
	if err != nil {
		return err
	}
	io.WriteString(h, status)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()

	var untracked bool
	for status != "" {
		record, rest, ok := strings.Cut(status, "\x00")
		if !ok || len(record) < 3 || record[1] != ' ' {
			return errors.New("incomplete Git status during discard review")
		}
		status = rest
		switch record[0] {
		case '!':
			l.Ignored = append(l.Ignored, displayPath(record[2:]))
			if err := hashIgnored(h, dir, record[2:]); err != nil {
				return err
			}
		case '?':
			untracked = true
			l.Uncommitted = append(l.Uncommitted, displayPath(record[2:]))
		case '1', '2', 'u':
			path, label, rest, err := trackedStatusPath(record, status)
			if err != nil {
				return err
			}
			status = rest
			l.Uncommitted = append(l.Uncommitted, label)
			if err := hashDirtyFile(h, root, path); err != nil {
				return err
			}
		default:
			return errors.New("unrecognized Git status during discard review")
		}
	}
	if !untracked {
		return nil
	}
	// Keep untracked directories grouped in the review but hash every file.
	names, err := git(dir, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return err
	}
	for path := range strings.SplitSeq(strings.TrimSuffix(names, "\x00"), "\x00") {
		// Git lists a nested repository once, as "dir/". Fingerprint its
		// contents too, including work not committed to the inner repository.
		if strings.HasSuffix(path, "/") {
			if err := hashNestedRepository(h, root, strings.TrimSuffix(path, "/")); err != nil {
				return err
			}
			continue
		}
		if err := hashDirtyFile(h, root, path); err != nil {
			return err
		}
	}
	return nil
}

func hashNestedRepository(h io.Writer, root *os.Root, dir string) error {
	remaining := int64(256 << 20)
	entries := 0
	return fs.WalkDir(root.FS(), dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		entries++
		info, err := d.Info()
		if err != nil {
			return err
		}
		if entries > ignoredWalk || info.Size() > remaining {
			return fmt.Errorf("nested repository %q exceeds the review limit; move it outside the task before discarding", dir)
		}
		fmt.Fprintf(h, "%s\x00%s\x00", path, info.Mode())
		if info.IsDir() {
			return nil
		}
		remaining -= info.Size()
		return hashDirtyFile(h, root, path)
	})
}

// Porcelain v2 has a fixed number of fields before the path for ordinary,
// renamed/copied and unmerged files. A rename's source is the next NUL-delimited path.
func trackedStatusPath(record, rest string) (path, label, remaining string, err error) {
	count := map[byte]int{'1': 9, '2': 10, 'u': 11}[record[0]]
	fields := strings.SplitN(record, " ", count)
	if len(fields) != count || fields[count-1] == "" {
		return "", "", "", errors.New("incomplete tracked path during discard review")
	}
	path = fields[count-1]
	label = displayPath(path)
	if record[0] != '2' {
		return path, label, rest, nil
	}
	source, rest, ok := strings.Cut(rest, "\x00")
	if !ok || source == "" {
		return "", "", "", errors.New("incomplete rename during discard review")
	}
	return path, displayPath(source) + " -> " + label, rest, nil
}

// Quote special characters for the CLI without using display text as a path.
func displayPath(path string) string {
	quoted := strconv.Quote(path)
	if quoted[1:len(quoted)-1] != path || strings.Contains(path, " ") {
		return quoted
	}
	return path
}

func hashDirtyFile(h io.Writer, root *os.Root, path string) error {
	fmt.Fprintf(h, "%s\x00", path)
	st, err := root.Lstat(path)
	switch {
	case os.IsNotExist(err):
		io.WriteString(h, "gone\x00")
	case err != nil:
		return err
	case st.Mode()&os.ModeSymlink != 0:
		target, err := root.Readlink(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "link %s\x00", target)
	case st.Mode().IsRegular():
		fmt.Fprintf(h, "file %o %d\x00", st.Mode().Perm(), st.Size())
		_, err := hashCheckFile(root, path, st, h, st.Size())
		return err
	default:
		fmt.Fprintf(h, "other %s\x00", st.Mode().Type())
	}
	return nil
}

// A partial walk must never authorize deleting the unreviewed remainder.
const ignoredWalk = 100_000

// Include Linux file identity and change time. A replacement or an in-place
// edit can preserve both size and mtime. Avoid reading whole build trees.
func hashIgnored(h io.Writer, worktree, path string) error {
	root := filepath.Join(worktree, strings.TrimSuffix(path, "/"))
	n := 0
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if n++; n > ignoredWalk {
			return fmt.Errorf("ignored path %q exceeds the review limit; move it outside the task before discarding", path)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(worktree, p)
		if err != nil {
			return err
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("cannot verify ignored file %q", rel)
		}
		fmt.Fprintf(h, "%s\x00%o %d %d %d %d %d %d\x00", rel, info.Mode(), info.Size(), info.ModTime().UnixNano(), stat.Dev, stat.Ino, stat.Ctim.Sec, stat.Ctim.Nsec)
		return nil
	})
}

// Discard removes the worktree, uncommitted work included, and deletes the
// branch. fingerprint is what the user saw in Losses; it must still hold.
// Only a hive/ branch and a worktree Hivemind made, registered to that
// branch, are ever removed.
func (s *Store) Discard(id, fingerprint string) error {
	t, err := s.Get(id)
	if err != nil {
		return err
	}
	checkLock, err := s.checkLock(t)
	if err != nil {
		return err
	}
	defer unlockCheck(checkLock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return err
	}
	if t.State != Active && !t.Leftover {
		return fmt.Errorf("task is %s", t.State)
	}
	if !s.owns(t.Worktree) {
		return fmt.Errorf("%s is not one of Hivemind's worktrees; refusing to remove it", t.Worktree)
	}
	if !strings.HasPrefix(t.Branch, "hive/") {
		return fmt.Errorf("%s is not a task branch; refusing to delete it", t.Branch)
	}
	l, err := discardLosses(t)
	if err != nil {
		return err
	}
	if l.Fingerprint != fingerprint {
		return errors.New("the task has changed since you looked at what discarding loses; look again")
	}
	var langs []string
	if t.State == Active {
		langs = Langs(changedFiles(t)) // before the worktree goes
	}
	if _, err := os.Stat(t.Worktree); err == nil {
		ws, err := worktrees(t.Repo)
		if err != nil {
			return err
		}
		registered := false
		for _, w := range ws {
			registered = registered || (w.path == t.Worktree && w.branch == t.Branch)
		}
		if !registered {
			return fmt.Errorf("%s is not the worktree of %s; refusing to remove it", t.Worktree, t.Branch)
		}
		if _, err := git(t.Repo, "worktree", "remove", "--force", t.Worktree); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	} else if _, err := git(t.Repo, "worktree", "prune"); err != nil {
		return err
	}
	if _, err := git(t.Repo, "branch", "-D", t.Branch); err != nil && !strings.Contains(err.Error(), "not found") {
		return err
	}
	return s.update(id, func(x *Task) {
		if x.State == Active {
			x.State, x.Ended, x.Langs = Discarded, time.Now(), langs
		}
		x.Leftover = false
	})
}

// owns reports whether path is a worktree Hivemind made: directly in its
// worktrees directory. A record pointing anywhere else is not acted on.
func (s *Store) owns(path string) bool {
	root, err := filepath.Abs(filepath.Join(s.dir, "worktrees"))
	if err != nil {
		return false
	}
	p, err := filepath.Abs(path)
	return err == nil && filepath.Dir(p) == root && filepath.Base(p) != "." && filepath.Base(p) != ".."
}
