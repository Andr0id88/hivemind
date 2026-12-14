package tasks

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// RestoreCheckpoint takes a durable recovery copy before its first write. A
// failed restore never discards that copy; the journal identifies what landed.
// guard is checked after acquiring the same operation lock as checks/merges.
func (s *Store) RestoreCheckpoint(id, checkpoint, revision string, guard func(string) error) (CheckpointRestore, error) {
	result := CheckpointRestore{}
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return result, e
	}
	defer unlockCheck(lock)
	if guard == nil {
		return result, errors.New("restore requires a stopped-session guard")
	}
	if e = guard(t.Worktree); e != nil {
		return result, e
	}
	saved, e := s.loadCheckpoint(t, checkpoint)
	if e != nil {
		return result, e
	}
	current, e := captureCheckpoint(t)
	if e != nil {
		return result, e
	}
	review, e := checkpointReview(saved, current)
	if e != nil {
		return result, e
	}
	if revision == "" || review.Revision != revision {
		return result, errors.New("checkpoint or worktree changed since review; review restore again")
	}
	backup, e := s.saveCheckpoint(t, current, "recovery")
	if e != nil {
		return result, e
	}
	result.Backup = backup.ID
	result.Journal = filepath.Join(s.checkpointDir(t), "restore-"+backup.ID+".journal")
	journal := checkpointRestoreJournal{Checkpoint: checkpoint, Backup: backup.ID, Phase: "prepared", Applied: []string{}}
	saveJournal := func() error { return durableCheckpointJSON(result.Journal, journal) }
	if e = saveJournal(); e != nil {
		return result, e
	}
	fail := func(err error) (CheckpointRestore, error) {
		journal.Phase = "interrupted"
		journal.Error = err.Error()
		je := saveJournal()
		return result, fmt.Errorf("restore interrupted: %w; recovery checkpoint %s, journal %s (journal write: %v)", err, result.Backup, result.Journal, je)
	}
	if e = guard(t.Worktree); e != nil {
		return fail(e)
	}
	fresh, e := captureCheckpoint(t)
	if e != nil {
		return fail(e)
	}
	if restoreRevision(saved, fresh) != revision {
		return fail(errors.New("worktree changed before restore"))
	}
	// Git's conventional lock prevents an index writer from racing the install.
	indexLock := filepath.Join(current.GitDir, "index.lock")
	indexFile, e := newCheckpointIndexWriter(indexLock)
	if e != nil {
		return fail(e)
	}
	defer indexFile.cleanup()
	idx, e := readCheckpointBytes(filepath.Join(current.GitDir, "index"))
	if e != nil {
		return fail(e)
	}
	if !bytes.Equal(idx, current.Index) {
		return fail(errors.New("index changed before restore"))
	}
	root, e := os.OpenRoot(t.Worktree)
	if e != nil {
		return fail(e)
	}
	defer root.Close()
	// Recreate indexed blobs from the durable journal even after Git garbage
	// collection. hash-object does not run filters without --path/--filters.
	for want, data := range saved.State.Blobs {
		// The fresh capture just verified these objects in the locked index.
		if existing, ok := fresh.Blobs[want]; ok && bytes.Equal(existing, data) {
			continue
		}
		got, e := checkpointGit(t.Worktree, data, "hash-object", "-w", "--stdin")
		if e != nil {
			return fail(e)
		}
		if strings.TrimSpace(string(got)) != want {
			return fail(errors.New("checkpoint blob checksum mismatch"))
		}
	}
	journal.Phase = "restoring"
	if e = saveJournal(); e != nil {
		return fail(e)
	}
	for _, change := range review.Changes {
		if e = checkpointIdentity(t, current); e != nil {
			return fail(e)
		}
		name := change.Path
		if e = restoreCheckpointFile(root, name, current, saved.State.Files[name], backup.ID); e != nil {
			return fail(e)
		}
		journal.Applied = append(journal.Applied, name)
		if e = saveJournal(); e != nil {
			return fail(e)
		}
	}
	if e = checkpointIdentity(t, current); e != nil {
		return fail(e)
	}
	if _, e = indexFile.Write(saved.State.Index); e != nil {
		return fail(e)
	}
	if e = indexFile.Sync(); e != nil {
		return fail(e)
	}
	if e = indexFile.commit(filepath.Join(current.GitDir, "index")); e != nil {
		return fail(e)
	}
	gd, e := os.Open(current.GitDir)
	if e != nil {
		return fail(e)
	}
	e = gd.Sync()
	gd.Close()
	if e != nil {
		return fail(e)
	}
	journal.Phase = "complete"
	if e = saveJournal(); e != nil {
		return fail(e)
	}
	// A successful recovery resolves only journals for the exact backup restored.
	journals, e := s.checkpointJournals(t)
	if e != nil {
		return fail(e)
	}
	for path, old := range journals {
		if old.Backup == checkpoint && old.Phase != "complete" && old.Phase != "recovered" {
			old.Phase = "recovered"
			if e = durableCheckpointJSON(path, old); e != nil {
				return fail(e)
			}
		}
	}
	result.Message = "Worktree files and index restored. New paths were preserved. Conversation and external actions were not rewound. Tell the agent its files changed before resuming."
	return result, nil
}

