package settings

import "testing"

func TestSteadyCursorDoesNotRequireDisablingArtwork(t *testing.T) {
	s, path, config := store(t, "")
	const key = "terminal.cursor_blink"
	if !s.Bool(key) {
		t.Fatal("existing terminals should still default to a blinking cursor")
	}
	if err := s.Set(key, false); err != nil {
		t.Fatal(err)
	}
	reopened := New(path, config)
	if reopened.Bool(key) || reopened.String("ui.reduce_motion") != "follow-os" {
		t.Fatal("cursor choice should persist independently of motion")
	}
}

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
