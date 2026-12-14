package workspace

import (
	"fmt"
	"net"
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

// tmux can leave the socket behind after the last session exits. Model
// that case even on tmux versions which unlink it on shutdown.
func TestPanesCheckedStaleSocket(t *testing.T) {
	w := testWS(t)
	socket := filepath.Join(os.Getenv("TMUX_TMPDIR"), fmt.Sprintf("tmux-%d", os.Getuid()), w.Socket)
	if err := os.MkdirAll(filepath.Dir(socket), 0700); err != nil {
		t.Fatal(err)
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	listener.SetUnlinkOnClose(false)
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	if panes, err := w.PanesChecked(); err != nil || len(panes) != 0 {
		t.Fatalf("stale socket blocked recovery: %v %v", panes, err)
	}
	if err := os.Remove(socket); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(socket, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.PanesChecked(); err == nil {
		t.Error("treated unexpected file as an absent server")
	}
}
