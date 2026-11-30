package services

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

func TestArchiveTaskServiceGuardsStoppedAndPreservesRealFiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	issue, task, _ := existingReviewTask(t)
	recovery, ws := recoveryFixture(t)
	inbox := &InboxService{looked: true}
	svc := &TaskService{store: issue.tasks, inbox: inbox, terms: recovery.t, reviewIdle: func(string) error { return nil }}
	inbox.items = []attention.Item{{Agent: task.Agent, Project: task.Worktree, Status: attention.Status{State: attention.Working}}}
	if _, err := svc.SetArchived(task.ID, true); err == nil {
		t.Fatal("active session archived")
	}
	inbox.items = nil
	svc.reviewIdle = func(string) error { return errors.New("review status unknown") }
	if _, err := svc.SetArchived(task.ID, true); err == nil {
		t.Fatal("unknown review archived")
	}
	svc.reviewIdle = func(string) error { return nil }
	originalSocket := ws.Socket
	ws.Socket = "bad/socket"
	if _, err := svc.SetArchived(task.ID, true); err == nil {
		t.Fatal("unavailable pane read archived")
	}
	ws.Socket = originalSocket
	if err := ws.Ensure(task.Worktree); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetArchived(task.ID, true); err == nil {
		t.Fatal("live worktree pane archived")
	}
	// Close only this test's dedicated server; no user's sessions are inspected.
	if err := exec.Command("tmux", "-L", ws.Socket, "kill-server").Run(); err != nil {
		t.Fatal(err)
	}
	if err := ws.Ensure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	archived, err := svc.SetArchived(task.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if archived.State != tasks.Archived {
		t.Fatal(archived.State)
	}
	if _, err := os.Stat(task.Worktree); err != nil {
		t.Fatal("worktree removed", err)
	}
	inbox.items = []attention.Item{{Agent: task.Agent, Project: task.Worktree, Status: attention.Status{State: attention.Working}}}
	restored, err := svc.SetArchived(task.ID, false)
	if err != nil || restored.State != tasks.Active {
		t.Fatalf("restore %+v %v", restored, err)
	}
	panes, err := ws.PanesChecked()
	if err != nil || len(panes) != 1 {
		t.Fatalf("restore launched terminals: %+v %v", panes, err)
	}
}
