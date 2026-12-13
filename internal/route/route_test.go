package route

import (
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/record"
)

func win(name string, st quota.State, used float64, beforeReset bool) overview.Window {
	return overview.Window{Name: name, State: st, UsedPct: used, Forecast: overview.Forecast{Enough: beforeReset, BeforeReset: beforeReset}}
}

func ag(id string, ws ...overview.Window) overview.Agent {
	return overview.Agent{ID: id, Name: id, Found: true, Probed: true, Windows: ws}
}

var all = func(string) bool { return true }

func TestMostRoomWins(t *testing.T) {
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 62, false), win("7d", quota.Live, 41, false)),
		ag("codex", win("7d", quota.Live, 8, false)),
	}, all)
	if d.Agent != "codex" || !strings.Contains(d.Why, "92%") {
		t.Errorf("decision = %+v; want codex with 92%% left", d)
	}
}

func TestTightestWindowCounts(t *testing.T) {
	// Claude's 7d is nearly full even though its 5h is fresh.
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 5, false), win("7d", quota.Live, 90, false)),
		ag("codex", win("7d", quota.Live, 50, false)),
	}, all)
	if d.Agent != "codex" {
		t.Errorf("picked %s; claude has only 10%% of its 7d window left", d.Agent)
	}
}

func TestStaleIsUnknownNotEmpty(t *testing.T) {
	// A stale 95% is not "5% left": it is unknown, and unknown beats known-low.
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 88, false)),
		ag("codex", win("7d", quota.Stale, 95, false)),
	}, all)
	if d.Agent != "codex" {
		t.Errorf("picked %s; a stale reading is unknown, which ranks above 12%% known", d.Agent)
	}
	var cx Candidate
	for _, c := range d.Candidates {
		if c.Agent == "codex" {
			cx = c
		}
	}
	if cx.Tier != Unknown || !strings.Contains(cx.Note, "stale") {
		t.Errorf("codex candidate = %+v", cx)
	}
}

func TestKnownRoomBeatsUnknown(t *testing.T) {
	d := Pick([]overview.Agent{
		ag("claude"), // nothing observed
		ag("codex", win("7d", quota.Live, 30, false)),
	}, all)
	if d.Agent != "codex" {
		t.Errorf("picked %s; 70%% known beats unknown", d.Agent)
	}
}

func TestForecastDemotes(t *testing.T) {
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 30, true)), // on pace to run out before reset
		ag("codex", win("7d", quota.Live, 60, false)),
	}, all)
	if d.Agent != "codex" {
		t.Errorf("picked %s; claude is forecast to run out", d.Agent)
	}
}

func TestUnlimitedAndMissing(t *testing.T) {
	cop := ag("copilot", overview.Window{Name: "premium", Unlimited: true, State: quota.Stale})
	d := Pick([]overview.Agent{ag("claude", win("5h", quota.Live, 10, false)), cop}, func(a string) bool { return a != "claude" })
	if d.Agent != "copilot" || !strings.Contains(d.Why, "unlimited") {
		t.Errorf("decision = %+v", d)
	}
	for _, c := range d.Candidates {
		if c.Agent == "claude" && c.Tier != Unavailable {
			t.Errorf("uninstalled claude = %+v", c)
		}
	}
}

func TestNothingAvailable(t *testing.T) {
	if d := Pick([]overview.Agent{ag("claude")}, func(string) bool { return false }); d.Agent != "" {
		t.Errorf("picked %q with nothing installed", d.Agent)
	}
}

func TestKnownLowWindowOutweighsAStaleOne(t *testing.T) {
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 95, false), win("7d", quota.Stale, 10, false)),
		ag("codex", win("7d", quota.Stale, 50, false)),
	}, all)
	for _, c := range d.Candidates {
		if c.Agent == "claude" && c.Tier != Low {
			t.Errorf("claude = %+v; a live 5%%-left window is known-low whatever else is stale", c)
		}
	}
	if d.Agent != "codex" {
		t.Errorf("picked %s", d.Agent)
	}
}

