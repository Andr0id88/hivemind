package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/workspace"
)

// finishedHandover writes a handover folder as an older Hivemind left it:
// partner.json without the working folder or conversation, and done present.
func finishedHandover(t *testing.T, home string) (id, dir string) {
	t.Helper()
	id = "h-20261114-122344-0109848c"
	dir = filepath.Join(home, "data", "hivemind", "handovers", id)
	if err := os.MkdirAll(filepath.Join(dir, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"partner.json": `{"agent":"codex","pane":"%6"}`,
		"result.md":    "Made the picture.\n",
		"done":         "",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return id, dir
}

// fakeCloser replaces the real pane closer for one test and records kills.
func fakeCloser(t *testing.T, conversation string) *[]string {
	t.Helper()
	killed := &[]string{}
	old := newPaneCloser
	t.Cleanup(func() { newPaneCloser = old })
	newPaneCloser = func(_ *call, _ *workspace.Workspace, _, pane, _ string, _ time.Time) paneCloser {
		return paneCloser{
			find:   func() (string, error) { return conversation, nil },
			onPane: func() (string, bool) { return "codex", true },
			kill:   func(string) error { *killed = append(*killed, pane); return nil },
		}
	}
	return killed
}

func TestHandoverWaitOnAnOlderHandoverClosesThePaneAndKeepsItsJSON(t *testing.T) {
	home := scratch(t)
	isolate(t)
	id, dir := finishedHandover(t, home)
	killed := fakeCloser(t, "conv-9")
	out, errb, code := hive(t, "handover", "wait", "--json", id)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, key := range []string{"id", "dir", "agent", "pane", "status", "result", "files"} {
		if _, ok := got[key]; !ok {
			t.Errorf("JSON lost the existing key %q: %s", key, out)
		}
	}
	if got["conversation"] != "conv-9" || got["paneClosed"] != true || !strings.Contains(got["resume"].(string), "conv-9") {
		t.Errorf("new fields wrong: %s", out)
	}
	if len(*killed) != 1 || (*killed)[0] != "%6" {
		t.Errorf("killed %v; want the partner pane %%6", *killed)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "partner.json"))
	var pf map[string]any
	_ = json.Unmarshal(b, &pf)
	if pf["conversation"] != "conv-9" {
		t.Errorf("partner.json did not record the conversation: %s", b)
	}
	if _, guessed := pf["dir"]; guessed {
		t.Errorf("partner.json recorded a guessed folder: %s", b)
	}
}

func TestHandoverWaitKeepLeavesThePaneOpen(t *testing.T) {
	home := scratch(t)
	isolate(t)
	id, _ := finishedHandover(t, home)
	killed := fakeCloser(t, "conv-9")
	out, errb, code := hive(t, "handover", "wait", "--json", "--keep", id)
	if code != 0 {
		t.Fatalf("code %d, stderr %q", code, errb)
	}
	if len(*killed) != 0 || !strings.Contains(out, `"paneNote": "kept with --keep"`) && !strings.Contains(out, `"paneNote":"kept with --keep"`) {
		t.Errorf("killed %v, output %s; want the pane kept with a note", *killed, out)
	}
}
