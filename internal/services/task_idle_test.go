package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/attention"
)

func TestStoppedTaskRejectsPhysicalPaneThroughWorktreeAlias(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	root := t.TempDir()
	physical := filepath.Join(root, "physical")
	nested := filepath.Join(physical, "nested")
	alias := filepath.Join(root, "alias")
	sibling := filepath.Join(root, "physical-sibling")
	for _, dir := range []string{nested, sibling} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(physical, alias); err != nil {
		t.Fatal(err)
	}
	recovery, workspace := recoveryFixture(t)
	if err := workspace.Ensure(nested); err != nil {
		t.Fatal(err)
	}
	panes, err := workspace.PanesChecked()
	if err != nil || len(panes) != 1 || panes[0].Dir != nested {
		t.Fatalf("isolated live pane: %+v %v", panes, err)
	}
	inbox := &InboxService{looked: true}
	for _, dir := range []string{physical, alias, filepath.Join(alias, "nested")} {
		if err := stoppedTaskWorktree(recovery.t, inbox, dir); err == nil || !strings.Contains(err.Error(), "terminal remains") {
			t.Fatalf("live alias %s accepted: %v", dir, err)
		}
	}
	if err := stoppedTaskWorktree(recovery.t, inbox, sibling); err != nil {
		t.Fatalf("unrelated sibling blocked: %v", err)
	}
}

func TestStoppedTaskResolvesSessionAliasesAndRefusesUnknownIdentity(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	root := t.TempDir()
	worktree := filepath.Join(root, "worktree")
	alias := filepath.Join(root, "alias")
	if err := os.MkdirAll(worktree, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(worktree, alias); err != nil {
		t.Fatal(err)
	}
	recovery, _ := recoveryFixture(t)
	// No tmux server is needed: cached agent observations must also be resolved.
	inbox := &InboxService{looked: true, items: []attention.Item{{Project: alias}}}
	if err := stoppedTaskWorktree(recovery.t, inbox, worktree); err == nil || !strings.Contains(err.Error(), "session remains") {
		t.Fatalf("aliased session accepted: %v", err)
	}
	missing := filepath.Join(root, "missing")
	dangling := filepath.Join(root, "dangling")
	if err := os.Symlink(missing, dangling); err != nil {
		t.Fatal(err)
	}
	regular := filepath.Join(root, "file")
	if err := os.WriteFile(regular, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{missing, dangling, regular, "", "relative"} {
		inbox.items = []attention.Item{{Project: dir}}
		if err := stoppedTaskWorktree(recovery.t, inbox, worktree); err == nil || !strings.Contains(err.Error(), "cannot verify terminal directory identity") {
			t.Fatalf("unreadable session identity %q accepted: %v", dir, err)
		}
		inbox.items = nil
		if err := stoppedTaskWorktree(recovery.t, inbox, dir); err == nil || !strings.Contains(err.Error(), "cannot verify task worktree identity") {
			t.Fatalf("unreadable task identity %q accepted: %v", dir, err)
		}
	}
	if err := stoppedTaskWorktree(recovery.t, inbox, worktree); err != nil {
		t.Fatalf("known stopped worktree rejected: %v", err)
	}
}
