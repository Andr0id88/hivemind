package services

import (
	"errors"
	"strings"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/issues"
)

type draftRunner interface {
	StartWhy(hive.Spec, string) (hive.Run, error)
	Get(string) (hive.Run, bool)
	Cancel(string) error
}
type IssueDraft struct {
	issues.Draft
	Status string `json:"status"`
	Error  string `json:"error,omitempty"`
	Output string `json:"output,omitempty"`
}

func (s *IssueService) draft(d issues.Draft) IssueDraft {
	result := IssueDraft{Draft: d, Status: "ready"}
	if d.RunID == "" {
		return result
	}
	if s.runner == nil {
		result.Status = "failed"
		result.Error = "agent runner unavailable"
		return result
	}
	r, ok := s.runner.Get(d.RunID)
	if !ok {
		result.Status = "failed"
		result.Error = "agent run is no longer available"
		return result
	}
	result.Status = string(r.Status)
	if r.Status == hive.Done {
		title, body, err := issues.ParseDraft(r.Output)
		if err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			result.Output = r.Output
		} else {
			result.Status = "ready"
			result.Title = title
			result.Body = body
		}
	} else if r.Status != hive.Running {
		result.Error = r.Error
		result.Output = r.Output
	}
	return result
}
func (s *IssueService) Drafts(scope string) ([]IssueDraft, error) {
	result := []IssueDraft{}
	if s.drafts == nil {
		return result, nil
	}
	all, err := s.drafts.List()
	if err != nil {
		return nil, err
	}
	// The board resolves child directories and linked worktrees to the original
	// GitHub repository; drafts follow that same scope.
	var scopedRepo string
	if scope != "" {
		for _, d := range all {
			if !projectMatch(d.Repository.Dir, scope) {
				if r, e := s.client.Resolve(scope); e == nil {
					scopedRepo = r.Name
				}
				break
			}
		}
	}
	for _, d := range all {
		if projectMatch(d.Repository.Dir, scope) || scopedRepo != "" && strings.EqualFold(scopedRepo, d.Repository.Name) {
			result = append(result, s.draft(d))
		}
	}
	return result, nil
}
func (s *IssueService) StartDraft(dir, repo, agent, brief string) (IssueDraft, error) {
	if s.runner == nil || s.drafts == nil {
		return IssueDraft{}, errors.New("issue drafting unavailable")
	}
	if strings.TrimSpace(brief) == "" || len(brief) > 16000 {
		return IssueDraft{}, errors.New("describe the issue in 1–16000 bytes")
	}
	r, err := s.checked(dir, repo)
	if err != nil {
		return IssueDraft{}, err
	}
	run, err := s.runner.StartWhy(hive.Spec{Agent: agent, Dir: r.Dir, Prompt: issues.DraftPrompt(brief)}, "issue draft: "+r.Name)
	if err != nil {
		return IssueDraft{}, err
	}
	d, err := s.drafts.Save(issues.Draft{Repository: r, Brief: brief, Agent: agent, RunID: run.ID})
	if err != nil {
		_ = s.runner.Cancel(run.ID)
		return IssueDraft{}, err
	}
	return s.draft(d), nil
}
func (s *IssueService) CancelDraft(id string) error {
	d, err := s.drafts.Get(id)
	if err != nil {
		return err
	}
	if d.RunID == "" {
		return nil
	}
	return s.runner.Cancel(d.RunID)
}
func (s *IssueService) RemoveDraft(id string) error {
	d, err := s.drafts.Get(id)
	if err != nil {
		return err
	}
	if s.draft(d).Status == "running" {
		return errors.New("stop the draft agent before removing its draft")
	}
	return s.drafts.Remove(id)
}
