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
	want := []Choice{{"claude", "Claude Code"}, {"codex", "Codex"}, {"copilot", "Copilot"}, {"gemini", "Gemini"}}
	if got := choices[1:]; !slices.Equal(got, want) {
		t.Fatalf("defaults.agent choices %v, want %v", got, want)
	}
}

// The council asks agents read-only, so one without a headless run is not
// offered as a member.
func TestCouncilOffersOnlyHeadlessAgents(t *testing.T) {
	var ids []string
	for _, c := range choicesOf(t, "council.leave_out") {
		ids = append(ids, c.Value)
	}
	for _, id := range agent.IDs {
		want := agent.Why(id, agent.CapHeadless) == ""
		if slices.Contains(ids, id) != want {
			t.Errorf("council.leave_out offers %s: %v, want %v", id, !want, want)
		}
	}
}
