package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/launchpermissions"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"slices"
	"strconv"
	"strings"
	"time"
)

type IssuePlan struct {
	CodexReasoning  string       `json:"codexReasoning,omitempty"`
	Dir             string       `json:"dir"`
	Repository      string       `json:"repository"`
	Branch          string       `json:"branch"`
	Number          int          `json:"number"`
	Revision        string       `json:"revision"`
	Agent           string       `json:"agent"`
	Model           string       `json:"model"`
	CodexPermission string       `json:"codexPermission"`
	Brief           issues.Brief `json:"brief"`
	Dependencies    []string     `json:"dependencies"`
}
type IssueStart struct {
	Item  board.Item  `json:"item"`
	Task  *tasks.Task `json:"task,omitempty"`
	Error string      `json:"error,omitempty"`
}

func (s *IssueService) plannedItem(plan IssuePlan) (board.Item, string, error) {
	if s.boards == nil {
		return board.Item{}, "", errors.New("issue queue is unavailable")
	}
	if !slices.Contains(agent.IDs, plan.Agent) {
		return board.Item{}, "", errors.New("choose an installed agent")
	}
	if len(plan.Model) > 256 || !launch.ValidModel(plan.Model) {
		return board.Item{}, "", errors.New("invalid model choice")
	}
	if err := plan.Brief.Validate(); err != nil {
		return board.Item{}, "", err
	}
	repo, err := s.checked(plan.Dir, plan.Repository)
	if err != nil {
		return board.Item{}, "", err
	}
	if repo.Branch == "" || repo.Branch != plan.Branch {
		return board.Item{}, "", errors.New("checkout branch changed; refresh issues")
	}
	issue, err := s.client.Get(repo, plan.Number)
	if err != nil {
		return board.Item{}, "", err
	}
	if plan.Revision == "" || plan.Revision != issues.Revision(issue) {
		return board.Item{}, "", errors.New("issue changed since it was reviewed; refresh and review its scope again")
	}
	if issue.State != "open" {
		return board.Item{}, "", errors.New("issue is closed; refresh issues")
	}
	existing, err := s.tasks.List()
	if err != nil {
		return board.Item{}, "", err
	}
	for _, task := range existing {
		if task.State == tasks.Active && strings.EqualFold(task.IssueURL, issue.URL) {
			return board.Item{}, "", fmt.Errorf("issue already has task %s; open its existing work", task.ID)
		}
	}
	prompt, err := issues.ReviewedPrompt(issue, plan.Brief)
	if err != nil {
		return board.Item{}, "", err
	}
	head, err := s.client.Head(repo)
	if err != nil {
		return board.Item{}, "", err
	}
	return board.Item{Prompt: strings.TrimSpace(prompt), Repo: repo.Dir, BaseBranch: plan.Branch, Agent: plan.Agent, Model: plan.Model, CodexReasoning: plan.CodexReasoning, CodexPermission: plan.CodexPermission, IssueURL: issue.URL, Title: fmt.Sprintf("#%d %s", issue.Number, issue.Title), Dependencies: append([]string{}, plan.Dependencies...)}, head, nil
}

// IssuePlanReview is a read-only, expiring snapshot. Confirmation takes only its
// opaque token, so editing a browser object cannot change the approved launch.
type IssuePlanReview struct {
	Token          string                     `json:"token"`
	Expires        time.Time                  `json:"expires"`
	Plan           IssuePlan                  `json:"plan"`
	Prompt         string                     `json:"prompt"`
	IssueURL       string                     `json:"issueUrl"`
	WorktreeCommit string                     `json:"worktreeCommit,omitempty"`
	BaseCommit     string                     `json:"baseCommit"`
	ModelSource    string                     `json:"modelSource"`
	Permissions    *launchpermissions.Summary `json:"permissions,omitempty"`
}
type savedIssuePlan struct {
	Task            *tasks.Task
	TaskGitRevision string
	TaskRevision    string
	Review          IssuePlanReview
	Item            board.Item
}

func (s *IssueService) planTime() time.Time {
	if s.planNow != nil {
		return s.planNow()
	}
	return time.Now()
}

