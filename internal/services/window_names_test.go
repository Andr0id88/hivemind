package services

import (
	"github.com/Andr0id88/hivemind/internal/recovery"
	"os/exec"
	"testing"
	"time"
)

func TestWindowNamesSurviveLaunchRenameAndRecovery(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	if err := w.Ensure(dir); err != nil {
		t.Fatal(err)
	}
	s.t.wsTab.fresh = time.Now()
	first, err := s.t.placeIDShell(OpenRequest{Kind: "shell", Dir: dir, Name: "project · shell"}, "window", "", "/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	panes, _ := w.Panes()
	if len(panes) != 1 || panes[0].WindowName != "project · shell" {
		t.Fatalf("first shell not named: %+v", panes)
	}
	second, err := s.t.placeIDShell(OpenRequest{Kind: "shell", Dir: dir, Name: "project · shell"}, "window", "", "/bin/sh")
	if err != nil || first == second {
		t.Fatalf("duplicate launch: %s %s %v", first, second, err)
	}
	if err = s.t.RenameWindow(first, "Custom #{window_name}"); err != nil {
		t.Fatal(err)
	}
	s.decided = true
	capture(t, s)
	snap, _, err := recovery.Read(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 2 {
		t.Fatalf("%+v", snap)
	}
	if err = exec.Command("tmux", "-L", w.Socket, "kill-server").Run(); err != nil {
		t.Fatal(err)
	}
	next := newRecoveryService(s.path, s.t, nil)
	state := next.State()
	ids := []string{}
	for _, item := range state.Items {
		ids = append(ids, item.ID)
	}
	if _, err = next.Resume(ids, state.Revision); err != nil {
		t.Fatal(err)
	}
	panes, err = w.Panes()
	if err != nil || len(panes) != 2 {
		t.Fatalf("restored %+v %v", panes, err)
	}
	names := map[string]bool{}
	for _, pane := range panes {
		names[pane.WindowName] = true
	}
	if !names["Custom #{window_name}"] || !names["project · shell"] {
		t.Fatalf("lost names: %v", names)
	}
}
