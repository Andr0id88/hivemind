package services

import (
	"os"
	"path/filepath"
	"testing"
)

// No image on the clipboard: its text comes back with the answer, so the
// window pastes it without reading the clipboard itself.
func TestFromClipboardGivesTheText(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\ncase \"$*\" in *TARGETS*) printf 'TARGETS\\nUTF8_STRING\\n';; *UTF8_STRING*-o*) printf 'copied in tmux';; *) exit 1;; esac\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	s := &PasteService{dir: t.TempDir()}
	got, err := s.FromClipboard()
	if err != nil || got.Path != "" || got.Text != "copied in tmux" || !got.Read {
		t.Errorf("FromClipboard = %+v, %v", got, err)
	}
	// No tool to read it with: the window reads it itself.
	t.Setenv("PATH", t.TempDir())
	if got, err := s.FromClipboard(); err != nil || got.Read {
		t.Errorf("without a tool = %+v, %v", got, err)
	}
}
