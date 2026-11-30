package diffscan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestScanDoesNotExecuteGitFiltersOrFollowSpecialFiles(t *testing.T) {
	d, base := history(t)
	marker := filepath.Join(t.TempDir(), "executed")
	script := filepath.Join(t.TempDir(), "filter")
	os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0700)
	tip := commitFile(t, d, "safe.txt", "different safe content\n")
	gitFixture(t, d, "config", "diff.external", script)
	gitFixture(t, d, "config", "core.fsmonitor", script)
	cfg, _ := Load(filepath.Join(t.TempDir(), "absent"))
	r, err := Scan(d, base, tip, cfg)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("scan executed Git configuration")
	}
	gitFixture(t, d, "config", "--unset", "core.fsmonitor")
	gitFixture(t, d, "config", "--unset", "diff.external")
	if err = os.Symlink("safe.txt", filepath.Join(d, "linked")); err != nil {
		t.Fatal(err)
	}
	gitFixture(t, d, "add", ".")
	gitFixture(t, d, "commit", "-qm", "link")
	if _, err = Scan(d, tip, gitFixture(t, d, "rev-parse", "HEAD"), cfg); err == nil {
		t.Fatal("special file claimed verified")
	}
}
func TestScanPathsLimitsAndPersonalConfigurationFailures(t *testing.T) {
	d, base := history(t)
	tip := commitFile(t, d, "odd\nname.txt", "node.fixture.internal\n")
	cfg, _ := Load(filepath.Join(t.TempDir(), "absent"))
	r, err := Scan(d, base, tip, cfg)
	if err != nil || len(r.Findings) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if strings.Contains(r.Message(), "odd\nname") {
		t.Fatal("unescaped filename could forge output lines")
	}
	tip = commitFile(t, d, "large.txt", strings.Repeat("safe content\n", maxDiff/8))
	if _, err = Scan(d, base, tip, cfg); err == nil {
		t.Fatal("oversized patch reported success")
	}
	p := filepath.Join(t.TempDir(), "fifo")
	if err = unix.Mkfifo(p, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(p); err == nil {
		t.Fatal("non-regular config accepted")
	}
	p = filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(p, []byte("[merge_scan]\ndisabled = true\n"), 0600)
	if _, err = Load(p); err == nil {
		t.Fatal("unknown safety setting ignored")
	}
}
func TestPublicExampleAddressesAndOldSecretsDoNotCreateFindings(t *testing.T) {
	d, base := history(t)
	tip := commitFile(t, d, "safe.txt", "192.0.2.1 example.com 127.0.0.1 999.999.999.999\n")
	cfg, _ := Load(filepath.Join(t.TempDir(), "absent"))
	r, err := Scan(d, base, tip, cfg)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
}
