package tasks

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/Andr0id88/hivemind/internal/changes"
)

// A restore authorizes both the exact snapshot reviewed and the worktree
// it would overwrite. Two saved checkpoints can share the same worktree.
func restoreRevision(saved checkpointRecord, current checkpointState) string {
	return checkpointHash([3]string{saved.ID, saved.Digest, checkpointHash(current)})
}

func checkpointReview(r checkpointRecord, current checkpointState) (CheckpointReview, error) {
	v := CheckpointReview{Checkpoint: r.Checkpoint, Revision: restoreRevision(r, current), Changes: []CheckpointChange{}, Preserved: []string{}, IndexChanged: !bytes.Equal(r.State.Index, current.Index)}
	if r.State.Head != current.Head || r.State.GitDir != current.GitDir {
		return v, errors.New("HEAD or repository identity changed since checkpoint; commit history is never reset")
	}
	budget := 256 << 10
	if v.IndexChanged {
		patch, err := changes.Compare("Git index entries", []byte(current.IndexEntries), []byte(r.State.IndexEntries))
		if err != nil {
			return v, fmt.Errorf("compare Git index entries: %w", err)
		}
		v.IndexPatch = patch
	}
	// Spend the patch budget in display order so repeated reviews agree.
	for _, n := range slices.Sorted(maps.Keys(r.State.Files)) {
		old := r.State.Files[n]
		now, ok := current.Files[n]
		if !ok {
			now = checkpointFile{Missing: true}
			for _, excluded := range current.Excluded {
				excludedName := strings.TrimSuffix(excluded, " (ignored)")
				if strings.HasPrefix(excluded, n+" (") || (strings.HasSuffix(excludedName, "/") && strings.HasPrefix(n, excludedName)) {
					return v, fmt.Errorf("restore target is now excluded: %s", n)
				}
			}
		}
		if old.Missing == now.Missing && old.Mode == now.Mode && bytes.Equal(old.Data, now.Data) {
			continue
		}
		action := "restore"
		if old.Missing {
			action = "remove"
		}
		change := CheckpointChange{Path: n, Action: action, Before: checkpointHash(now), After: checkpointHash(old), BeforeMode: fmt.Sprintf("%04o", now.Mode), AfterMode: fmt.Sprintf("%04o", old.Mode)}
		if len(now.Data)+len(old.Data) <= budget {
			var e error
			change.Patch, e = changes.Compare(n, now.Data, old.Data)
			if e != nil {
				return v, e
			}
			budget -= len(now.Data) + len(old.Data)
		} else {
			change.Limited = true
		}
		if len(change.Patch) > 64<<10 {
			change.Patch = change.Patch[:64<<10]
			change.Limited = true
		}
		v.Changes = append(v.Changes, change)
	}
	for n := range current.Files {
		if _, ok := r.State.Files[n]; !ok {
			v.Preserved = append(v.Preserved, n)
		}
	}

	sort.Strings(v.Preserved)
	return v, nil
}

func (s *Store) ReviewCheckpoint(id, checkpoint string) (CheckpointReview, error) {
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return CheckpointReview{}, e
	}
	defer unlockCheck(lock)
	r, e := s.loadCheckpoint(t, checkpoint)
	if e != nil {
		return CheckpointReview{}, e
	}
	current, e := captureCheckpoint(t)
	if e != nil {
		return CheckpointReview{}, e
	}
	return checkpointReview(r, current)
}
