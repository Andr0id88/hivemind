package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/preview"
)

func TestPreviewFolderUsesValidatedPublishedSourceAndSeparateArguments(t *testing.T) {
	root := t.TempDir()
	sourceDir := filepath.Join(root, "design ; literal $(name)")
	if err := os.Mkdir(sourceDir, 0700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(sourceDir, "notes.md")
	if err := os.WriteFile(source, []byte("# Saved report"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &PreviewService{dir: t.TempDir()}
	set, err := preview.PublishSet(s.dir, []string{source}, "Report", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	result := filepath.Join(root, "args")
	t.Setenv("PATH", bin)
	t.Setenv("PREVIEW_OPEN_ARGS", result)
	opener := filepath.Join(bin, "xdg-open")
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nprintf '%s\\n' \"$#\" \"$1\" > \"$PREVIEW_OPEN_ARGS\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, index := range []int{-1, 1} {
		if err := s.OpenFolder(set.ID, index); err == nil {
			t.Fatalf("accepted index %d", index)
		}
	}
	if err := s.OpenFolder("../../outside", 0); err == nil {
		t.Fatal("accepted invalid set")
	}
	if _, err := os.Stat(result); !os.IsNotExist(err) {
		t.Fatal("invalid request invoked opener")
	}
	if err := s.OpenFolder(set.ID, 0); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(result)
	if err != nil || string(args) != "1\n"+sourceDir+"\n" {
		t.Fatalf("arguments %q: %v", args, err)
	}
	// Source deletion does not invalidate the immutable snapshot or its folder.
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenFolder(set.ID, 0); err != nil {
		t.Fatal(err)
	}
	if html, err := s.Doc(set.ID, 0); err != nil || !strings.Contains(html, "Saved report") {
		t.Fatalf("saved document lost: %q %v", html, err)
	}
	if err := os.WriteFile(opener, []byte("#!/bin/sh\nexit 7\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenFolder(set.ID, 0); err == nil || !strings.Contains(err.Error(), "could not open") {
		t.Fatalf("launcher failure hidden: %v", err)
	}
	if err := os.Remove(sourceDir); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenFolder(set.ID, 0); err == nil || !strings.Contains(err.Error(), "source folder is unavailable") {
		t.Fatalf("missing folder accepted: %v", err)
	}
}
