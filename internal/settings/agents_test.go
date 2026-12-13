package settings

import (
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func choicesOf(t *testing.T, key string) []Choice {
	t.Helper()
	for _, d := range defs {
		if d.Key == key {
			return d.Choices
		}
	}
	t.Fatalf("no setting %s", key)
	return nil
}

// The default agent is the first installed one (""), or any registered
// agent, in the registry's order; the existing labels stay as they were.
func TestDefaultAgentOffersEveryAgent(t *testing.T) {
	choices := choicesOf(t, "defaults.agent")
	if choices[0] != (Choice{"", "First installed"}) {
		t.Fatalf("defaults.agent first choice %v, want First installed", choices[0])
	}
	var ids []string
	for _, c := range choices[1:] {
		ids = append(ids, c.Value)
	}
	if !slices.Equal(ids, agent.IDs) {
		t.Fatalf("defaults.agent choices %v, registry %v", ids, agent.IDs)
	}
	want := []Choice{{"claude", "Claude Code"}, {"codex", "Codex"}, {"copilot", "Copilot"}, {"gemini", "Gemini"}, {"opencode", "opencode"}}
	if got := choices[1:]; !slices.Equal(got, want) {
		t.Fatalf("defaults.agent choices %v, want %v", got, want)
	}
}

// The council asks agents read-only, so one without a headless run is not
// offered as a member. An agent never chosen automatically is offered in
// council.include (ticked to join), every other one in council.leave_out.
func TestCouncilOffersOnlyHeadlessAgents(t *testing.T) {
	var leave, include []string
	for _, c := range choicesOf(t, "council.leave_out") {
		leave = append(leave, c.Value)
	}
	for _, c := range choicesOf(t, "council.include") {
		include = append(include, c.Value)
	}
	for _, a := range agent.Registry {
		headless := agent.Why(a.ID, agent.CapHeadless) == ""
		if slices.Contains(leave, a.ID) != (headless && !a.Manual) {
			t.Errorf("council.leave_out offers %s: %v, want %v", a.ID, !(headless && !a.Manual), headless && !a.Manual)
		}
		if slices.Contains(include, a.ID) != (headless && a.Manual) {
			t.Errorf("council.include offers %s: %v, want %v", a.ID, !(headless && a.Manual), headless && a.Manual)
		}
	}
	if len(include) == 0 {
		t.Fatal("council.include offers no agent")
	}
}

// council.include is empty by default: a manual agent joins only when listed.
func TestCouncilIncludeDefaultsEmpty(t *testing.T) {
	for _, d := range defs {
		if d.Key == "council.include" {
			if l, ok := d.Default.([]string); !ok || len(l) != 0 || d.Kind != List || d.Group != "Agents" {
				t.Fatalf("council.include = %+v", d)
			}
			return
		}
	}
	t.Fatal("no council.include setting")
}
