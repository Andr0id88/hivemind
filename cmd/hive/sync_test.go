package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncCLIReportsInvalidConfiguration(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(d, "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(d, "data"))
	var out, stderr bytes.Buffer
	if code := run([]string{"sync", "--json"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), `"updated": 0`) {
		t.Fatalf("code=%d out=%s err=%s", code, out.String(), stderr.String())
	}
	p := filepath.Join(d, "config", "hivemind", "knowledge-sync.json")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("invalid"), 0o600)
	out.Reset()
	stderr.Reset()
	if code := run([]string{"sync", "--json"}, &out, &stderr); code != 1 || !strings.Contains(out.String(), "invalid character") {
		t.Fatalf("code=%d out=%s err=%s", code, out.String(), stderr.String())
	}
}