func (s *IssueService) ReviewPlan(plan IssuePlan) (IssuePlanReview, error) {
	if plan.Agent != "codex" && plan.CodexPermission != "" {
		return IssuePlanReview{}, errors.New("permission selection is only available for Codex")
	}
	if plan.Agent == "codex" {
		if s.boards == nil || s.boards.terminals == nil {
			return IssuePlanReview{}, errors.New("permission review is unavailable")
		}
		// Freeze the saved Hivemind choice before reviewing it. Later default changes
		// cannot silently change a held entry's requested flags.
		plan.CodexPermission, _ = s.boards.terminals.permissionMode(plan.CodexPermission, false)
		if _, err := launch.CodexPermissionArgs(launch.Request{Kind: plan.Agent, CodexPermission: plan.CodexPermission}); err != nil {
			return IssuePlanReview{}, err
		}
	}
	item, head, err := s.plannedItem(plan)
	if err != nil {
		return IssuePlanReview{}, err
	}
	plan.Dir = item.Repo
	modelSource := "Explicit model for this launch"
	if plan.Model == "" {
		current := models.Default(plan.Agent, item.Repo, agent.ConfigHomes())
		if current.Model != "" && launch.ValidModel(current.Model) {
			plan.Model, item.Model = current.Model, current.Model
			modelSource = "Configured default resolved for this review and pinned to this launch: " + current.Source
		} else {
			modelSource = "Provider default at launch; no configured model could be observed. Profiles, login-shell overrides and provider routing may affect the actual model."
		}
	}
	if plan.CodexReasoning != "" {
		if plan.Agent != "codex" {
			return IssuePlanReview{}, errors.New("reasoning selection is only available for Codex")
		}
		if err := models.ValidateCodexReasoning(agent.ConfigHomes(), plan.Model, plan.CodexReasoning); err != nil {
			return IssuePlanReview{}, err
		}
	}
	review := IssuePlanReview{Plan: plan, Prompt: item.Prompt, IssueURL: item.IssueURL, BaseCommit: head, ModelSource: modelSource, Expires: s.planTime().Add(15 * time.Minute)}
	if plan.Agent == "codex" {
		permissions, err := s.boards.terminals.PermissionPreview(item.Repo, plan.CodexPermission)
		if err != nil {
			return IssuePlanReview{}, err
		}
		if permissions.Error != "" {
			return IssuePlanReview{}, errors.New(permissions.Error)
		}
		review.Permissions = &permissions
		item.PermissionRevision = permissionRevision(permissions)
	}
	var id [24]byte
	if _, err := rand.Read(id[:]); err != nil {
		return IssuePlanReview{}, err
	}
	review.Token = hex.EncodeToString(id[:])
	s.planMu.Lock()
	defer s.planMu.Unlock()
	if s.planReviews == nil {
		s.planReviews = map[string]savedIssuePlan{}
	}
	for token, saved := range s.planReviews {
		if !s.planTime().Before(saved.Review.Expires) {
			delete(s.planReviews, token)
		}
	}
	if len(s.planReviews) >= 128 {
		return IssuePlanReview{}, errors.New("too many launch reviews; cancel an old review or wait for it to expire")
	}
	// Copy slices before storing; no caller-owned reference can mutate the token.
	saved := review
	saved.Plan.Dependencies = append([]string{}, review.Plan.Dependencies...)
	s.planReviews[review.Token] = savedIssuePlan{Review: saved, Item: item}
	return review, nil
}

func (s *IssueService) CancelPlanReview(token string) {
	s.planMu.Lock()
	defer s.planMu.Unlock()
	delete(s.planReviews, token)
}

func (s *IssueService) QueuePlan(token string) (board.Item, error) {
	s.planMu.Lock()
	saved, ok := s.planReviews[token]
	delete(s.planReviews, token) // Every confirmation attempt consumes its snapshot.
	s.planMu.Unlock()
	if !ok || saved.Task != nil || !s.planTime().Before(saved.Review.Expires) {
		return board.Item{}, errors.New("launch review expired or already used; review the launch again")
	}
	current, head, err := s.plannedItem(saved.Review.Plan)
	if err != nil {
		return board.Item{}, err
	}
	if head != saved.Review.BaseCommit || current.Prompt != saved.Item.Prompt || current.Repo != saved.Item.Repo {
		return board.Item{}, errors.New("issue or base changed since launch review; review the launch again")
	}
	if saved.Item.PermissionRevision != "" {
		summary, err := s.boards.terminals.PermissionPreview(saved.Item.Repo, saved.Item.CodexPermission)
		if err != nil {
			return board.Item{}, err
		}
		if summary.Error != "" {
			return board.Item{}, errors.New(summary.Error)
		}
		if permissionRevision(summary) != saved.Item.PermissionRevision {
			return board.Item{}, errors.New("the Codex configuration changed since launch review. Review the launch again")
		}
	}
	if saved.Item.CodexReasoning != "" {
		if err := models.ValidateCodexReasoning(agent.ConfigHomes(), saved.Item.Model, saved.Item.CodexReasoning); err != nil {
			return board.Item{}, err
		}
	}
	return s.boards.engine.AddIssue(saved.Item)
}

func (s *IssueService) StartPlan(token string) (IssueStart, error) {
	queued, err := s.QueuePlan(token)
	if err != nil {
		return IssueStart{}, err
	}
	result := IssueStart{Item: queued}
	started, err := s.boards.engine.StartQueued(queued.ID)
	if started.ID != "" {
		result.Item = started
	}
	if err != nil {
		result.Error = err.Error()
	}
	if started.TaskID != "" {
		task, err := s.tasks.Get(started.TaskID)
		if err != nil {
			result.Error = "Task created but could not be read: " + err.Error()
		} else {
			result.Task = &task
		}
	}
	if started.Note != "" && result.Error == "" {
		result.Error = started.Note
	}
	return result, nil
}
func (s *IssueService) LabelIssues(dir, repo, label string) (IssueProject, error) {
	label = strings.TrimSpace(label)
	if label == "" || len(label) > 128 || strings.ContainsAny(label, "\r\n\x00") {
		return IssueProject{}, errors.New("provide one label, up to 128 characters")
	}
	repository, err := s.checked(dir, repo)
	if err != nil {
		return IssueProject{}, err
	}
	all, limited, err := s.client.List(repository, "open", "label:"+strconv.Quote(label))
	if err != nil {
		return IssueProject{}, err
	}
	return IssueProject{Repository: repository, Issues: all, Limited: limited}, nil
}
