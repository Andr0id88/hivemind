package tasks

import (
	"errors"
	"fmt"
	"time"
)

// SetArchived changes only local task metadata. It never touches Git, files,
// check results, integration proof or GitHub. Restoring does not start an agent.
// idle runs under the task operation lock; service callers also hold their
// launch mutex so a known local launch cannot race the stopped-worktree check.
func (s *Store) SetArchived(id string, archived bool, idle func(Task) error) (Task, error) {
	t, err := s.Get(id)
	if err != nil {
		return Task{}, err
	}
	lock, err := s.checkLock(t)
	if err != nil {
		return Task{}, err
	}
	defer unlockCheck(lock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return Task{}, err
	}
	before, after, kind, text := Active, Archived, "archive", "Archived locally. Files and branch retained; no integration or publication claimed."
	if !archived {
		before, after, kind, text = Archived, Active, "restore", "Restored to Work. No agent started."
	}
	if t.State != before {
		return Task{}, fmt.Errorf("task is %s; refresh before changing its archive state", t.State)
	}
	if archived && idle == nil {
		return Task{}, errors.New("cannot verify stopped task")
	}
	if archived {
		if err = idle(t); err != nil {
			return Task{}, err
		}
	}
	var result Task
	err = s.withLock(true, func() error {
		all, err := s.load()
		if err != nil {
			return err
		}
		for i := range all {
			if all[i].ID != id {
				continue
			}
			next := &all[i]
			if LaunchRevision(*next) != LaunchRevision(t) {
				return errors.New("task changed; refresh before changing its archive state")
			}
			if len(next.Workflow) >= 1000 {
				return errors.New("task history has reached its 1000 record limit")
			}
			next.State = after
			if archived {
				next.ArchivedAt = time.Now()
			} else {
				next.ArchivedAt = time.Time{}
			}
			next.Workflow = append(next.Workflow, WorkflowEntry{Kind: kind, Text: text, Created: time.Now(), Agent: next.Agent})
			result = *next
			return s.save(all)
		}
		return fmt.Errorf("no task %s", id)
	})
	return result, err
}
