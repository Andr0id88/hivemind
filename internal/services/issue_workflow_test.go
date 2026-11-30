package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// Exercise the production issue planner, queue, task store, check runner and
// integration journal together. Only agent observations and GitHub are fakes.
func TestIssueWorkflowRequiresChecksAndPreservesDestination(t *testing.T) {
	dir := issueRepo(t)
	git := func(where string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", where}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(dir, "config", "user.name", "Fixture")
	git(dir, "config", "user.email", "fixture@example.test")
	write(filepath.Join(dir, "baseline.txt"), "original\n")
	write(filepath.Join(dir, "verify.sh"), "test \"$(cat result.txt)\" = verified\n")
	git(dir, "add", ".")
	git(dir, "commit", "-qm", "fixture baseline")
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	if err := os.Mkdir(filepath.Join(config, "hivemind"), 0700); err != nil {
		t.Fatal(err)
	}
	command := "sh verify.sh"
	write(filepath.Join(config, "hivemind", "config.toml"), fmt.Sprintf("[checks]\n%q = %q\n", dir, command))
	store := tasks.Open(t.TempDir())
	sources := map[int]issues.Issue{
		7: {Number: 7, Title: "Implement fixture result", Body: "Produce verified output", State: "OPEN"},
		8: {Number: 8, Title: "Consume fixture result", Body: "Requires the first issue", State: "OPEN"},
	}
	client := issues.Client{Run: func(where, input, program string, args ...string) ([]byte, error) {
		if program == "git" {
			return exec.Command("git", append([]string{"-C", where}, args...)...).Output()
		}
		if len(args) < 3 || args[0] != "issue" || args[1] != "view" {
			return nil, errors.New("fixture refuses all remote writes")
		}
		var n int
		if _, err := fmt.Sscan(args[2], &n); err != nil {
			return nil, err
		}
		return json.Marshal(sources[n])
	}}
	starts, reviews := 0, 0
	live := "permission"
	engine := board.New(filepath.Join(t.TempDir(), "board.json"), board.Deps{
		Route: func(pinned, _, _ string) (string, bool, string) { return pinned, true, "" },
		StartItem: func(item board.Item) (string, error) {
			starts++
			task, err := store.StartQueuedIssue(item.Repo, item.Agent, item.Prompt, item.Title, item.IssueURL, item.Model, item.ID, item.BaseBranch)
			return task.ID, err
		},
		TaskState: func(id string) (board.TaskState, error) {
			task, err := store.Get(id)
			if err != nil {
				return board.TaskState{}, err
			}
			if task.State == tasks.Merged {
				return board.TaskState{Closed: "merged"}, nil
			}
			check, err := store.Checks(id, command)
			if err != nil {
				return board.TaskState{}, err
			}
			return board.TaskState{Live: live, Commits: 1, CheckReady: check.Ready, CheckReason: check.Reason}, nil
		},
		StartReview: func(string) (string, error) { reviews++; return "fixture-review", nil },
		ReviewState: func(string) string { return "done" },
	})
	service := IssueService{client: client, tasks: store, boards: &BoardService{engine: engine, terminals: permissionService(t)}}
	plan := func(n int) IssuePlan {
		return IssuePlan{Dir: dir, Repository: "owner/repo", Branch: "main", Number: n, Revision: issues.Revision(sources[n]), Agent: "codex", Model: "fixture-model", Brief: issues.Brief{Scope: sources[n].Title, Acceptance: "Output is verified", Checks: command}}
	}
	if _, err := service.Detail(dir, "owner/repo", 7); err != nil {
		t.Fatal(err)
	}
	first, err := queueReviewedIssue(&service, plan(7))
	if err != nil || starts != 0 || !first.Held {
		t.Fatalf("browsing/queueing launched work: %+v %v starts=%d", first, err, starts)
	}
	secondPlan := plan(8)
	secondPlan.Dependencies = []string{first.ID}
	second, err := queueReviewedIssue(&service, secondPlan)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.StartQueued(second.ID); err == nil {
		t.Fatal("dependent work started before integration")
	}
	started, err := engine.StartQueued(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := store.Get(started.TaskID)
	if err != nil || task.Model != "fixture-model" || task.BoardID != first.ID {
		t.Fatalf("task association %+v %v", task, err)
	}
	if _, err := queueReviewedIssue(&service, plan(7)); err == nil || starts != 1 {
		t.Fatal("duplicate worker allowed")
	}
	if err := engine.SetStarted(true); err != nil {
		t.Fatal(err)
	}
	tick := func() {
		t.Helper()
		if _, err := engine.Tick(); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	if reviews != 0 {
		t.Fatal("agent awaiting permission was treated as complete")
	}
	write(filepath.Join(task.Worktree, "result.txt"), "not yet\n")
	git(task.Worktree, "add", ".")
	git(task.Worktree, "commit", "-qm", "fixture agent claims done")
	live = "idle"
	tick()
	tick()
	if _, err := store.Merge(task.ID, git(task.Worktree, "rev-parse", "HEAD")); err == nil {
		t.Fatal("agent/reviewer claim bypassed independently recorded checks")
	}
	failed, err := store.RunCheck(context.Background(), task.ID, command)
	if err != nil || failed.Status != "failed" {
		t.Fatalf("failing check %+v %v", failed, err)
	}
	tick()
	snapshot, err := engine.Get()
	if err != nil || snapshot.Items[0].State == board.Ready {
		t.Fatalf("failed checks became ready %+v %v", snapshot, err)
	}
	write(filepath.Join(task.Worktree, "result.txt"), "verified\n")
	git(task.Worktree, "commit", "-qam", "fixture correct result")
	passed, err := store.RunCheck(context.Background(), task.ID, command)
	if err != nil || passed.Status != "passed" {
		t.Fatalf("passing check %+v %v", passed, err)
	}
	tick()
	snapshot, err = engine.Get()
	if err != nil || snapshot.Items[0].State != board.Ready {
		t.Fatalf("recorded pass not ready %+v %v", snapshot, err)
	}
	final := git(task.Worktree, "rev-parse", "HEAD")
	write(filepath.Join(dir, "baseline.txt"), "user edit\n")
	if _, err := store.Merge(task.ID, final); err == nil {
		t.Fatal("dirty destination accepted")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "baseline.txt")); string(b) != "user edit\n" {
		t.Fatal("blocked integration changed user files")
	}
	write(filepath.Join(dir, "baseline.txt"), "original\n")
	write(filepath.Join(dir, "unrelated.txt"), "preserve this\n")
	if _, err := store.Merge(task.ID, final); err != nil {
		t.Fatal(err)
	}
	view, err := store.Integration(task.ID, command)
	if err != nil || view.Record == nil || view.Verified || view.Record.TaskSHA != final {
		t.Fatalf("integration proof %+v %v", view, err)
	}
	checked, err := store.RunIntegrationCheck(context.Background(), task.ID, command)
	if err != nil || checked.Status != "passed" {
		t.Fatalf("integrated check %+v %v", checked, err)
	}
	view, err = store.Integration(task.ID, command)
	if err != nil || !view.Verified {
		t.Fatalf("integrated result not verified %+v %v", view, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "unrelated.txt")); string(b) != "preserve this\n" {
		t.Fatal("integration/retest changed unrelated files")
	}
	tick()
	if starts != 1 {
		t.Fatal("held dependent started automatically")
	}
	if err := engine.Release(second.ID); err != nil {
		t.Fatal(err)
	}
	tick()
	if starts != 2 {
		t.Fatalf("integrated dependency did not release: starts=%d", starts)
	}
	snapshot, err = engine.Get()
	if err != nil || snapshot.Items[0].State != board.Done || snapshot.Items[1].State != board.Running {
		t.Fatalf("partial batch state %+v %v", snapshot, err)
	}
}