func TestAnyWindowOnPaceDemotes(t *testing.T) {
	// 7d is the tightest and comfortable; 5h has more left but is on pace to
	// run out before it resets.
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 40, true), win("7d", quota.Live, 70, false)),
		ag("codex", win("7d", quota.Live, 50, false)),
	}, all)
	for _, c := range d.Candidates {
		if c.Agent == "claude" && (c.Tier != Low || !strings.Contains(c.Note, "on pace")) {
			t.Errorf("claude = %+v; a window on pace to run out demotes whichever it is", c)
		}
	}
}

func TestPerModelLimitsDoNotRoute(t *testing.T) {
	d := Pick([]overview.Agent{
		ag("codex", win("7d", quota.Live, 10, false), win("gpt-reserve · 7d", quota.Live, 100, false)),
		ag("claude", win("5h", quota.Live, 60, false)),
	}, all)
	if d.Agent != "codex" {
		t.Errorf("picked %s; a full per-model limit only binds that model", d.Agent)
	}
}

func outcomes(agent string, merged, total int) []record.Outcome {
	var out []record.Outcome
	for i := 0; i < total; i++ {
		out = append(out, record.Outcome{Agent: agent, Kind: "fix", Langs: []string{"Go"}, Merged: i < merged})
	}
	return out
}

func TestTheRecordWeighsNextToQuota(t *testing.T) {
	agents := []overview.Agent{
		ag("claude", win("7d", quota.Live, 10, false)), // most room
		ag("codex", win("7d", quota.Live, 40, false)),
	}
	rec := record.Record{Outcomes: append(outcomes("codex", 8, 9), outcomes("claude", 3, 6)...)}
	d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Go"})
	if d.Agent != "codex" || !d.ByRecord || !strings.Contains(d.Why, "8 of 9 Go fix tasks merged") || !strings.Contains(d.Why, "3 of 6") {
		t.Errorf("decision = %+v", d)
	}
	// Too little history on either side: quota alone, as before.
	short := record.Record{Outcomes: append(outcomes("codex", 4, 4), outcomes("claude", 0, 4)...)}
	if d := PickFor(agents, all, short, Work{Kind: "fix", Lang: "Go"}); d.Agent != "claude" || d.ByRecord {
		t.Errorf("short record = %+v", d)
	}
	// Close records: quota decides, and the why tells the record.
	close := record.Record{Outcomes: append(outcomes("codex", 6, 8), outcomes("claude", 5, 8)...)}
	if d := PickFor(agents, all, close, Work{Kind: "fix", Lang: "Go"}); d.Agent != "claude" || !strings.Contains(d.Why, "5 of 8") {
		t.Errorf("close records = %+v", d)
	}
	// A better record does not pick an agent that is low on quota.
	low := []overview.Agent{ag("claude", win("7d", quota.Live, 10, false)), ag("codex", win("7d", quota.Live, 95, false))}
	if d := PickFor(low, all, rec, Work{Kind: "fix", Lang: "Go"}); d.Agent != "claude" {
		t.Errorf("low quota = %+v", d)
	}
	// Another language falls back to the kind in any language.
	if d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Python"}); d.Agent != "codex" || !strings.Contains(d.Why, "8 of 9 fix tasks") {
		t.Errorf("another language = %+v", d)
	}
}

func TestExactlyBetterCountsAndTheWhyIsTrue(t *testing.T) {
	agents := []overview.Agent{ag("claude", win("7d", quota.Live, 10, false)), ag("codex", win("7d", quota.Live, 40, false))}
	// 4 of 6 is exactly 25 points over 5 of 12: "at least" includes it.
	rec := record.Record{Outcomes: append(outcomes("codex", 4, 6), outcomes("claude", 5, 12)...)}
	d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Go"})
	if d.Agent != "codex" {
		t.Errorf("an exactly 25 points better record = %+v", d)
	}
	if !strings.Contains(d.Why, "has more room") || !strings.Contains(d.Why, "60%") {
		t.Errorf("why = %q (the new pick's own quota belongs in it)", d.Why)
	}
	// Both unknown: nobody "has more room".
	unknown := []overview.Agent{ag("claude"), ag("codex")}
	d = PickFor(unknown, all, record.Record{Outcomes: append(outcomes("codex", 8, 9), outcomes("claude", 3, 6)...)}, Work{Kind: "fix", Lang: "Go"})
	if d.Agent != "codex" || !d.ByRecord {
		t.Fatalf("established-record unknown-quota behavior changed: %+v", d)
	}
	if strings.Contains(d.Why, "has more room") {
		t.Errorf("why = %q", d.Why)
	}
}

