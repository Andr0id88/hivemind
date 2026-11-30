package services

import (
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"sync"
	"time"
)

// CheckpointService never infers turns from terminal input. All mutations are
// explicit and serialized against local task launches as well as task checks.
type CheckpointService struct {
	store               *tasks.Store
	terms               *TerminalService
	inbox               *InboxService
	data                string
	automaticMu         sync.Mutex
	automaticReviews    map[string]savedAutomaticReview
	automaticNow        func() time.Time
	automaticExecutable func() (string, error)
	automaticClaude     func() (string, string, error)
}

func NewCheckpointService(hub *overview.Hub, terms *TerminalService, inbox *InboxService) *CheckpointService {
	return &CheckpointService{store: tasks.Open(hub.Paths.Data), terms: terms, inbox: inbox, data: hub.Paths.Data}
}
func (s *CheckpointService) stopped(id string) error {
	t, e := s.store.Get(id)
	if e != nil {
		return e
	}
	return stoppedTaskWorktree(s.terms, s.inbox, t.Worktree)
}
func (s *CheckpointService) List(id string) ([]tasks.Checkpoint, error) {
	return s.store.Checkpoints(id)
}
func (s *CheckpointService) Save(id string) (tasks.Checkpoint, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	if e := s.stopped(id); e != nil {
		return tasks.Checkpoint{}, e
	}
	return s.store.SaveCheckpoint(id)
}
func (s *CheckpointService) Review(id, checkpoint string) (tasks.CheckpointReview, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	if e := s.stopped(id); e != nil {
		return tasks.CheckpointReview{}, e
	}
	return s.store.ReviewCheckpoint(id, checkpoint)
}
func (s *CheckpointService) Restore(id, checkpoint, revision string) (tasks.CheckpointRestore, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	return s.store.RestoreCheckpoint(id, checkpoint, revision, func(dir string) error { return stoppedTaskWorktree(s.terms, s.inbox, dir) })
}
func (s *CheckpointService) Delete(id, checkpoint string) error {
	return s.store.DeleteCheckpoint(id, checkpoint)
}
