package services

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/hive"
)

const huntConfig = `{
 "model":"local/small",
 "disabled_providers":["off"],
 "provider":{
   "goophy":{"options":{"baseURL":"http://localhost:12345/v1"},"models":{"coder":{}}},
   "local":{"options":{"baseURL":"http://[::1]:8080/v1"},"models":{"small":{}}},
   "remote":{"options":{"baseURL":"https://localhost.example.org"},"models":{"paid":{}}},
   "mixed":{"options":{"baseURL":"https://example.org","baseUrl":"http://localhost:8080"},"models":{"paid":{}}},
   "off":{"options":{"baseURL":"http://127.0.0.1:12345"},"models":{"disabled":{}}},
   "missing":{"models":{"unknown":{}}},
   "bad":{"options":{"baseURL":"http://user@localhost:8080"},"models":{"name":{}}}
 }
}`

func TestBugHunt(t *testing.T) {
	cfg, repo := t.TempDir(), t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(cfg, "opencode.json")
	write(config, huntConfig)
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(repo, ".git", "HEAD"), "ref: refs/heads/main\n")
	bin := filepath.Join(t.TempDir(), "opencode")
	write(bin, `#!/bin/sh
set -eu
test "$OPENCODE_DISABLE_PROJECT_CONFIG" = 1
case "$OPENCODE_CONFIG_CONTENT" in
  *localhost.example.org*|*local/small*) exit 1 ;;
  *localhost:12345*) ;;
  *) exit 1 ;;
esac
printf '%s\n' '{"type":"text","part":{"messageID":"msg1","text":"cache.go:8 stale entry"}}'
`)
	runner := &hive.Runner{Store: t.TempDir(), OpencodeConfig: cfg, Bin: map[string]string{"opencode": bin}}
	s := NewHiveService(nil, runner)
	names, err := s.BugHuntModels()
	if err != nil || !slices.Equal(names, []string{"local/small", "goophy/coder"}) {
		t.Fatalf("models %v, %v", names, err)
	}
	for _, m := range []string{"", "auto", "goophy/missing", "remote/paid", "mixed/paid", "off/disabled"} {
		if _, err := s.StartBugHunt(repo, m, ""); err == nil {
			t.Fatalf("accepted model %q", m)
		}
	}
	for _, dir := range []string{"", t.TempDir()} {
		if _, err := s.StartBugHunt(dir, "goophy/coder", ""); err == nil {
			t.Fatalf("accepted directory %q", dir)
		}
	}
	if _, err := s.StartBugHunt(repo, "goophy/coder", strings.Repeat("a", 501)); err == nil {
		t.Fatal("accepted excessive focus")
	}
	write(config, strings.Replace(huntConfig, "localhost:12345", "remote.example.org", 1))
	if _, err := s.StartBugHunt(repo, "goophy/coder", ""); err == nil {
		t.Fatal("accepted reconfigured remote endpoint")
	}
	if n := len(s.List(50)); n != 0 {
		t.Fatalf("%d invalid runs started", n)
	}
	write(config, huntConfig)
	started, err := s.StartBugHunt(repo, "goophy/coder", "Cache invalidation")
	if err != nil {
		t.Fatal(err)
	}
	// The process must use the config that passed validation even if the file changes.
	write(config, "{}")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	run, err := runner.Wait(ctx, started.ID)
	if err != nil || run.Status != hive.Done || run.Output != "cache.go:8 stale entry" || run.Dir != repo || run.Agent != "opencode" {
		t.Fatalf("run %+v, %v", run, err)
	}
	if !slices.Contains(run.Argv, "hivemind-readonly") || !slices.Equal(run.Argv[len(run.Argv)-4:], []string{"--model", "goophy/coder", "--", run.Prompt}) || !strings.Contains(run.Prompt, "Cache invalidation") {
		t.Fatalf("argv %q", run.Argv)
	}
	write(config, "{")
	if _, err = s.BugHuntModels(); err == nil {
		t.Fatal("invalid configuration reported as an empty catalog")
	}
}
