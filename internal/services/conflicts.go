package services

import (
	"github.com/Andr0id88/hivemind/internal/conflicts"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// ConflictService warns when two open tasks change the same file. It only
// reads (git diff in each worktree), and each task's changes are cached
// until its HEAD or status moves.
type ConflictService struct{ finder *conflicts.Finder }

func NewConflictService(hub *overview.Hub) *ConflictService {
	return &ConflictService{finder: conflicts.New(tasks.Open(hub.Paths.Data))}
}

// ConflictView is a conflict with its sentence.
type ConflictView struct {
	conflicts.Conflict
	Message string `json:"message"`
}

func (s *ConflictService) Find() []ConflictView {
	var out []ConflictView
	for _, c := range s.finder.Find() {
		out = append(out, ConflictView{Conflict: c, Message: c.Message()})
	}
	return out
}
