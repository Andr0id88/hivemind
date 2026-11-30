package workspace

import (
	"testing"
	"time"
)

// A handover closes its partner's pane; it must never close another one.
func TestKillPaneOnlyClosesThePaneRunningTheExpectedCommand(t *testing.T) {
	w := testWS(t)
	if err := w.Ensure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	pane, err := w.RunID(Place{Where: Window, Command: "sleep 300"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	has := func(id string) bool {
		panes, _ := w.Panes()
		for _, p := range panes {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	if err := w.KillPane(pane, "codex"); err == nil || !has(pane) {
		t.Fatalf("killed a pane running something else: err=%v", err)
	}
	if err := w.KillPane("%999", "sleep"); err == nil {
		t.Fatal("no error for a pane that does not exist")
	}
	if err := w.KillPane(pane, "sleep"); err != nil || has(pane) {
		t.Fatalf("matching pane not closed: err=%v", err)
	}
}
