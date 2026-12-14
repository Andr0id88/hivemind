package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"slices"
	"strings"
	"time"
)

type TaskLaunchChoice struct {
	CodexReasoning  string `json:"codexReasoning,omitempty"`
	ID              string `json:"id"`
	Agent           string `json:"agent"`
	Model           string `json:"model"`
	Prompt          string `json:"prompt"`
	CodexPermission string `json:"codexPermission"`
}

func (s *IssueService) stoppedTask(id string) (tasks.Task, error) {
	t, err := s.tasks.Get(id)
	if err != nil {
		return t, err
	}
	if t.State != tasks.Active {
		return t, errors.New("only open tasks can be reviewed")
	}
	if s.taskIdle == nil {
		return t, errors.New("cannot verify worktree terminals")
	}
	if err := s.taskIdle(t.Worktree); err != nil {
		return t, err
	}
	if s.liveSessions == nil {
		return t, errors.New("cannot verify running sessions")
	}
	for _, it := range s.liveSessions() {
		if it.Project == t.Worktree {
			return t, errors.New("a session remains associated with this worktree; stop it in Terminals before changing the launch")
		}
	}
	return t, nil
}

// ReviewTaskLaunch changes no task and starts no agent. It is intentionally
// separate from a provider's conversation-resume command.
func (s *IssueService) ReviewTaskLaunch(choice TaskLaunchChoice) (IssuePlanReview, error) {
	t, err := s.stoppedTask(choice.ID)
	if err != nil {
		return IssuePlanReview{}, err
	}
	if !slices.Contains(agent.IDs, choice.Agent) || len(choice.Model) > 256 || !launch.ValidModel(choice.Model) {
		return IssuePlanReview{}, errors.New("invalid agent or model")
	}
	choice.Prompt = strings.TrimSpace(choice.Prompt)
	if choice.Prompt == "" || len(choice.Prompt) > 64000 {
		return IssuePlanReview{}, errors.New("review a prompt of 1 to 64000 bytes")
	}
	gitRevision, worktreeHead, err := tasks.LaunchGitRevision(t)
	if err != nil {
		return IssuePlanReview{}, err
	}
	if choice.CodexReasoning != "" {
		if choice.Agent != "codex" {
			return IssuePlanReview{}, errors.New("reasoning selection is only available for Codex")
		}
		if err := models.ValidateCodexReasoning(agent.ConfigHomes(), choice.Model, choice.CodexReasoning); err != nil {
			return IssuePlanReview{}, err
		}
	}
	next := t
	next.CodexReasoning = choice.CodexReasoning
	next.Agent, next.Model, next.Prompt, next.CodexPermission, next.PermissionRevision = choice.Agent, choice.Model, choice.Prompt, choice.CodexPermission, ""
	review := IssuePlanReview{Plan: IssuePlan{Dir: t.Repo, Branch: t.Base, Agent: choice.Agent, Model: choice.Model, CodexReasoning: choice.CodexReasoning, CodexPermission: choice.CodexPermission}, Prompt: choice.Prompt, IssueURL: t.IssueURL, BaseCommit: t.BaseCommit, Expires: s.planTime().Add(15 * time.Minute), ModelSource: "Explicit choice, or provider default at launch if empty. Reasoning is provider-configured unless explicitly selected below."}
	if choice.Agent == "codex" {
		if s.boards == nil || s.boards.terminals == nil {
			return review, errors.New("permission review unavailable")
		}
		mode, _ := s.boards.terminals.permissionMode(choice.CodexPermission, false)
		if _, err := launch.CodexPermissionArgs(launch.Request{Kind: "codex", CodexPermission: mode}); err != nil {
			return review, err
		}
		summary, err := s.boards.terminals.PermissionPreview(t.Repo, mode)
		if err != nil {
			return review, err
		}
		if summary.Error != "" {
			return review, errors.New(summary.Error)
		}
		next.CodexPermission, next.PermissionRevision = mode, permissionRevision(summary)
		review.Permissions = &summary
		review.Plan.CodexPermission = mode
	} else if choice.CodexPermission != "" {
		return review, errors.New("permission selection is only available for Codex")
	}
	var id [24]byte
	if _, err := rand.Read(id[:]); err != nil {
		return review, err
	}
	review.Token = hex.EncodeToString(id[:])
	review.WorktreeCommit = worktreeHead
	s.planMu.Lock()
	defer s.planMu.Unlock()
	if s.planReviews == nil {
		s.planReviews = map[string]savedIssuePlan{}
	}
	for key, saved := range s.planReviews {
		if !s.planTime().Before(saved.Review.Expires) {
			delete(s.planReviews, key)
		}
	}
	if len(s.planReviews) >= 128 {
		return review, errors.New("too many launch reviews; cancel a review or wait for expiry")
	}
	s.planReviews[review.Token] = savedIssuePlan{Review: review, Task: &next, TaskRevision: tasks.LaunchRevision(t), TaskGitRevision: gitRevision}
	return review, nil
}

func (s *IssueService) ConfirmTaskLaunch(token string) (tasks.Task, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	s.planMu.Lock()
	saved, ok := s.planReviews[token]
	delete(s.planReviews, token)
	s.planMu.Unlock()
	if !ok || saved.Task == nil || !s.planTime().Before(saved.Review.Expires) {
		return tasks.Task{}, errors.New("task review expired or already used; review again")
	}
	if _, err := s.stoppedTask(saved.Task.ID); err != nil {
		return tasks.Task{}, err
	}
	if saved.Task.PermissionRevision != "" {
		summary, err := s.boards.terminals.PermissionPreview(saved.Task.Repo, saved.Task.CodexPermission)
		if err != nil {
			return tasks.Task{}, err
		}
		if summary.Error != "" {
			return tasks.Task{}, errors.New(summary.Error)
		}
		if permissionRevision(summary) != saved.Task.PermissionRevision {
			return tasks.Task{}, errors.New("the Codex configuration changed. Review the task launch again")
		}
	}
	if err := models.ValidateCodexReasoning(agent.ConfigHomes(), saved.Task.Model, saved.Task.CodexReasoning); err != nil {
		return tasks.Task{}, err
	}
	gitRevision, _, err := tasks.LaunchGitRevision(*saved.Task)
	if err != nil {
		return tasks.Task{}, err
	}
	if gitRevision != saved.TaskGitRevision {
		return tasks.Task{}, errors.New("task branch, HEAD or base changed; review task launch again")
	}
	return s.tasks.UpdateLaunch(saved.Task.ID, saved.TaskRevision, *saved.Task)
}
