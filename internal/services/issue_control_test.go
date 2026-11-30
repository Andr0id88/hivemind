package services

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

func TestIssueBatchPartialFailureSurvivesRestartAndNeverStarts(t *testing.T) {
	s, p, _, _ := issueReviewFixture(t)
	path := filepath.Join(t.TempDir(), "queue.json")
	starts := 0
	s.boards.engine = board.New(path, board.Deps{StartItem: func(board.Item) (string, error) { starts++; return "unexpected", nil }})
	first, err := s.ReviewPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := s.ReviewPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.QueuePlans([]string{"expired-token", first.Token, duplicate.Token})
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 3 || result[0].Error == "" || result[1].Item == nil || !result[1].Item.Held || result[2].Error == "" {
		t.Fatalf("partial results: %+v", result)
	}
	if starts != 0 {
		t.Fatal("batch dispatched without release")
	}
	restored, err := board.New(path, board.Deps{}).Get()
	if err != nil || len(restored.Items) != 1 || !restored.Items[0].Held || restored.Started {
		t.Fatalf("restart lost held success: %+v %v", restored, err)
	}
	retry, err := s.QueuePlans([]string{first.Token, duplicate.Token})
	if err != nil || retry[0].Error == "" || retry[1].Error == "" {
		t.Fatal("consumed reviews reused", retry, err)
	}
	if _, err := s.QueuePlans([]string{"same", "same"}); err == nil {
		t.Fatal("duplicate token batch accepted")
	}
}

func existingReviewTask(t *testing.T) (*IssueService, tasks.Task, *string) {
	t.Helper()
	s, p, _, config := issueReviewFixture(t)
	task, err := s.tasks.StartQueuedIssue(p.Dir, p.Agent, "Original reviewed prompt", "Issue task", "https://github.com/owner/repo/issues/7", p.Model, "queue-fixture", p.Branch, tasks.IssueLaunch{CodexPermission: "ask", PermissionRevision: "old-policy"})
	if err != nil {
		t.Fatal(err)
	}
	s.liveSessions = func() []attention.Item { return nil }
	s.taskIdle = func(string) error { return nil }
	return s, task, config
}
func taskChoice(t tasks.Task) TaskLaunchChoice {
	return TaskLaunchChoice{ID: t.ID, Agent: t.Agent, Model: t.Model, Prompt: t.Prompt, CodexPermission: t.CodexPermission}
}

func TestTaskLaunchRereviewPreservesHistoryAndChecksAfterRestart(t *testing.T) {
	s, task, _ := existingReviewTask(t)
	for _, kind := range []string{"guidance", "cancellation-request", "completion"} {
		if _, err := s.tasks.RecordWorkflow(task.ID, kind, "User record: "+kind); err != nil {
			t.Fatal(err)
		}
	}
	choice := taskChoice(task)
	choice.Agent = "claude"
	choice.CodexPermission = ""
	choice.Model = "fixture-new-model"
	choice.Prompt = "Reviewed handoff with unfinished scope"
	review, err := s.ReviewTaskLaunch(choice)
	if err != nil {
		t.Fatal(err)
	}
	review.Plan.Agent = "copilot"
	review.Prompt = "browser tampering"
	updated, err := s.ConfirmTaskLaunch(review.Token)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != task.ID || updated.Branch != task.Branch || updated.Agent != "claude" || updated.Prompt != choice.Prompt || len(updated.Workflow) != 4 {
		t.Fatalf("wrong update: %+v", updated)
	}
	entry := updated.Workflow[3]
	if entry.Kind != "reassignment" || entry.PreviousAgent != "codex" || entry.Launch == nil || entry.Launch.Prompt != choice.Prompt || entry.Launch.Revision == "" {
		t.Fatalf("missing durable choices: %+v", entry)
	}
	if _, err := s.ConfirmTaskLaunch(review.Token); err == nil {
		t.Fatal("task review replayed")
	}
	// Stored records must remain serializable and must never turn a completion
	// report into check evidence. Store reopen is covered by tasks/workflow_test.
	persisted, err := s.tasks.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(persisted)
	if err != nil {
		t.Fatal(err)
	}
	var round tasks.Task
	if err = json.Unmarshal(raw, &round); err != nil || len(round.Workflow) != 4 {
		t.Fatal(err)
	}
	checks, err := s.tasks.Checks(task.ID, "true")
	if err != nil {
		t.Fatal(err)
	}
	if checks.Ready {
		t.Fatal("completion summary became passing check evidence")
	}
	if len(round.Workflow) != 4 || round.CodexPermission != "" || round.PermissionRevision != "" {
		t.Fatal("reassignment retained unrelated vendor settings")
	}
}