// An agent that reports no limits at all is unknown for its declared
// reason, not for a quota "not observed yet".
func TestAnAgentWithoutQuotaSaysWhy(t *testing.T) {
	d := Pick([]overview.Agent{ag("gemini")}, all)
	c := d.Candidates[0]
	if c.Tier != Unknown || c.Note != agent.Why("gemini", agent.CapQuota) || c.Note == "" || strings.Contains(c.Note, "not observed yet") || strings.Contains(c.Note, "no quota observed") {
		t.Errorf("gemini = %+v", c)
	}
	// An agent that has limits but no reading yet keeps the old note.
	if c := Pick([]overview.Agent{ag("claude")}, all).Candidates[0]; c.Note != "no quota observed yet" {
		t.Errorf("claude = %+v", c)
	}
}

// A manual agent is only started by an explicit choice: never the pick,
// even when it is the only agent with any chance of room.
func TestPickNeverChoosesManual(t *testing.T) {
	d := Pick([]overview.Agent{
		ag("claude", win("5h", quota.Live, 99, false)),
		ag("codex", win("7d", quota.Live, 99, false)),
		ag("opencode"), // unknown tier: would rank above exhausted
	}, all)
	if d.Agent == "opencode" {
		t.Fatalf("picked the manual agent: %+v", d)
	}
	if d.Agent != "claude" && d.Agent != "codex" {
		t.Fatalf("decision = %+v; want an exhausted automatic agent over none", d)
	}
	if d.Candidates[0].Agent == "opencode" {
		t.Fatalf("the manual agent leads the candidates: %+v", d.Candidates)
	}
	// The only runnable agent is manual: nothing is available.
	only := Pick([]overview.Agent{ag("claude"), ag("opencode")}, func(a string) bool { return a == "opencode" })
	if only.Agent != "" || only.Why == "" {
		t.Fatalf("only the manual agent installed = %+v; want none available", only)
	}
	if only.Candidates[0].Tier != Unavailable {
		t.Fatalf("first candidate %+v; callers read it as the pick's standing", only.Candidates[0])
	}
	var oc Candidate
	for _, c := range only.Candidates {
		if c.Agent == "opencode" {
			oc = c
		}
	}
	if oc.Agent == "" || !strings.Contains(oc.Note, "only when chosen") {
		t.Fatalf("manual candidate = %+v; it stays listed and says why it is never picked", oc)
	}
	// The other agents keep their order.
	d = Pick([]overview.Agent{ag("opencode"), ag("claude", win("5h", quota.Live, 50, false)), ag("codex", win("7d", quota.Live, 20, false))}, all)
	if d.Agent != "codex" || d.Candidates[0].Agent != "codex" || d.Candidates[1].Agent != "claude" || d.Candidates[2].Agent != "opencode" {
		t.Fatalf("order = %+v", d.Candidates)
	}
}

// A strong track record does not pick a manual agent either.
func TestPickForRecordIgnoresManual(t *testing.T) {
	agents := []overview.Agent{
		ag("claude", win("7d", quota.Live, 10, false)),
		ag("opencode", overview.Window{Name: "plan", Unlimited: true}),
	}
	// Established records: opencode far better.
	rec := record.Record{Outcomes: append(outcomes("opencode", 9, 9), outcomes("claude", 1, 6)...)}
	if d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Go"}); d.Agent != "claude" || d.ByRecord {
		t.Fatalf("established record = %+v", d)
	}
	// No history for the quota pick: the strong exception does not apply.
	strong := record.Record{Outcomes: outcomes("opencode", 9, 9)}
	if d := PickFor(agents, all, strong, Work{Kind: "fix", Lang: "Go"}); d.Agent != "claude" || d.ByRecord {
		t.Fatalf("no-history record = %+v", d)
	}
}
