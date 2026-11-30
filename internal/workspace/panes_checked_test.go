package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPanesCheckedVerifiedMissingWorkspaceAndReadFailure(t *testing.T) {
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	base := t.TempDir()
	t.Setenv("TMUX_TMPDIR", base)
	w := &Workspace{Socket: "checked-absent", Session: "hivemind"}
	panes, err := w.PanesChecked()
	if err != nil || len(panes) != 0 {
		t.Fatalf("verified missing dedicated socket: %v %v", panes, err)
	}
	bin := t.TempDir()
	path := filepath.Join(bin, "tmux")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho 'permission denied reading server' >&2\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if _, err := w.PanesChecked(); err == nil {
		t.Fatal("unknown read failure reported no panes")
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho malformed\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PanesChecked(); err == nil {
		t.Fatal("malformed pane listing reported no panes")
	}
}