func TestTaskLaunchRereviewRejectsDriftAndLiveOrUnknownSessions(t *testing.T) {
	for _, kind := range []string{"policy", "head", "base", "branch", "task", "session", "unreachable", "expiry", "cancelled", "identity"} {
		t.Run(kind, func(t *testing.T) {
			s, task, config := existingReviewTask(t)
			review, err := s.ReviewTaskLaunch(taskChoice(task))
			if err != nil {
				t.Fatal(err)
			}
			git := func(dir string, args ...string) {
				t.Helper()
				out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatalf("git: %s %v", out, err)
				}
			}
			switch kind {
			case "policy":
				*config = "new-host-policy"
			case "identity":
				backup := task.Worktree + "-original"
				if err := os.Rename(task.Worktree, backup); err != nil {
					t.Fatal(err)
				}
				git(task.Repo, "clone", "--quiet", task.Repo, task.Worktree)
				git(task.Worktree, "checkout", "-b", task.Branch, task.BaseCommit)
			case "head":
				git(task.Worktree, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-qm", "new task work")
			case "base":
				git(task.Repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-qm", "new base")
			case "branch":
				git(task.Worktree, "switch", "-c", "unexpected-branch")
			case "task":
				other := task
				other.Model = "different"
				if _, err := s.tasks.UpdateLaunch(task.ID, tasks.LaunchRevision(task), other); err != nil {
					t.Fatal(err)
				}
			case "session":
				s.liveSessions = func() []attention.Item { return []attention.Item{{Project: task.Worktree}} }
			case "unreachable":
				s.taskIdle = func(string) error { return errors.New("tmux unavailable") }
			case "expiry":
				s.planNow = func() time.Time { return review.Expires.Add(time.Second) }
			case "cancelled":
				s.CancelPlanReview(review.Token)
			}
			if _, err := s.ConfirmTaskLaunch(review.Token); err == nil {
				t.Fatal("accepted stale review", kind)
			}
		})
	}
}

func TestIssueCountsUniqueScopedCurrentAttempts(t *testing.T) {
	now := time.Now()
	task := func(id, url string, state tasks.State, age int) tasks.Task {
		return tasks.Task{ID: id, IssueURL: url, Repo: "/repo", Worktree: "/work/" + id, State: state, Created: now.Add(time.Duration(age) * time.Second)}
	}
	all := []tasks.Task{task("old", "https://example/1", tasks.Merged, -10), task("new", "HTTPS://EXAMPLE/1/", tasks.Active, -2), task("old2", "https://example/2", tasks.Merged, -10), task("discard", "https://example/2", tasks.Discarded, -1), task("integrated", "https://example/3", tasks.Merged, -3)}
	live := []attention.Item{{Project: "/work/new/nested", Status: attention.Status{State: attention.Permission}}}
	items := []board.Item{{ID: "old-queue", IssueURL: "https://example/1", Repo: "/repo", TaskID: "old", State: board.Done}, {ID: "queued", IssueURL: "https://example/4", Repo: "/repo", State: board.Queued, Created: now}, {ID: "retry", IssueURL: "https://example/2", Repo: "/repo", State: board.Queued, Created: now}}
	c := countIssueWork("/repo", all, items, live)
	if c.Total != 4 || c.Input != 1 || c.Integrated != 1 || c.Queued != 2 || c.Running != 0 {
		t.Fatalf("incorrect unique counts %+v", c)
	}
	pending := countIssueWork("/repo", all, nil, []attention.Item{{Project: "/work/new", Status: attention.Status{State: attention.Pending}}})
	if pending.Running != 1 || pending.Review != 0 {
		t.Fatal("starting agent mislabeled ready for review", pending)
	}
	if c := countIssueWork("/unrelated", all, items, live); c.Total != 0 {
		t.Fatal("scope leaked", c)
	}
	c = countIssueWork("/repo", all, nil, live)
	if c.Total != 2 || c.Integrated != 1 {
		t.Fatal("historical merged attempt reappeared after discard", c)
	}
	s, _, _, _ := issueReviewFixture(t)
	s.liveSessions = func() []attention.Item { return nil }
	path := filepath.Join(t.TempDir(), "queue.json")
	s.boards.engine = board.New(path, board.Deps{})
	raw, _ := json.Marshal(board.Board{Items: []board.Item{{ID: "missing-task-item", State: board.Running, Prompt: "fixture", Repo: "/repo", Agent: "codex", IssueURL: "https://example/9", TaskID: "missing"}}})
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.WorkCounts("/repo"); err == nil || !strings.Contains(err.Error(), "unavailable task") {
		t.Fatal("missing task did not fail", err)
	}
}

func reasoningCache(t *testing.T, model, effort string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	raw, _ := json.Marshal(map[string]any{"models": []any{map[string]any{"slug": model, "supported_reasoning_levels": []any{map[string]string{"effort": effort, "description": "Fixture reasoning"}}}}})
	path := filepath.Join(home, "models_cache.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestReviewedReasoningRejectsCatalogDriftAndUnsupportedProvider(t *testing.T) {
	s, p, _, _ := issueReviewFixture(t)
	cache := reasoningCache(t, p.Model, "high")
	p.CodexReasoning = "high"
	review, err := s.ReviewPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	if review.Plan.CodexReasoning != "high" {
		t.Fatal("reasoning absent from review")
	}
	if err := os.WriteFile(cache, []byte(`{"models":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.QueuePlan(review.Token); err == nil {
		t.Fatal("changed catalog accepted at confirmation")
	}
	p.Agent = "claude"
	p.CodexPermission = ""
	if _, err := s.ReviewPlan(p); err == nil {
		t.Fatal("cross-provider reasoning accepted")
	}
	s, task, _ := existingReviewTask(t)
	reasoningCache(t, task.Model, "high")
	choice := taskChoice(task)
	choice.CodexReasoning = "high"
	review, err = s.ReviewTaskLaunch(choice)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := s.ConfirmTaskLaunch(review.Token)
	if err != nil {
		t.Fatal(err)
	}
	if updated.CodexReasoning != "high" || updated.Workflow[len(updated.Workflow)-1].Launch.CodexReasoning != "high" {
		t.Fatal("task/history lost reasoning")
	}
}

func TestTaskLaunchGitInspectionIgnoresInheritedGitTarget(t *testing.T) {
	s, task, _ := existingReviewTask(t)
	t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "unrelated.git"))
	t.Setenv("GIT_WORK_TREE", t.TempDir())
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "alias.rev-parse")
	t.Setenv("GIT_CONFIG_VALUE_0", "!false")
	review, err := s.ReviewTaskLaunch(taskChoice(task))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.tasks.RecordWorkflow(task.ID, "guidance", "new note while launch review is pending"); err != nil {
		t.Fatal(err)
	}
	updated, err := s.ConfirmTaskLaunch(review.Token)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Workflow) != 2 || updated.Workflow[0].Text != "new note while launch review is pending" {
		t.Fatal("review overwrote concurrent guidance", updated.Workflow)
	}
}
