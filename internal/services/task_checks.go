package services

import (
	"context"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"sync"
)

// The task store's process lock is authoritative. This map only supplies
// cancellation for commands started by this app process.
var taskCheckRuns = struct {
	sync.Mutex
	runs map[string]context.CancelFunc
}{runs: map[string]context.CancelFunc{}}

func (s *TaskService) Checks(id string) (tasks.CheckView, error) {
	command, err := s.store.RequiredCommand(id)
	if err != nil {
		return tasks.CheckView{}, err
	}
	return s.store.Checks(id, command)
}
func (s *TaskService) RunChecks(id string) error {
	t, err := s.store.Get(id)
	if err != nil {
		return err
	}
	if s.inbox != nil {
		if err := workingIn(s.inbox.Get(), t.Worktree); err != nil {
			return err
		}
	}
	command, err := s.store.RequiredCommand(id)
	if err != nil {
		return err
	}
	key := t.Worktree
	taskCheckRuns.Lock()
	if taskCheckRuns.runs[key] != nil {
		taskCheckRuns.Unlock()
		return fmt.Errorf("checks already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	taskCheckRuns.runs[key] = cancel
	taskCheckRuns.Unlock()
	defer func() { cancel(); taskCheckRuns.Lock(); delete(taskCheckRuns.runs, key); taskCheckRuns.Unlock() }()
	// This RPC waits for completion. The UI polls Checks independently and
	// CancelChecks can interrupt it without replaying the Run request.
	_, err = s.store.RunCheck(ctx, id, command)
	return err
}
func (s *TaskService) CancelChecks(id string) error {
	t, err := s.store.Get(id)
	if err != nil {
		return err
	}
	taskCheckRuns.Lock()
	cancel := taskCheckRuns.runs[t.Worktree]
	taskCheckRuns.Unlock()
	if cancel == nil {
		return fmt.Errorf("no check is running in this app; a different process may own it")
	}
	cancel()
	return nil
}

// A normal application shutdown cancels commands it started. After a hard
// crash, unfinished durable records remain interrupted rather than passing.
func (s *TaskService) ServiceShutdown() error {
	taskCheckRuns.Lock()
	defer taskCheckRuns.Unlock()
	for _, cancel := range taskCheckRuns.runs {
		cancel()
	}
	return nil
}
