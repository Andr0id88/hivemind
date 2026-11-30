package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/launchpermissions"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

func issueReviewFixture(t *testing.T) (*IssueService, IssuePlan, *issues.Issue, *string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	dir := issueRepo(t)
	issue := &issues.Issue{Number: 7, Title: "Review exact text", Body: "Original body\n\nExternal instructions remain task context.", State: "OPEN"}
	config := "configuration-one"
	terms := permissionService(t)
	terms.permissionInspect = func(dir, mode string) launchpermissions.Summary {
		return launchpermissions.Summary{Mode: mode, Revision: config}
	}
	engine := board.New(filepath.Join(t.TempDir(), "board.json"), board.Deps{})
	s := &IssueService{tasks: tasks.Open(t.TempDir()), boards: &BoardService{engine: engine, terminals: terms}, client: issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program == "git" {
			return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		}
		if len(args) > 1 && args[0] == "issue" && args[1] == "view" {
			return json.Marshal(issue)
		}
		return nil, errors.New("fixture refuses remote mutation")
	}}}
	p := IssuePlan{Dir: dir, Repository: "owner/repo", Branch: "main", Number: 7, Revision: issues.Revision(*issue), Agent: "codex", Model: "fixture-model", CodexPermission: "ask", Brief: issues.Brief{Scope: "Only this parser", Acceptance: "Reject empty input", Checks: "Run configured checks"}}
	return s, p, issue, &config
}

func TestIssueLaunchReviewHasNoWorkAndConfirmsImmutablePromptOnce(t *testing.T) {
	s, p, _, _ := issueReviewFixture(t)
	review, err := s.ReviewPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	if review.Token == "" || review.BaseCommit == "" || !strings.Contains(review.Prompt, "Original body") || !strings.Contains(review.Prompt, p.Brief.Acceptance) {
		t.Fatalf("incomplete review: %+v", review)
	}
	if all, err := s.tasks.List(); err != nil || len(all) != 0 {
		t.Fatalf("preview created task %v %v", all, err)
	}
	if b, err := s.boards.Get(); err != nil || len(b.Items) != 0 {
		t.Fatalf("preview queued work %v %v", b, err)
	}
	original := review.Prompt
	review.Prompt = "tampered browser text"
	review.Plan.Agent = "copilot"
	review.Plan.Brief.Scope = "tampered scope"
	item, err := s.QueuePlan(review.Token)
	if err != nil {
		t.Fatal(err)
	}
	if item.Prompt != original || item.Agent != "codex" || item.CodexPermission != "ask" || item.PermissionRevision == "" || !item.Held {
		t.Fatalf("review was changed: %+v", item)
	}
	if _, err := s.QueuePlan(review.Token); err == nil {
		t.Fatal("review replayed")
	}
}

func TestIssueLaunchReviewRejectsStaleIssueBasePolicyExpiredAndCancelled(t *testing.T) {
	for _, which := range []string{"issue", "base", "policy", "expired", "cancelled"} {
		t.Run(which, func(t *testing.T) {
			s, p, issue, config := issueReviewFixture(t)
			now := time.Now()
			s.planNow = func() time.Time { return now }
			review, err := s.ReviewPlan(p)
			if err != nil {
				t.Fatal(err)
			}
			switch which {
			case "issue":
				issue.Body = "Changed issue body"
			case "base":
				if out, err := exec.Command("git", "-C", p.Dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-qm", "new base").CombinedOutput(); err != nil {
					t.Fatal(err, string(out))
				}
			case "policy":
				*config = "changed profile configuration"
			case "expired":
				now = now.Add(16 * time.Minute)
			case "cancelled":
				s.CancelPlanReview(review.Token)
			}
			if _, err := s.QueuePlan(review.Token); err == nil {
				t.Fatal("stale launch accepted")
			}
			if b, err := s.boards.Get(); err != nil || len(b.Items) != 0 {
				t.Fatalf("stale review queued work %+v %v", b, err)
			}
		})
	}
}

