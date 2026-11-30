package services

import (
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"strings"
)

type IssueWorkCounts struct {
	Total      int `json:"total"`
	Queued     int `json:"queued"`
	Running    int `json:"running"`
	Input      int `json:"input"`
	Review     int `json:"review"`
	Integrated int `json:"integrated"`
	Stopped    int `json:"stopped"`
}

func canonicalIssue(url string) string { return strings.ToLower(strings.TrimRight(url, "/")) }
func countIssueWork(scope string, all []tasks.Task, items []board.Item, live []attention.Item) IssueWorkCounts {
	latest := map[string]tasks.Task{}
	for _, t := range all {
		if t.IssueURL == "" || (!projectMatch(t.Repo, scope) && !projectMatch(t.Worktree, scope)) {
			continue
		}
		key := canonicalIssue(t.IssueURL)
		old, ok := latest[key]
		if !ok || (t.State == tasks.Active && old.State != tasks.Active) || (t.State == old.State && t.Created.After(old.Created)) || (t.State != tasks.Active && old.State != tasks.Active && t.Created.After(old.Created)) {
			latest[key] = t
		}
	}
	states := map[string]string{}
	for url, t := range latest {
		switch t.State {
		case tasks.Merged:
			states[url] = "integrated"
		case tasks.Active:
			states[url] = "stopped"
			for _, it := range live {
				if !projectMatch(it.Project, t.Worktree) {
					continue
				}
				switch it.State {
				case attention.Permission:
					states[url] = "input"
				case attention.Working, attention.Pending:
					if states[url] != "input" {
						states[url] = "running"
					}
				case attention.Idle, attention.Ready:
					if states[url] == "stopped" {
						states[url] = "review"
					}
				}
			}
		}
	}
	// A newer queue entry supersedes completed historical attempts. Entries tied
	// to an existing task use that task's current state, never a second count.
	newest := map[string]board.Item{}
	for _, it := range items {
		if it.IssueURL == "" || !projectMatch(it.Repo, scope) || it.State == board.Done {
			continue
		}
		key := canonicalIssue(it.IssueURL)
		old, ok := newest[key]
		if !ok || it.Created.After(old.Created) {
			newest[key] = it
		}
	}
	for url, it := range newest {
		t, has := latest[url]
		if has && t.State == tasks.Active {
			continue
		}
		if has && t.Created.After(it.Created) {
			continue
		}
		if it.TaskID != "" {
			continue
		}
		if it.State == board.Queued {
			states[url] = "queued"
		} else {
			states[url] = "stopped"
		}
	}
	var c IssueWorkCounts
	for _, st := range states {
		c.Total++
		switch st {
		case "queued":
			c.Queued++
		case "running":
			c.Running++
		case "input":
			c.Input++
		case "review":
			c.Review++
		case "integrated":
			c.Integrated++
		default:
			c.Stopped++
		}
	}
	return c
}
func (s *IssueService) WorkCounts(scope string) (IssueWorkCounts, error) {
	if s.boards == nil || s.liveSessions == nil {
		return IssueWorkCounts{}, errors.New("local issue status unavailable")
	}
	all, err := s.tasks.List()
	if err != nil {
		return IssueWorkCounts{}, err
	}
	b, err := s.boards.Get()
	if err != nil {
		return IssueWorkCounts{}, err
	}
	ids := map[string]bool{}
	for _, t := range all {
		ids[t.ID] = true
	}
	for _, it := range b.Items {
		if projectMatch(it.Repo, scope) && it.IssueURL != "" && it.TaskID != "" && !ids[it.TaskID] {
			return IssueWorkCounts{}, fmt.Errorf("queue item %s references unavailable task %s; inspect the queue before trusting counts", it.ID, it.TaskID)
		}
	}
	return countIssueWork(scope, all, b.Items, s.liveSessions()), nil
}
