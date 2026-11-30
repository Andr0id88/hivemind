package services

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/launchpermissions"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// Real isolated tmux, but a fake login shell only records arguments and sleeps.
// No provider binary, model, user's tmux server or configuration is touched.
func resumeTaskFixture(t *testing.T) (*IssueService, tasks.Task, string) {
	t.Helper()
	s, task, _ := existingReviewTask(t)
	recovery, _ := recoveryFixture(t)
	previous := s.boards.terminals
	s.boards.terminals = recovery.t
	recovery.t.permissionProbe = previous.permissionProbe
	recovery.t.permissionInspect = previous.permissionInspect
	inbox := &InboxService{looked: true}
	s.taskIdle = func(dir string) error { return stoppedTaskWorktree(recovery.t, inbox, dir) }
	s.liveSessions = func() []attention.Item { return nil }
	choice := taskChoice(task)
	choice.Agent = "claude"
	choice.CodexPermission = ""
	choice.Model = "saved-model"
	choice.Prompt = "Saved issue prompt"
	review, e := s.ReviewTaskLaunch(choice)
	if e != nil {
		t.Fatal(e)
	}
	task, e = s.ConfirmTaskLaunch(review.Token)
	if e != nil {
		t.Fatal(e)
	}
	capture := filepath.Join(t.TempDir(), "launch-arguments")
	fake := filepath.Join(t.TempDir(), "fake-login-shell")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> " + shell.Quote(capture) + "\nexec /bin/sleep 60\n"
	if e = os.WriteFile(fake, []byte(body), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("SHELL", fake)
	return s, task, capture
}
func readResumeArgs(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, e := os.ReadFile(path)
		if e == nil && len(b) > 0 {
			return string(b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("fake shell did not receive launch")
	return ""
}
func TestResumeIssueTaskUsesLatestSavedChoicesAndRejectsDuplicate(t *testing.T) {
	s, task, capture := resumeTaskFixture(t)
	// Simulate a Resume click waiting while another reviewed change completes.
	taskWorktreeMu.Lock()
	result := make(chan tasks.Task, 1)
	failure := make(chan error, 1)
	go func() { got, e := s.ResumeTask(task.ID); result <- got; failure <- e }()
	next := task
	next.Model = "updated-saved-model"
	next.Prompt = "Updated saved issue prompt"
	updated, e := s.tasks.UpdateLaunch(task.ID, tasks.LaunchRevision(task), next)
	taskWorktreeMu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	got := <-result
	if e = <-failure; e != nil {
		t.Fatal(e)
	}
	if got.Model != updated.Model || got.Prompt != updated.Prompt {
		t.Fatalf("stale launch choices: %+v", got)
	}
	args := readResumeArgs(t, capture)
	if !strings.Contains(args, "updated-saved-model") || !strings.Contains(args, "Updated saved issue prompt") || strings.Contains(args, "Saved issue prompt") {
		t.Fatalf("launch args=%s", args)
	}
	if _, e = s.ResumeTask(task.ID); e == nil {
		t.Fatal("duplicate task launch accepted before inbox update")
	}
	panes, e := s.boards.terminals.ws.PanesChecked()
	if e != nil {
		t.Fatal(e)
	}
	count := 0
	for _, pane := range panes {
		if pane.Dir == task.Worktree && !pane.Dead {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("launched %d task panes", count)
	}
}
func TestConcurrentResumeIssueTaskStartsExactlyOneAgent(t *testing.T) {
	s, task, capture := resumeTaskFixture(t)
	var wg sync.WaitGroup
	errors := make(chan error, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; _, e := s.ResumeTask(task.ID); errors <- e }()
	}
	close(start)
	wg.Wait()
	close(errors)
	successes := 0
	for e := range errors {
		if e == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("successful concurrent launches=%d", successes)
	}
	if n := strings.Count(readResumeArgs(t, capture), "Saved issue prompt"); n != 1 {
		t.Fatalf("fake agent starts=%d", n)
	}
}
func TestResumeIssueTaskRefusesStalePolicyWithoutCreatingWorkspace(t *testing.T) {
	s, task, _ := resumeTaskFixture(t)
	choice := taskChoice(task)
	choice.Agent = "codex"
	choice.CodexPermission = "ask"
	review, e := s.ReviewTaskLaunch(choice)
	if e != nil {
		t.Fatal(e)
	}
	task, e = s.ConfirmTaskLaunch(review.Token)
	if e != nil {
		t.Fatal(e)
	}
	previous := s.boards.terminals.permissionInspect
	s.boards.terminals.permissionInspect = func(dir, mode string) launchpermissions.Summary {
		v := previous(dir, mode)
		v.Revision = "changed-after-review"
		return v
	}
	if _, e = s.ResumeTask(task.ID); e == nil || !strings.Contains(e.Error(), "configuration changed") {
		t.Fatalf("stale policy=%v", e)
	}
	if s.boards.terminals.ws.Running() {
		t.Fatal("invalid policy created workspace")
	}
}

func TestResumeIssueTaskRefusesUnknownSessionsAndChangedBranch(t *testing.T) {
	for _, which := range []string{"sessions", "branch"} {
		t.Run(which, func(t *testing.T) {
			s, task, _ := resumeTaskFixture(t)
			if which == "sessions" {
				s.taskIdle = func(string) error { return errors.New("terminal inventory unavailable") }
			} else {
				if out, e := exec.Command("git", "-C", task.Worktree, "checkout", "--detach", "-q").CombinedOutput(); e != nil {
					t.Fatal(e, string(out))
				}
			}
			if _, e := s.ResumeTask(task.ID); e == nil {
				t.Fatalf("%s failure accepted", which)
			}
			if s.boards.terminals.ws.Running() {
				t.Fatal("failed guard created workspace")
			}
		})
	}
}
func TestResumeTaskKeepsOrdinaryTaskLaunchSeparate(t *testing.T) {
	s, issue, _ := resumeTaskFixture(t)
	ordinary, e := s.tasks.Start(issue.Repo, "claude", "ordinary task", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ResumeTask(ordinary.ID); e == nil || !strings.Contains(e.Error(), "issue-linked") {
		t.Fatalf("ordinary task entered issue retry: %v", e)
	}
}
