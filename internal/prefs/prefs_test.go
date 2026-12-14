package prefs

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestSetGetSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	p := Open(path)
	if err := p.Set("theme", "one-dark"); err != nil {
		t.Fatal(err)
	}
	if got := Open(path).All()["theme"]; got != "one-dark" {
		t.Errorf("theme after reopen = %q", got)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", st.Mode().Perm())
	}
}

func TestIndependentWritersKeepOtherPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	desktop, server := Open(path), Open(path)
	if err := desktop.Set("set.defaults.agent", `"codex"`); err != nil {
		t.Fatal(err)
	}
	// Switching views saves startup.last even without opening Settings.
	if err := server.Set("set.startup.last", `"sessions"`); err != nil {
		t.Fatal(err)
	}
	if got := Open(path).All()["set.defaults.agent"]; got != `"codex"` {
		t.Errorf("switching views lost the saved agent: %q", got)
	}
	if err := desktop.Delete("set.defaults.agent"); err != nil {
		t.Fatal(err)
	}
	if got := Open(path).All()["set.startup.last"]; got != `"sessions"` {
		t.Errorf("resetting the agent lost the saved view: %q", got)
	}
	if err := desktop.Delete("set.startup.last"); err != nil {
		t.Fatal(err)
	}
	if got := Open(path).All(); len(got) != 0 {
		t.Fatalf("reset left preferences behind: %v", got)
	}
}

func TestConcurrentSavesAcrossHandles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	const writers = 8
	start := make(chan struct{})
	done := make(chan error)
	for i := range writers {
		p := Open(path)
		go func() {
			<-start
			done <- p.Set(fmt.Sprintf("choice.%d", i), "saved")
		}()
	}
	close(start)
	for range writers {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if got := Open(path).All(); len(got) != writers {
		t.Errorf("concurrent saves lost preferences: %v", got)
	}
}

func TestFailedRereadDoesNotReplacePreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	p := Open(path)
	if err := p.Set("theme", "light"); err != nil {
		t.Fatal(err)
	}
	const broken = `{"theme":"dark"`
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("set.startup.last", `"sessions"`); err == nil {
		t.Error("save succeeded with unreadable preferences")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != broken {
		t.Errorf("unreadable preferences replaced: %q, %v", got, err)
	}
	if got := p.All(); len(got) != 1 || got["theme"] != "light" {
		t.Errorf("failed save changed memory: %v", got)
	}
}

func TestRejectsOddKeysAndValues(t *testing.T) {
	p := Open(filepath.Join(t.TempDir(), "prefs.json"))
	for _, k := range []string{"", "../x", "Theme", "a b"} {
		if err := p.Set(k, "x"); err == nil {
			t.Errorf("key %q accepted", k)
		}
	}
	if err := p.Set("theme", string(make([]byte, 300))); err == nil {
		t.Error("oversized value accepted")
	}
}

func TestBrokenFileIsEmptyNotFatal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	os.WriteFile(path, []byte("{not json"), 0o600)
	p := Open(path)
	if got := p.All(); got == nil || len(got) != 0 {
		t.Errorf("broken file should return an empty object, got %#v", got)
	}
	if err := p.Set("theme", "light"); err != nil {
		t.Fatal(err)
	}
	if Open(path).All()["theme"] != "light" {
		t.Error("set after a broken file did not stick")
	}
}

func TestFailedWriteKeepsMemoryAndDiskTheSame(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "prefs.json")
	p := Open(path)
	if err := p.Set("theme", "light"); err != nil {
		t.Fatal(err)
	}
	os.Chmod(filepath.Join(dir, "sub"), 0o500) // unwritable: the next write fails
	defer os.Chmod(filepath.Join(dir, "sub"), 0o700)
	if err := p.Set("theme", "one-dark"); err == nil {
		t.Skip("directory still writable (running as root?)")
	}
	if got := p.All()["theme"]; got != "light" {
		t.Errorf("after a failed write All() says %q; the file still says light", got)
	}
}

func TestUnderscoreKeyAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs.json")
	p := Open(path)
	if err := p.Set("set.terminal.font_size", "13"); err != nil {
		t.Fatalf("underscore key refused: %v", err)
	}
	p.Set("theme", "light")
	if err := p.Delete("set.terminal.font_size"); err != nil {
		t.Fatal(err)
	}
	all := Open(path).All()
	if _, ok := all["set.terminal.font_size"]; ok {
		t.Error("deleted key back after reopen")
	}
	if all["theme"] != "light" {
		t.Error("delete took another key with it")
	}
}

func TestFirstSavePreservesInvalidPreferences(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")
	const truncated = `{"set.bug_hunt.model":"\"local/coder\"","theme":`
	if err := os.WriteFile(path, []byte(truncated), 0600); err != nil {
		t.Fatal(err)
	}
	p := Open(path)
	if err := p.Set("set.startup.last", `"sessions"`); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("set.startup.last", `"overview"`); err != nil {
		t.Fatal(err)
	}
	copies, err := filepath.Glob(path + ".invalid-*")
	if err != nil || len(copies) != 1 {
		t.Fatalf("expected one recovery copy, got %v, %v", copies, err)
	}
	if got, err := os.ReadFile(copies[0]); err != nil || string(got) != truncated {
		t.Fatalf("original preferences lost: %q, %v", got, err)
	}
	if info, err := os.Stat(copies[0]); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("unsafe preference backup: %v, %v", info, err)
	}
	if got := Open(path).All()["set.startup.last"]; got != `"overview"` {
		t.Fatalf("new setting lost: %q", got)
	}
}
