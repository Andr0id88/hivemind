package workspace

import (
	"strings"
	"testing"
)

func TestWindowNameValidation(t *testing.T) {
	for _, name := range []string{"", "   ", "line\nbreak", "escape\x1b", strings.Repeat("a", 81)} {
		if _, err := WindowName(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if got, err := WindowName("  prosjekt · codex  "); err != nil || got != "prosjekt · codex" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestRenameWindowTargetsIDWithDuplicateNames(t *testing.T) {
	w := testWS(t)
	if err := w.run("new-session", "-d", "-s", w.Session, "-n", "same", "sleep 60"); err != nil {
		t.Fatal(err)
	}
	id, err := w.RunID(Place{Where: Window, Name: "same", Command: "sleep 60"})
	if err != nil {
		t.Fatal(err)
	}
	if err := w.RenameWindow(id, "renamed #{window_name}"); err != nil {
		t.Fatal(err)
	}
	panes, err := w.Panes()
	if err != nil {
		t.Fatal(err)
	}
	if len(panes) != 2 {
		t.Fatalf("renaming changed pane count: %d", len(panes))
	}
	for _, pane := range panes {
		want := "same"
		if pane.ID == id {
			want = "renamed #{window_name}"
		}
		if pane.WindowName != want {
			t.Fatalf("%s: %q, want %q", pane.ID, pane.WindowName, want)
		}
	}
	if err := w.RenameWindow("same", "wrong"); err == nil {
		t.Fatal("accepted a name as target")
	}
	if err := w.RenameWindow("%999999", "wrong"); err == nil {
		t.Fatal("accepted missing pane")
	}
}
