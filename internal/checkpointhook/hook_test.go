package checkpointhook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPayloadRejectsAmbiguousBoundariesWithoutKeepingPrompt(t *testing.T) {
	good := `{"hook_event_name":"UserPromptSubmit","session_id":"session-1","prompt_id":"prompt-1","cwd":"/tmp/task","prompt":"private prompt"}`
	got, err := Parse(strings.NewReader(good))
	if err != nil || got.SessionID != "session-1" || got.PromptID != "prompt-1" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, in := range []string{`null`, good + `{}`, strings.Replace(good, "UserPromptSubmit", "PreToolUse", 1), strings.Replace(good, `"prompt_id":"prompt-1",`, "", 1), strings.Replace(good, `"cwd":"/tmp/task"`, `"cwd":"relative"`, 1), strings.Replace(good, `"prompt":`, `"agent_id":"child","prompt":`, 1), strings.Repeat(" ", maxInput+1)} {
		if _, err := Parse(strings.NewReader(in)); err == nil {
			t.Fatalf("accepted malformed/unsupported payload (%d bytes)", len(in))
		}
	}
}

func TestCapabilityProbeRefusesOldHelperAndBoundsOutput(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "hive fixture")
	for _, body := range []string{"printf wrong", "head -c 10000 /dev/zero", "exit 2"} {
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := Probe(p); err == nil {
			t.Fatal("unsupported helper accepted")
		}
	}
	if err := os.WriteFile(p, []byte("#!/bin/sh\n[ \"$1 $2\" = 'checkpoint protocol' ] || exit 1\nprintf 'hivemind-checkpoint-v1\\n'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := Probe(p); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeVersionGate(t *testing.T) {
	for _, v := range []string{"2.1.318 (Claude Code)", "2.1.319 (Claude Code)", "2.2.0 (Claude Code)"} {
		if !supportedClaude(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"2.1.295 (Claude Code)", "2.1.317 (Claude Code)", "garbage", "99.0.0 fake", "2.1.318-beta (Claude Code)"} {
		if supportedClaude(v) {
			t.Fatal(v)
		}
	}
}
