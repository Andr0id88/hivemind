package prefs

import (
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
	if len(p.All()) != 0 {
		t.Errorf("broken file read as %v", p.All())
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
