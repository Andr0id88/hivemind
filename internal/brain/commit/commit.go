// Package commit records the app's writes to the vault in its git history,
// one commit per accepted note, and takes one back.
package commit

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

var ErrNoGit = errors.New("the vault is not a git repository")

// safe holds git's top-level options: no hooks, no signing, paths taken
// literally (so a note called a[1].md is not a glob), no pager.
var safe = []string{"-c", "core.hooksPath=/dev/null", "-c", "core.quotePath=false", "-c", "commit.gpgSign=false", "--no-pager", "--literal-pathspecs"}

// raw runs git in root and returns its stdout untouched.
func raw(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append(append([]string{"-C", root}, safe...), args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// run is raw with the output trimmed, for single-line answers.
func run(root string, args ...string) (string, error) {
	out, err := raw(root, args...)
	return strings.TrimSpace(string(out)), err
}

// own is whether root is the top of its own repository.
func own(root string) error {
	top, err := run(root, "rev-parse", "--show-toplevel")
	if err != nil {
		return ErrNoGit
	}
	a, _ := filepath.EvalSymlinks(top)
	b, _ := filepath.EvalSymlinks(root)
	if a != b {
		return ErrNoGit
	}
	return nil
}

// Commit commits files as they are on disk, and nothing else: what the
// user has changed or staged stays as it was.
func Commit(root string, files []string, msg string) (string, error) {
	if err := own(root); err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New("no files to commit")
	}
	args := append([]string{"add", "--"}, files...)
	if _, err := run(root, args...); err != nil {
		return "", err
	}
	args = append([]string{"commit", "-q", "--only", "-m", msg, "--"}, files...)
	if _, err := run(root, args...); err != nil {
		// Do not leave the files staged for the user to find.
		run(root, append([]string{"reset", "-q", "--"}, files...)...)
		return "", err
	}
	return run(root, "rev-parse", "HEAD")
}

// Dirty is the files, of files, that hold changes not committed: edited,
// staged or untracked. Commit commits a file whole as it is on disk, so a
// dirty one would take the user's own changes with it.
func Dirty(root string, files []string) ([]string, error) {
	if err := own(root); err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, nil
	}
	out, err := raw(root, append([]string{"status", "--porcelain", "-z", "--untracked-files=all", "--"}, files...)...)
	if err != nil {
		return nil, err
	}
	var dirty []string
	recs := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	for i := 0; i < len(recs); i++ {
		r := recs[i]
		if len(r) < 4 {
			continue
		}
		dirty = append(dirty, r[3:])
		if r[0] == 'R' || r[0] == 'C' { // the next record is where it came from
			i++
		}
	}
	return dirty, nil
}

// Resolve is the full hash of the commit sha names (a short hash, say).
func Resolve(root, sha string) (string, error) {
	if err := own(root); err != nil {
		return "", err
	}
	return run(root, "rev-parse", "--verify", "--end-of-options", sha+"^{commit}")
}

type change struct {
	status  string // "A", "M" or "D"
	path    string
	remove  bool   // delete the file
	restore []byte // else: write this
}

// Undo puts back the files of one of the app's commits as they were before
// it, as a new commit; uncommitted changes in them are first saved in a
// commit of their own. A file the commit
// is still the last change to is put back whole. A file changed by later
// commits is undone only where the app's commits only add: a note it
// created is deleted if unchanged since; lines it appended are taken out if
// they are all still there (each on its own in a MEMORY.md, whose later
// lines are other notes'; as one block in a note). Anything else is left
// for the user to undo by hand.
func Undo(root, sha string) error {
	full, err := Resolve(root, sha)
	if err != nil {
		return err
	}
	out, err := raw(root, "diff-tree", "-r", "-z", "--no-commit-id", "--name-status", "--no-renames", "--root", full)
	if err != nil {
		return err
	}
	parts := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	if len(parts) == 0 || len(parts)%2 != 0 {
		return fmt.Errorf("commit %s has no files to undo", full[:7])
	}
	var changes []change
	for i := 0; i < len(parts); i += 2 {
		changes = append(changes, change{status: parts[i], path: parts[i+1]})
	}
	// Changes nobody committed in its files (an agent's memory save keeps
	// MEMORY.md dirty) are saved first, in a commit of their own: the undo
	// then takes out only the app's lines, and theirs stay, committed.
	var paths []string
	for _, c := range changes {
		paths = append(paths, c.path)
	}
	dirty, err := Dirty(root, paths)
	if err != nil {
		return err
	}
	if len(dirty) > 0 {
		if _, err := save(root, dirty, "undo"); err != nil {
			return fmt.Errorf("could not save the changes in %s before undoing; nothing was undone (%v)", strings.Join(dirty, ", "), err)
		}
	}
	// Decide everything before touching a file.
	for i := range changes {
		if err := decide(root, full, &changes[i]); err != nil {
			return err
		}
	}
	files := make([]string, len(changes))
	var done []string
	for i, c := range changes {
		files[i] = c.path
		full := filepath.Join(root, filepath.FromSlash(c.path))
		var err error
		if c.remove {
			err = os.Remove(full)
		} else {
			err = os.WriteFile(full, c.restore, 0o644)
		}
		if err != nil {
			return fmt.Errorf("%v; changed on disk but not committed: %s", err, strings.Join(done, ", "))
		}
		done = append(done, c.path)
	}
	short := full[:7]
	if _, err := run(root, append([]string{"add", "-A", "--"}, files...)...); err != nil {
		return fmt.Errorf("%v; changed on disk but not committed: %s", err, strings.Join(files, ", "))
	}
	if _, err := run(root, append([]string{"commit", "-q", "--only", "-m", "brain: undo " + short, "--"}, files...)...); err != nil {
		run(root, append([]string{"reset", "-q", "--"}, files...)...)
		return fmt.Errorf("%v; changed on disk but not committed: %s", err, strings.Join(files, ", "))
	}
	return nil
}

