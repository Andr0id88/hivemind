package services

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/term"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

func editorFixture(t *testing.T) (*TerminalService, string, string, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	conf := filepath.Join(dir, "config", "hivemind")
	for _, path := range []string{bin, conf} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("XDG_CONFIG_HOME", filepath.Dir(conf))
	t.Setenv("NVIM", "")
	log := filepath.Join(dir, "editor-argv")
	t.Setenv("EDITOR_TEST_LOG", log)
	if err := os.WriteFile(filepath.Join(bin, "nvim"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$EDITOR_TEST_LOG\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "a ' file.go")
	os.WriteFile(file, []byte("package example"), 0600)
	s := NewTerminalService(&workspace.Workspace{Socket: "unused-editor-fixture"})
	t.Cleanup(func() { s.ServiceShutdown() })
	return s, file, log, filepath.Join(conf, "config.toml")
}

func readEditorArgs(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if b, e := os.ReadFile(path); e == nil && len(b) > 0 {
			return string(b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("fake editor did not receive arguments")
	return ""
}

func TestOpenFileStartsFakeEditorAndKeepsLiteralPath(t *testing.T) {
	s, file, log, _ := editorFixture(t)
	r, err := s.OpenFile(file, 17, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Terminal == nil || r.Reused || r.Terminal.Dir != filepath.Dir(file) {
		t.Fatalf("%+v", r)
	}
	if got := readEditorArgs(t, log); got != "+17\n--\n"+file+"\n" {
		t.Fatalf("args %q", got)
	}
}

func TestOpenFileReusesConfiguredSocketAndFallsBackWhenUnavailable(t *testing.T) {
	s, file, log, config := editorFixture(t)
	socket := filepath.Join(t.TempDir(), "nvim.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		c, e := listener.Accept()
		if e == nil {
			c.Close()
		}
	}()
	os.WriteFile(config, []byte("[editor]\nserver = '"+socket+"'\n"), 0600)
	r, err := s.OpenFile(file, 9, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !r.Reused || r.Terminal != nil {
		t.Fatalf("%+v", r)
	}
	want := "--server\n" + socket + "\n--remote-expr\nexecute('edit +9 ' . fnameescape('" + strings.ReplaceAll(file, "'", "''") + "'))\n"
	if got := readEditorArgs(t, log); got != want {
		t.Fatalf("args %q, want %q", got, want)
	}
	listener.Close()
	r, err = s.OpenFile(file, 3, "", "", "")
	if err != nil || r.Terminal == nil || r.Reused {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestOpenFileRejectsMissingFilesAndBrokenConfig(t *testing.T) {
	s, file, _, config := editorFixture(t)
	if _, err := s.OpenFile(file+"missing", 1, "", "", ""); err == nil {
		t.Fatal("missing file accepted")
	}
	os.WriteFile(config, []byte("broken = ["), 0600)
	if _, err := s.OpenFile(file, 1, "", "", ""); err == nil {
		t.Fatal("broken settings ignored")
	}
}

func TestOpenFileUsesOriginTerminalNvimSocket(t *testing.T) {
	s, file, log, _ := editorFixture(t)
	socket := filepath.Join(t.TempDir(), "origin.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		c, e := listener.Accept()
		if e == nil {
			c.Close()
		}
	}()
	t.Setenv("NVIM", socket)
	origin, err := s.mgr.Open(term.Spec{Title: "origin", Dir: filepath.Dir(file), Argv: []string{"/bin/sh", "-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NVIM", "")
	// Wait until the private child has finished its initial exec before reading
	// /proc; the new process can briefly be between executable images.
	deadline := time.Now().Add(time.Second)
	for s.editorServer("", origin.ID) != socket && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	result, err := s.OpenFile(file, 23, "", "", origin.ID)
	if err != nil || !result.Reused {
		t.Fatalf("%+v %v", result, err)
	}
	if got := readEditorArgs(t, log); !strings.Contains(got, "--server\n"+socket+"\n") || !strings.Contains(got, "edit +23 ") {
		t.Fatalf("%q", got)
	}
}

func TestOpenFileCustomCommandReceivesLiteralFileAndLine(t *testing.T) {
	s, file, log, config := editorFixture(t)
	if err := os.WriteFile(config, []byte("[editor]\ncommand = 'nvim --goto {file}:{line}'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := s.OpenFile(file, 7, "", "", "")
	if err != nil || result.Terminal == nil || result.Reused {
		t.Fatalf("%+v %v", result, err)
	}
	if got := readEditorArgs(t, log); got != "--goto\n"+file+":7\n" {
		t.Fatalf("%q", got)
	}
}
