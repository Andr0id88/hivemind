package services

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/route"
	"github.com/Andr0id88/hivemind/internal/store"
)

// routingFixture is every registered agent installed, and every agent but
// one whose runs are refused out of room, so a router that does not ask
// whether an agent can run at all picks the one with room it cannot run.
func routingFixture(t *testing.T) (*overview.Hub, *hive.Runner) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude"))
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex"))
	t.Setenv("COPILOT_HOME", filepath.Join(dir, "copilot"))
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	bins := map[string]string{}
	var evs []agent.Event
	now := time.Now()
	for _, id := range agent.IDs {
		bins[id] = "/bin/true"
		if hive.Supports(id) && launch.Supports(id) {
			evs = append(evs, agent.Quota{Agent: id, Window: "5h", ObservedAt: now.Add(-time.Minute), UsedPct: 99, ResetsAt: now.Add(time.Hour)})
		}
	}
	if err := hub.Store.Apply("quota", store.FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	return hub, &hive.Runner{Store: filepath.Join(dir, "runs"), Bin: bins}
}

func refusedAgents(can func(string) bool) []string {
	var out []string
	for _, id := range agent.IDs {
		if !can(id) {
			out = append(out, id)
		}
	}
	return out
}

func TestAutoRunNeverPicksAnAgentWithoutAHeadlessRun(t *testing.T) {
	hub, runner := routingFixture(t)
	refused := refusedAgents(hive.Supports)
	if len(refused) == 0 {
		t.Skip("every registered agent has a headless run")
	}
	d, err := NewHiveService(hub, runner).Route()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range refused {
		if d.Agent == id {
			t.Errorf("auto picked %s, which has no headless run: %s", id, d.Why)
		}
	}
	for _, c := range d.Candidates {
		for _, id := range refused {
			if c.Agent == id && c.Tier != route.Unavailable {
				t.Errorf("%s is a candidate (%s) though it cannot run headless", id, c.Tier)
			}
		}
	}
	choice, err := NewReviewService(hub, runner).ReviewerFor("")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range refused {
		if choice.Agent == id || choice.HasRoom {
			t.Errorf("review picked %+v; %s has no headless run", choice, id)
		}
	}
}

func TestBoardNeverPicksAnAgentItCannotLaunch(t *testing.T) {
	_, runner := routingFixture(t)
	can := boardAvailable(runner)
	for _, id := range agent.IDs {
		if want := launch.Supports(id); can(id) != want {
			t.Errorf("board availability of %s = %v, want %v (launch support, installed)", id, can(id), want)
		}
	}
	if can("not-an-agent") {
		t.Error("an unknown agent is available to the board")
	}
}

// The Tools and proposal pickers show a candidate's note; for Antigravity it
// is why it cannot run, not "not installed".
func TestRouteExplainsAgentWithoutHeadlessRun(t *testing.T) {
	hub, runner := routingFixture(t)
	d, err := NewHiveService(hub, runner).Route()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range d.Candidates {
		if c.Agent == "gemini" {
			found = true
			if c.Tier != route.Unavailable || c.Note != agent.HeadlessUnavailableGemini {
				t.Errorf("antigravity candidate = %+v", c)
			}
		}
	}
	if !found {
		t.Error("antigravity is not a candidate")
	}
}
