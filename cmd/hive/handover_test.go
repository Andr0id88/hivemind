package main

import (
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// isolate points every tmux variable at a throwaway socket, so no handover
// test can reach the user's own Hivemind tmux.
func isolate(t *testing.T) {
	t.Helper()
	t.Setenv("HIVEMIND_TMUX_SOCKET", "hivemind-test-x")
	t.Setenv("TMUX", "")
	t.Setenv("TMUX_PANE", "")
}

func TestHandoverOutsideTmuxIsUsage(t *testing.T) {
	scratch(t)
	isolate(t)
	_, errb, code := hive(t, "handover", "--to", "codex", "make a picture")
	if code != exitUsage || !strings.Contains(errb, "Hivemind") {
		t.Errorf("code %d, stderr %q; want usage naming Hivemind's tmux", code, errb)
	}
}

func TestHandoverRefusesAnotherTmuxServer(t *testing.T) {
	scratch(t)
	isolate(t)
	t.Setenv("TMUX", "/tmp/tmux-1000/default,123,0")
	t.Setenv("TMUX_PANE", "%1")
	if _, _, code := hive(t, "handover", "--to", "codex", "x"); code != exitUsage {
		t.Errorf("code %d; a pane on the user's own tmux must be refused", code)
	}
}

func TestHandoverNeedsTheAgentInstalled(t *testing.T) {
	scratch(t) // PATH has no agents
	isolate(t)
	t.Setenv("TMUX", "/tmp/tmux-1000/hivemind-test-x,123,0")
	t.Setenv("TMUX_PANE", "%1")
	if _, _, code := hive(t, "handover", "--to", "codex", "x"); code != exitNoAgent {
		t.Errorf("code %d; want %d", code, exitNoAgent)
	}
}

// The usage text names every agent the registry has, Antigravity too.
func TestHandoverUsageNamesEveryAgent(t *testing.T) {
	scratch(t)
	isolate(t)
	for _, args := range [][]string{{"handover", "start", "x"}, {"handover", "--to", "not-an-agent", "x"}, {"handover", "start", "--help"}, {"task", "start", "--agent", "not-an-agent", "x"}, {"team", "--help"}, {"review", "."}} {
		out, errb, _ := hive(t, args...)
		for _, id := range agent.IDs {
			if !strings.Contains(out+errb, id) {
				t.Errorf("%v: %q does not name %s", args, out+errb, id)
			}
		}
	}
}

func TestHandoverUsage(t *testing.T) {
	scratch(t)
	isolate(t)
	for _, args := range [][]string{
		{"handover", "make a picture"},                       // no --to
		{"handover", "--to", "not-an-agent", "x"},            // unknown agent
		{"handover", "--to", "codex"},                        // no task
		{"handover", "wait"},                                 // no id
		{"handover", "wait", "../etc"},                       // not an id
		{"handover", "--to", "codex", "--timeout", "0", "x"}, // timeout must be positive
	} {
		if _, _, code := hive(t, args...); code != exitUsage {
			t.Errorf("%v: code %d; want usage", args, code)
		}
	}
}
