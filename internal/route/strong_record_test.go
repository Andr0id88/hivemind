package route

import (
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/record"
	"strings"
	"testing"
)

func TestStrongRecordAgainstNoMatchingHistory(t *testing.T) {
	agents := []overview.Agent{ag("claude", win("7d", quota.Live, 10, false)), ag("codex", win("7d", quota.Live, 40, false))}
	for _, tc := range []struct {
		name                       string
		merged, total, pickHistory int
		want                       string
	}{{"eight of nine", 8, 9, 0, "codex"}, {"nine of nine", 9, 9, 0, "codex"}, {"exact rate larger sample", 16, 18, 0, "codex"}, {"too few", 8, 8, 0, "claude"}, {"below rate", 7, 9, 0, "claude"}, {"eight of ten", 8, 10, 0, "claude"}, {"cold start", 0, 0, 0, "claude"}, {"short history is not no history", 9, 9, 1, "claude"}} {
		t.Run(tc.name, func(t *testing.T) {
			rec := record.Record{Outcomes: append(outcomes("codex", tc.merged, tc.total), outcomes("claude", 0, tc.pickHistory)...)}
			d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Go"})
			if d.Agent != tc.want || d.ByRecord != (tc.want == "codex") {
				t.Fatalf("decision %+v", d)
			}
			if tc.want == "codex" {
				if tc.name == "eight of nine" {
					want := "Codex: 8 of 9 Go fix tasks merged (60% of its 7d window left); Claude Code is the quota pick (90% of its 7d window left) but has no ended Go fix tasks; both have known room, and the record exception requires at least 9 ended tasks and at least 8/9 merged"
					if d.Why != want {
						t.Fatalf("reason\n got %q\nwant %q", d.Why, want)
					}
				}
				for _, phrase := range []string{"Go fix tasks merged", "no ended Go fix tasks", "90%", "60%", "at least 9", "8/9", "both have known room"} {
					if !strings.Contains(d.Why, phrase) {
						t.Fatalf("reason %q omits %q", d.Why, phrase)
					}
				}
			} else if tc.pickHistory == 0 && !strings.Contains(d.Why, "no alternative meets") {
				t.Fatalf("missing quota-only explanation: %s", d.Why)
			}
		})
	}
}

func TestStrongNoHistoryRuleRequiresBothKnownHealthyAndInstalled(t *testing.T) {
	rec := record.Record{Outcomes: outcomes("codex", 9, 9)}
	for _, tc := range []struct {
		name          string
		winner, other []overview.Window
		available     func(string) bool
		want          string
		by            bool
	}{
		{"room boundary", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 80, false)}, all, "codex", true},
		{"below boundary", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 80.1, false)}, all, "claude", false},
		{"exhausted candidate", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 99, false)}, all, "claude", false},
		{"mixed current and stale", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 40, false), win("5h", quota.Stale, 10, false)}, all, "claude", false},
		{"forecast low", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 40, true)}, all, "claude", false},
		{"stale candidate", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Stale, 40, false)}, all, "claude", false},
		{"reset candidate", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Reset, 0, false)}, all, "claude", false},
		{"both unknown", nil, nil, all, "claude", false},
		{"unknown winner low other", nil, []overview.Window{win("7d", quota.Live, 95, false)}, all, "claude", false},
		{"unlimited quota winner", []overview.Window{{Name: "premium", Unlimited: true}}, []overview.Window{win("7d", quota.Live, 40, false)}, all, "codex", true},
		{"unavailable strong", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 40, false)}, func(id string) bool { return id != "codex" }, "claude", false},
		{"unavailable quota leader", []overview.Window{win("7d", quota.Live, 10, false)}, []overview.Window{win("7d", quota.Live, 40, false)}, func(id string) bool { return id != "claude" }, "codex", false},
		{"none installed", nil, nil, func(string) bool { return false }, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := PickFor([]overview.Agent{ag("claude", tc.winner...), ag("codex", tc.other...)}, tc.available, rec, Work{Kind: "fix", Lang: "Go"})
			if d.Agent != tc.want || d.ByRecord != tc.by {
				t.Fatalf("decision %+v", d)
			}
		})
	}
}

func TestStrongRecordScopeAndDeterministicTies(t *testing.T) {
	agents := []overview.Agent{ag("claude", win("7d", quota.Live, 10, false)), ag("copilot", win("7d", quota.Live, 40, false)), ag("codex", win("7d", quota.Live, 40, false))}
	rec := record.Record{Outcomes: append(outcomes("copilot", 16, 18), outcomes("codex", 8, 9)...)}
	for _, as := range [][]overview.Agent{agents, {agents[2], agents[1], agents[0]}} {
		d := PickFor(as, all, rec, Work{Kind: "fix", Lang: "Go"})
		if d.Agent != "codex" {
			t.Fatalf("equal rates/quota should use provider ID, got %+v", d)
		}
	}
	agents[1].Windows[0].UsedPct = 30
	if d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Go"}); d.Agent != "copilot" {
		t.Fatalf("equal record should use quota: %+v", d)
	}
	stronger := record.Record{Outcomes: append(outcomes("codex", 9, 9), outcomes("copilot", 8, 9)...)}
	if d := PickFor(agents, all, stronger, Work{Kind: "fix", Lang: "Go"}); d.Agent != "codex" {
		t.Fatalf("higher eligible merge rate should win before quota tie-break: %+v", d)
	}
	for _, work := range []Work{{Kind: "other", Lang: "Go"}, {Kind: "feature", Lang: "Go"}, {Kind: "", Lang: "Go"}} {
		if d := PickFor(agents, all, rec, work); d.Agent != "claude" || d.ByRecord {
			t.Fatalf("wrong kind used %+v", d)
		}
	}
	d := PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Python"})
	if d.Agent != "copilot" || !strings.Contains(d.Why, "no ended fix tasks") || strings.Contains(d.Why, "Python fix tasks") {
		t.Fatalf("fallback scope %+v", d)
	}
	// Exact-language evidence is preferred even if the quota pick has a record
	// in a different language. "No history" is stated for the selected bucket.
	otherLanguage := outcomes("claude", 9, 9)
	for i := range otherLanguage {
		otherLanguage[i].Langs = []string{"Python"}
	}
	rec.Outcomes = append(rec.Outcomes, otherLanguage...)
	d = PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Go"})
	if d.Agent != "copilot" || !strings.Contains(d.Why, "no ended Go fix tasks") {
		t.Fatalf("exact bucket %+v", d)
	}
	d = PickFor(agents, all, rec, Work{Kind: "fix", Lang: "Python"})
	if d.Agent != "claude" || d.ByRecord {
		t.Fatalf("mature exact-language winner ignored %+v", d)
	}
}
