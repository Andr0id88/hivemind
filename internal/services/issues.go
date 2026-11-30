package services

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/preview"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

type IssueService struct {
	taskIdle     func(string) error
	planMu       sync.Mutex
	planReviews  map[string]savedIssuePlan
	planNow      func() time.Time
	boards       *BoardService
	client       issues.Client
	drafts       *issues.DraftStore
	runner       draftRunner
	tasks        *tasks.Store
	activeDirs   func() []string
	links        *issues.LinkStore
	liveSessions func() []attention.Item
}

func NewIssueService(hub *overview.Hub, inbox *InboxService, runner *hive.Runner, boards ...*BoardService) *IssueService {
	var queue *BoardService
	if len(boards) > 0 {
		queue = boards[0]
	}
	return &IssueService{taskIdle: func(dir string) error {
		if queue == nil {
			return errors.New("terminal status unavailable")
		}
		return stoppedTaskWorktree(queue.terminals, inbox, dir)
	}, boards: queue, links: issues.OpenLinks(hub.Paths.Data), liveSessions: inbox.Get, drafts: issues.OpenDrafts(hub.Paths.Data), runner: runner, tasks: tasks.Open(hub.Paths.Data), activeDirs: func() []string {
		var dirs []string
		for _, i := range inbox.Get() {
			dirs = append(dirs, i.Project)
		}
		return dirs
	}}
}

type IssueProject struct {
	issues.Repository
	Issues  []issues.Issue `json:"issues"`
	Limited bool           `json:"limited"`
	Error   string         `json:"error,omitempty"`
}
type IssueBoard struct {
	Projects []IssueProject `json:"projects"`
	Warnings []string       `json:"warnings"`
	Updated  time.Time      `json:"updated"`
}

func (s *IssueService) repositories(scope string) ([]issues.Repository, []string, error) {
	dirs := []string{}
	if scope != "" {
		dirs = append(dirs, scope)
	}
	if s.activeDirs != nil {
		for _, dir := range s.activeDirs() {
			if dir != "" && projectMatch(dir, scope) {
				dirs = append(dirs, dir)
			}
		}
	}
	ts, err := s.tasks.List()
	if err != nil {
		return nil, nil, err
	}
	for _, t := range ts {
		if t.IssueURL != "" && t.State == tasks.Active && (projectMatch(t.Repo, scope) || projectMatch(t.Worktree, scope)) {
			dirs = append(dirs, t.Repo)
		}
	}
	if s.drafts != nil {
		drafts, err := s.drafts.List()
		if err != nil {
			return nil, nil, err
		}
		for _, d := range drafts {
			if projectMatch(d.Repository.Dir, scope) {
				dirs = append(dirs, d.Repository.Dir)
			}
		}
	}
	if s.links != nil {
		links, err := s.links.List()
		if err != nil {
			return nil, nil, err
		}
		for _, l := range links {
			if projectMatch(l.Project, scope) {
				dirs = append(dirs, l.Project)
			}
		}
	}
	slices.Sort(dirs)
	dirs = slices.Compact(dirs)
	repos := []issues.Repository{}
	warnings := []string{}
	seen := map[string]bool{}
	for _, dir := range dirs {
		r, err := s.client.Resolve(dir)
		if err != nil {
			warnings = append(warnings, dir+": "+err.Error())
			continue
		}
		key := strings.ToLower(r.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(repos) == 12 {
			warnings = append(warnings, "Showing 12 repositories; select a project to see another board.")
			break
		}
		repos = append(repos, r)
	}
	return repos, warnings, nil
}

// List fetches only on a board refresh. Per-repository errors preserve other
// boards, and a small concurrency bound avoids a burst across many projects.
func (s *IssueService) List(scope, state, query string) (IssueBoard, error) {
	rs, warnings, err := s.repositories(scope)
	if err != nil {
		return IssueBoard{}, err
	}
	result := IssueBoard{Projects: make([]IssueProject, len(rs)), Warnings: warnings, Updated: time.Now()}
	var wg sync.WaitGroup
	slots := make(chan struct{}, 3)
	for n, r := range rs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			p := IssueProject{Repository: r, Issues: []issues.Issue{}}
			all, limited, listErr := s.client.List(r, state, query)
			p.Issues, p.Limited = all, limited
			if listErr != nil {
				p.Error = listErr.Error()
				p.Issues = []issues.Issue{}
			}
			result.Projects[n] = p
		}()
	}
	wg.Wait()
	result.Updated = time.Now()
	return result, nil
}
func (s *IssueService) checked(dir, expected string) (issues.Repository, error) {
	r, err := s.client.Resolve(dir)
	if err != nil {
		return r, err
	}
	if !strings.EqualFold(r.Name, expected) {
		return r, errors.New("repository changed; refresh the issue board before continuing")
	}
	return r, nil
}
func (s *IssueService) Create(dir, repo, title, body string) (issues.Issue, error) {
	r, err := s.checked(dir, repo)
	if err != nil {
		return issues.Issue{}, err
	}
	return s.client.Create(r, title, body)
}

type IssueDetail struct {
	issues.Issue
	HTML     string `json:"html"`
	Revision string `json:"revision"`
}

func (s *IssueService) Detail(dir, repo string, number int) (IssueDetail, error) {
	r, err := s.checked(dir, repo)
	if err != nil {
		return IssueDetail{}, err
	}
	i, err := s.client.Get(r, number)
	if err != nil {
		return IssueDetail{}, err
	}
	html, err := preview.Markdown([]byte(i.Body))
	return IssueDetail{Issue: i, HTML: html, Revision: issues.Revision(i)}, err
}

// Assign creates a linked task; the frontend opens its chosen agent using the
// same two-step task launch/retry flow as Work. No GitHub assignment is changed.
func (s *IssueService) Assign(dir, repo string, number int, agentID, branch string) (tasks.Task, error) {
	if !slices.Contains(agent.IDs, agentID) {
		return tasks.Task{}, fmt.Errorf("unknown agent %q", agentID)
	}
	r, err := s.checked(dir, repo)
	if err != nil {
		return tasks.Task{}, err
	}
	if r.Branch == "" {
		return tasks.Task{}, errors.New("the main checkout needs a branch before starting issue work")
	}
	if r.Branch != branch {
		return tasks.Task{}, errors.New("the checkout branch changed; refresh the issue board before starting work")
	}
	issue, err := s.client.Get(r, number)
	if err != nil {
		return tasks.Task{}, err
	}
	if issue.State != "open" {
		return tasks.Task{}, errors.New("issue is closed; refresh the board")
	}
	return s.tasks.StartIssue(r.Dir, agentID, issues.Prompt(issue), fmt.Sprintf("#%d %s", issue.Number, issue.Title), issue.URL)
}