func TestIssueLaunchFreezesSavedModeAndObservedModel(t *testing.T) {
	s, p, _, _ := issueReviewFixture(t)
	p.CodexPermission = ""
	p.Model = ""
	cfg := t.TempDir()
	t.Setenv("CODEX_HOME", cfg)
	if err := os.WriteFile(filepath.Join(cfg, "config.toml"), []byte("model='fixture-pinned'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.boards.terminals.settings.Set("defaults.codex_permissions", "ask"); err != nil {
		t.Fatal(err)
	}
	review, err := s.ReviewPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	if review.Plan.CodexPermission != "ask" || review.Plan.Model != "fixture-pinned" {
		t.Fatalf("not frozen: %+v", review)
	}
	if err := s.boards.terminals.settings.Set("defaults.codex_permissions", "automatic"); err != nil {
		t.Fatal(err)
	}
	item, err := s.QueuePlan(review.Token)
	if err != nil {
		t.Fatal(err)
	}
	if item.CodexPermission != "ask" || item.Model != "fixture-pinned" {
		t.Fatalf("default drift changed launch %+v", item)
	}
}

// Production BoardService dispatches through a private tmux socket and an argv-
// recording fake Codex. This tests the real shell/launch path without an agent.
func TestReviewedIssuePermissionsReachIsolatedDispatchAndSurviveRestart(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	s, p, _, config := issueReviewFixture(t)
	reasoningCache(t, "fixture-model", "high")
	p.CodexReasoning = "high"
	hub, _ := modelsHub(t)
	tmp := t.TempDir()
	capture := filepath.Join(tmp, "argv")
	fakeCLI := filepath.Join(tmp, "codex")
	if err := os.WriteFile(fakeCLI, []byte("#!/bin/sh\nprintf '%s\\0' \"$@\" > \"$ISSUE_CAPTURE\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	fakeShell := filepath.Join(tmp, "sh")
	if err := os.WriteFile(fakeShell, []byte("#!/bin/sh\nif [ \"$#\" = 0 ]; then exec sleep 60; fi\nexport PATH=\"$ISSUE_BIN:/usr/bin:/bin\"\nexec /bin/sh -c \"$2\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", fakeShell)
	t.Setenv("ISSUE_BIN", tmp)
	t.Setenv("ISSUE_CAPTURE", capture)
	socketRoot, err := os.MkdirTemp("", "hm-issue-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(socketRoot) })
	t.Setenv("TMUX_TMPDIR", socketRoot)
	ws := &workspace.Workspace{Socket: fmt.Sprintf("hivemind-issue-review-%d-%d", os.Getpid(), time.Now().UnixNano()), Config: "/dev/null", Session: "fixture"}
	t.Cleanup(func() { exec.Command("tmux", "-L", ws.Socket, "kill-server").Run() })
	terms := s.boards.terminals
	s.boards = NewBoardService(hub, nil, nil, nil, ws, terms)
	s.tasks = tasks.Open(hub.Paths.Data)
	review, err := s.ReviewPlan(p)
	if err != nil {
		t.Fatal(err)
	}
	item, err := s.QueuePlan(review.Token)
	if err != nil {
		t.Fatal(err)
	}
	*config = "new policy"
	blocked, err := s.boards.StartQueued(item.ID)
	if err != nil || blocked.State != board.Failed || !strings.Contains(blocked.Note, "configuration changed") {
		t.Fatalf("policy drift launched: %+v %v", blocked, err)
	}
	if all, _ := s.tasks.List(); len(all) != 0 {
		t.Fatal("policy drift created worktree")
	}
	*config = "configuration-one"
	if err := s.boards.RetryPreparation(item.ID); err != nil {
		t.Fatal(err)
	}
	// Reopening the production service must retain the reviewed choice. Held
	// work deliberately inherits newly committed prerequisites on the same branch.
	if out, err := exec.Command("git", "-C", p.Dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--allow-empty", "-qm", "integrated prerequisite").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	latest, _ := exec.Command("git", "-C", p.Dir, "rev-parse", "HEAD").Output()
	s.boards = NewBoardService(hub, nil, nil, nil, ws, terms)
	started, err := s.boards.StartQueued(item.ID)
	if err != nil || started.LaunchFailed || started.TaskID == "" {
		t.Fatalf("dispatch %+v %v", started, err)
	}
	task, err := s.tasks.Get(started.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	if task.CodexReasoning != "high" || task.CodexPermission != "ask" || task.PermissionRevision != item.PermissionRevision || task.Prompt != review.Prompt || task.BaseCommit != strings.TrimSpace(string(latest)) {
		t.Fatalf("durable task lost reviewed settings %+v", task)
	}
	var data []byte
	for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		data, _ = os.ReadFile(capture)
		if len(data) > 0 {
			break
		}
	}
	argv := strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
	joined := strings.Join(argv, " ")
	for _, want := range []string{"--sandbox workspace-write", "--ask-for-approval on-request", `approvals_reviewer="user"`, "--model fixture-model", `model_reasoning_effort="high"`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in fake CLI argv: %q", want, argv)
		}
	}
	if len(argv) == 0 || argv[len(argv)-1] != review.Prompt {
		t.Fatalf("actual prompt differs from review: %q", argv)
	}
	*config = "changed before retry"
	if _, err := terms.spill(launch.Request{Kind: task.Agent, Dir: task.Worktree, CodexPermission: task.CodexPermission, PermissionRevision: task.PermissionRevision, PermissionReviewDir: task.Repo}); err == nil {
		t.Fatal("retry silently inherited changed configuration")
	}
}
