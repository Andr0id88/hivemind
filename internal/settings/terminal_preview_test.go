package settings

import "testing"

func TestTerminalPreviewPreferencePersists(t *testing.T) {
	s, path, config := store(t, "")
	if got := s.String("terminal.preview_mode"); got != "whole" {
		t.Fatalf("default %q", got)
	}
	for _, mode := range []string{"whole", "readable"} {
		if err := s.Set("terminal.preview_mode", mode); err != nil {
			t.Fatal(err)
		}
		if got := New(path, config).String("terminal.preview_mode"); got != mode {
			t.Fatalf("reopened %q, want %q", got, mode)
		}
	}
	if err := s.Set("terminal.preview_mode", "unknown"); err == nil {
		t.Fatal("accepted unknown preview mode")
	}
	pinned, _, _ := store(t, "[terminal]\npreview_mode = \"whole\"\n")
	if pinned.String("terminal.preview_mode") != "whole" || pinned.State().Values["terminal.preview_mode"].Source != "toml" {
		t.Fatal("config default was not respected")
	}
}
