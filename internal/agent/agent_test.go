package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestFindBinaryVersion(t *testing.T) {
	dir := t.TempDir()
	for name, out := range map[string]string{"good": "codex-cli 0.154.0", "odd": `{"type":"result"}`} {
		os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\necho '"+out+"'\n"), 0o755)
	}
	t.Setenv("PATH", dir)
	if _, v := FindBinary(context.Background(), "good"); v != "0.154.0" {
		t.Errorf("good = %q", v)
	}
	if p, v := FindBinary(context.Background(), "odd"); v != "" || p == "" {
		t.Errorf("odd = %q %q; want found, version unknown", p, v)
	}
}

func TestSplitSessionPath(t *testing.T) {
	for _, c := range []struct{ in, file, session string }{
		{"/d/opencode.db#ses_x", "/d/opencode.db", "ses_x"},
		{"/d/a#b.db#ses_y", "/d/a#b.db", "ses_y"},
		{"/d/log.jsonl", "/d/log.jsonl", ""},
		// A '#' in a directory name is part of a plain path, not a session.
		{"/d/notes#1/log.jsonl", "/d/notes#1/log.jsonl", ""},
	} {
		if f, s := SplitSessionPath(c.in); f != c.file || s != c.session {
			t.Errorf("SplitSessionPath(%q) = %q, %q; want %q, %q", c.in, f, s, c.file, c.session)
		}
	}
	if p := SessionPath("/d/opencode.db", "ses_x"); p != "/d/opencode.db#ses_x" {
		t.Errorf("SessionPath = %q", p)
	}
}

func TestStatFileStatsTheDatabase(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "opencode.db")
	os.WriteFile(db, []byte("12345"), 0o600)
	info, err := StatFile(SessionPath(db, "ses_x"))
	if err != nil || info.Size() != 5 {
		t.Fatalf("StatFile(virtual) = %v, %v; want the database", info, err)
	}
	// A real file whose name has a '#' is itself.
	odd := filepath.Join(dir, "a#b")
	os.WriteFile(odd, []byte("1"), 0o600)
	if info, err := StatFile(odd); err != nil || info.Size() != 1 {
		t.Errorf("StatFile(%q) = %v, %v", odd, info, err)
	}
	if _, err := StatFile(SessionPath(filepath.Join(dir, "gone.db"), "ses_x")); !os.IsNotExist(err) {
		t.Errorf("StatFile of a missing database: %v, want not-exist", err)
	}
}
