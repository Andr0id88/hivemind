package services

import (
	"errors"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// ResumeTask starts a fresh agent session for an existing issue task. It is
// deliberately separate from native provider conversation resume. The browser
// supplies only identity: saved launch choices are read under the same lock as
// launch re-review and pane creation, so a stale UI cannot replace them.
func (s *IssueService) ResumeTask(id string) (tasks.Task, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	if s.boards == nil || s.boards.terminals == nil || s.boards.terminals.ws == nil {
		return tasks.Task{}, errors.New("task terminal launcher unavailable")
	}
	t, err := s.stoppedTask(id)
	if err != nil {
		return t, err
	}
	if t.IssueURL == "" {
		return t, errors.New("this action requires an issue-linked task")
	}
	if _, _, err = tasks.LaunchGitRevision(t); err != nil {
		return t, err
	}
	terms := s.boards.terminals
	request := OpenRequest{Kind: t.Agent, Dir: t.Worktree, Prompt: t.Prompt, Model: t.Model, CodexReasoning: t.CodexReasoning, CodexPermission: t.CodexPermission, PermissionRevision: t.PermissionRevision, PermissionReviewDir: t.Repo}
	// Refuse stale policy and unsupported reasoning before creating a workspace.
	request, err = terms.spill(request)
	if err != nil {
		return t, err
	}
	// A fresh placeholder shell belongs in the main repository, never in the
	// task worktree where it would defeat the stopped-task guard on retry.
	if err = terms.ws.Ensure(t.Repo); err != nil {
		return t, err
	}
	if _, err = terms.placeIDShellUnlocked(request, "window", "", ""); err != nil {
		return t, err
	}
	return t, nil
}