func restoreCheckpointFile(root *os.Root, name string, current checkpointState, target checkpointFile, backupID string) error {
	var e error
	if e = checkpointRegularPath(root, name); e != nil {
		return e
	}
	expected, exists := current.Files[name]
	st, statErr := root.Lstat(name)
	if statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}
	if (!exists || expected.Missing) && statErr == nil {
		return fmt.Errorf("file appeared during restore: %s", name)
	}
	if exists && !expected.Missing {
		if statErr != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("file changed during restore: %s", name)
		}
		b, e := readCheckpointFile(root, name, st, checkpointBytes)
		if e != nil {
			return e
		}
		if !bytes.Equal(b, expected.Data) || uint32(st.Mode().Perm()) != expected.Mode {
			return fmt.Errorf("file changed during restore: %s", name)
		}
	}
	if target.Missing {
		if statErr == nil {
			if e = root.Remove(name); e != nil {
				return e
			}
		}
	} else {
		if e = root.MkdirAll(filepath.Dir(name), 0755); e != nil {
			return e
		}
		temp := filepath.Join(filepath.Dir(name), ".hivemind-restore-"+backupID)
		f, e := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(target.Mode))
		if e != nil {
			return e
		}
		_, e = f.Write(target.Data)
		if e == nil {
			e = f.Chmod(os.FileMode(target.Mode))
		}
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			root.Remove(temp)
			return e
		}
		if e = root.Rename(temp, name); e != nil {
			root.Remove(temp)
			return e
		}
	}
	parent, e := root.Open(filepath.Dir(name))
	if e != nil {
		return e
	}
	defer parent.Close()
	return parent.Sync()
}

func checkpointIdentity(t Task, state checkpointState) error {
	head, e := checkGit(t.Worktree, "rev-parse", "HEAD")
	if e != nil {
		return e
	}
	branch, e := checkGit(t.Worktree, "symbolic-ref", "-q", "HEAD")
	if e != nil {
		return e
	}
	if strings.TrimSpace(string(head)) != state.Head || strings.TrimSpace(string(branch)) != "refs/heads/"+state.Branch {
		return errors.New("HEAD or branch changed during restore; recovery copy retained")
	}
	return nil
}

// A successful rename consumes our lock. Cleanup must never unlink a later
// Git writer's lock at the same name, including on a failed/replaced-lock path.
type checkpointIndexWriter struct {
	*os.File
	path     string
	identity os.FileInfo
	owned    bool
}

func newCheckpointIndexWriter(path string) (*checkpointIndexWriter, error) {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, e
	}
	st, e := f.Stat()
	if e != nil {
		f.Close()
		return nil, e
	}
	return &checkpointIndexWriter{f, path, st, true}, nil
}

func (w *checkpointIndexWriter) cleanup() {
	defer w.File.Close()
	if !w.owned {
		return
	}
	st, e := os.Lstat(w.path)
	if e == nil && os.SameFile(w.identity, st) {
		os.Remove(w.path)
	}
	w.owned = false
}

func (w *checkpointIndexWriter) commit(destination string) error {
	st, e := os.Lstat(w.path)
	if e != nil {
		return e
	}
	if !os.SameFile(w.identity, st) {
		return errors.New("index lock ownership changed during restore")
	}
	if e = os.Rename(w.path, destination); e != nil {
		return e
	}
	w.owned = false
	return w.File.Close()
}
