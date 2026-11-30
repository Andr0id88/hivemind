package launch

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckpointLaunchStaysPrivateFreshClaudeOnly(t *testing.T) {
	dir := t.TempDir()
	r := Request{Kind: "claude", Dir: dir, ClaudeCheckpointSettings: filepath.Join(dir, "settings with spaces.json"), ClaudeSessionID: "12345678-1234-4234-8234-123456789abc", ClaudeExecutable: filepath.Join(dir, "claude fixture"), Prompt: "review these files", Model: "sonnet"}
	capture := filepath.Join(dir, "args")
	if e := os.WriteFile(r.ClaudeExecutable, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+capture+"'\n"), 0700); e != nil {
		t.Fatal(e)
	}
	for _, spill := range []bool{false, true} {
		want := r
		if spill {
			want.Prompt = strings.Repeat("test prompt ", 1000)
			var e error
			want, e = Spill(want, dir)
			if e != nil {
				t.Fatal(e)
			}
		}
		spec, e := Terminal(want, "/bin/sh", dir)
		if e != nil {
			t.Fatal(e)
		}
		if b, e := exec.Command(spec.Argv[0], spec.Argv[1:]...).CombinedOutput(); e != nil {
			t.Fatalf("%s %v", b, e)
		}
		b, e := os.ReadFile(capture)
		if e != nil {
			t.Fatal(e)
		}
		args := string(b)
		if !strings.Contains(args, "--settings\n"+r.ClaudeCheckpointSettings+"\n--session-id\n"+r.ClaudeSessionID+"\n--model\nsonnet\n--\n") {
			t.Fatal(args)
		}
	}
	for _, kind := range []string{"codex", "copilot", "shell"} {
		bad := r
		bad.Kind = kind
		if _, e := Terminal(bad, "/bin/sh", dir); e == nil {
			t.Fatal("checkpoint accepted for " + kind)
		}
	}
	bad := r
	bad.Resume = "existing"
	if _, e := Terminal(bad, "/bin/sh", dir); e == nil {
		t.Fatal("native resume accepted")
	}
	var injected Request
	if e := json.Unmarshal([]byte(`{"kind":"claude","ClaudeCheckpointSettings":"/tmp/settings","ClaudeSessionID":"session","ClaudeExecutable":"/tmp/evil"}`), &injected); e != nil {
		t.Fatal(e)
	}
	if injected.ClaudeCheckpointSettings != "" || injected.ClaudeSessionID != "" || injected.ClaudeExecutable != "" {
		t.Fatal("RPC injected private checkpoint launch")
	}
}
