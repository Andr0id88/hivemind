package services

import (
	"encoding/json"
	"errors"
	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIssuePlansPreserveModelBriefHoldAndNoRemoteWrites(t *testing.T) {
	dir := issueRepo(t)
	store := tasks.Open(t.TempDir())
	calls := []string{}
	starts := 0
	issue := issues.Issue{Number: 7, Title: "Fixture change", Body: "Issue source", State: "OPEN"}
	client := issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program == "git" {
			return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		}
		calls = append(calls, strings.Join(args, " "))
		if len(args) < 2 || args[0] != "issue" || (args[1] != "view" && args[1] != "list") {
			return nil, errors.New("remote write refused")
		}
		if args[1] == "list" {
			return json.Marshal([]issues.Issue{issue})
		}
		return json.Marshal(issue)
	}}
	e := board.New(filepath.Join(t.TempDir(), "board.json"), board.Deps{StartItem: func(item board.Item) (string, error) {
		starts++
		task, err := store.StartQueuedIssue(item.Repo, item.Agent, item.Prompt, item.Title, item.IssueURL, item.Model, item.ID, item.BaseBranch)
		return task.ID, err
	}})
	service := IssueService{client: client, tasks: store, boards: &BoardService{engine: e, terminals: permissionService(t)}}
	p := IssuePlan{Dir: dir, Repository: "owner/repo", Branch: "main", Number: 7, Revision: issues.Revision(issue), Agent: "codex", Model: "fixture-model", Brief: issues.Brief{Scope: "Only fixture parser", Acceptance: "Reject empty fixture", Checks: "Run configured check"}}
	bad := p
	bad.Brief.Acceptance = ""
	if _, err := queueReviewedIssue(&service, bad); err == nil {
		t.Fatal("brief was not required")
	}
	imported, err := service.LabelIssues(dir, "owner/repo", "ready for work")
	if err != nil || len(imported.Issues) != 1 || !strings.Contains(calls[len(calls)-1], `label:"ready for work"`) {
		t.Fatalf("label import %+v %v %v", imported, err, calls)
	}
	original := issue.Body
	issue.Body = "Changed after review"
	if _, err := queueReviewedIssue(&service, p); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Fatalf("stale issue accepted %v", err)
	}
	issue.Body = original
	invalid := p
	invalid.Model = "--unexpected-option"
	if _, err := queueReviewedIssue(&service, invalid); err == nil {
		t.Fatal("invalid model reached launch")
	}
	queued, err := queueReviewedIssue(&service, p)
	if err != nil || !queued.Held || starts != 0 {
		t.Fatalf("queue %+v %v starts=%d", queued, err, starts)
	}
	if _, err := queueReviewedIssue(&service, p); err == nil {
		t.Fatal("duplicate queue entry allowed")
	}
	if _, err := exec.Command("git", "-C", dir, "checkout", "-qb", "different-base").CombinedOutput(); err != nil {
		t.Fatal(err)
	}
	wrong, err := e.StartQueued(queued.ID)
	if err != nil || wrong.State != board.Failed || !strings.Contains(wrong.Note, "branch changed") {
		t.Fatalf("wrong branch %+v %v", wrong, err)
	}
	if all, _ := store.List(); len(all) != 0 {
		t.Fatal("branch drift created task")
	}
	if _, err := exec.Command("git", "-C", dir, "checkout", "-q", "main").CombinedOutput(); err != nil {
		t.Fatal(err)
	}
	if err := e.RetryPreparation(queued.ID); err != nil {
		t.Fatal(err)
	}
	started, err := e.StartQueued(queued.ID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := store.Get(started.TaskID)
	if err != nil || task.Model != "fixture-model" || task.BoardID != queued.ID || task.IssueURL == "" || !strings.Contains(task.Prompt, p.Brief.Acceptance) {
		t.Fatalf("task %+v %v", task, err)
	}
	snap, _ := e.Get()
	if snap.Started {
		t.Fatal("global dispatch changed")
	}
	if _, err := queueReviewedIssue(&service, p); err == nil {
		t.Fatal("existing task duplicated")
	}
}
func TestIssueStartReportsPreparationFailureAsStructuredState(t *testing.T) {
	dir := issueRepo(t)
	store := tasks.Open(t.TempDir())
	client := issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program == "git" {
			return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		}
		return json.Marshal(issues.Issue{Number: 7, Title: "Fixture", State: "OPEN"})
	}}
	engine := board.New(filepath.Join(t.TempDir(), "board.json"), board.Deps{StartItem: func(board.Item) (string, error) { return "", errors.New("fixture preparation failed") }})
	service := IssueService{client: client, tasks: store, boards: &BoardService{engine: engine, terminals: permissionService(t)}}
	result, err := startReviewedIssue(&service, IssuePlan{Dir: dir, Repository: "owner/repo", Branch: "main", Number: 7, Revision: issues.Revision(issues.Issue{Number: 7, Title: "Fixture", State: "OPEN"}), Agent: "codex", Brief: issues.Brief{Scope: "s", Acceptance: "a", Checks: "c"}})
	if err != nil || result.Task != nil || result.Item.State != board.Failed || result.Error != "fixture preparation failed" {
		t.Fatalf("failure %+v %v", result, err)
	}
}

func queueReviewedIssue(s *IssueService, plan IssuePlan) (board.Item, error) {
	review, err := s.ReviewPlan(plan)
	if err != nil {
		return board.Item{}, err
	}
	return s.QueuePlan(review.Token)
}
func startReviewedIssue(s *IssueService, plan IssuePlan) (IssueStart, error) {
	review, err := s.ReviewPlan(plan)
	if err != nil {
		return IssueStart{}, err
	}
	return s.StartPlan(review.Token)
}
