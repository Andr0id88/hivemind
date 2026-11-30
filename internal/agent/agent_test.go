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