// decide is how one file of commit full is undone, before anything is
// touched.
func decide(root, full string, c *change) error {
	byHand := fmt.Errorf("%s has changed since; undo it by hand", c.path)
	st, err := raw(root, "status", "--porcelain", "-z", "--", c.path)
	if err != nil {
		return err
	}
	if len(st) != 0 {
		return fmt.Errorf("%s has unsaved changes; undo it by hand", c.path)
	}
	last, err := run(root, "log", "-1", "--format=%H", "--", c.path)
	if err != nil {
		return err
	}
	if c.status != "A" && c.status != "M" && c.status != "D" {
		return fmt.Errorf("%s: cannot undo a change of kind %q", c.path, c.status)
	}
	if last == full {
		if c.status == "A" {
			c.remove = true
			return nil
		}
		c.restore, err = raw(root, "show", full+"^:"+c.path)
		return err
	}
	if c.status == "D" {
		return byHand
	}
	now, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(c.path)))
	if err != nil {
		return byHand
	}
	after, err := raw(root, "show", full+":"+c.path)
	if err != nil {
		return err
	}
	if c.status == "A" {
		if !bytes.Equal(now, after) {
			return byHand
		}
		c.remove = true
		return nil
	}
	before, err := raw(root, "show", full+"^:"+c.path)
	if err != nil {
		return err
	}
	out, ok := takeOut(string(before), string(after), string(now), path.Base(c.path) == "MEMORY.md")
	if !ok {
		return byHand
	}
	c.restore = []byte(out)
	return nil
}

// takeOut is now without the lines a commit appended (after is before with
// lines added at its end), or false when the commit did more than append,
// or its lines are no longer all there as it wrote them, or are there more
// than once (one may be the user's copy, and which is not known). In an
// index (one line per note, the later notes' lines below) each line is
// taken out on its own, in a note the lines as one block.
func takeOut(before, after, now string, index bool) (string, bool) {
	b := strings.Split(before, "\n")
	for len(b) > 0 && b[len(b)-1] == "" {
		b = b[:len(b)-1]
	}
	a := strings.Split(after, "\n")
	if len(a) < len(b) {
		return "", false
	}
	for i := range b {
		if a[i] != b[i] {
			return "", false
		}
	}
	added := a[len(b):]
	for len(added) > 0 && added[len(added)-1] == "" {
		added = added[:len(added)-1]
	}
	lines := strings.Split(now, "\n")
	if index {
		for _, l := range added {
			if l == "" {
				continue
			}
			i := only(lines, []string{l})
			if i < 0 {
				return "", false
			}
			lines = append(lines[:i], lines[i+1:]...)
		}
		return strings.Join(lines, "\n"), true
	}
	if len(added) == 0 {
		return now, true
	}
	i := only(lines, added)
	if i < 0 {
		return "", false
	}
	return strings.Join(append(lines[:i:i], lines[i+len(added):]...), "\n"), true
}

// only is where block starts in lines, or -1 unless it is there exactly
// once.
func only(lines, block []string) int {
	at := -1
	for i := 0; i+len(block) <= len(lines); i++ {
		if slices.Equal(lines[i:i+len(block)], block) {
			if at >= 0 {
				return -1
			}
			at = i
		}
	}
	return at
}

// Snapshot commits files as they are on disk, untracked ones too, in a
// commit of their own and nothing else: the user's (or an agent's) changes
// to the files the sweep is about to write, saved before it writes, so its
// own commit holds only its lines and its undo leaves theirs. Every other
// change, staged or not, stays as it was.
func Snapshot(root string, files []string) (string, error) {
	return save(root, files, "the sweep")
}

// save commits files, each once, as "vault: save changes before <what>".
func save(root string, files []string, what string) (string, error) {
	var once []string
	for _, f := range files {
		if f = path.Clean(f); !slices.Contains(once, f) {
			once = append(once, f)
		}
	}
	n := fmt.Sprintf("%d files", len(once))
	if len(once) == 1 {
		n = "1 file"
	}
	return Commit(root, once, "vault: save changes before "+what+" ("+n+")")
}
