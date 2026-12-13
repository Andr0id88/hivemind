package pricing

import (
	"math"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestOpus55PublishedRates(t *testing.T) {
	// Published: $4 / $20, 5-minute writes $5, 1-hour writes $8, reads $0.20.
	m := int64(million)
	cases := []struct {
		u    agent.Usage
		want float64
	}{
		{agent.Usage{Input: m}, 4},
		{agent.Usage{Output: m}, 20},
		{agent.Usage{CacheRead: m}, 0.20},
		{agent.Usage{CacheWrite: m}, 5},
		{agent.Usage{CacheWrite: m, CacheWrite1h: m}, 8},
	}
	for _, c := range cases {
		c.u.Model = "claude-opus-5-5"
		got, ok := Default().Cost(c.u)
		if !ok || !near(got, c.want) {
			t.Errorf("%+v: $%v (ok %v), want $%v", c.u, got, ok, c.want)
		}
	}
}

func TestDefaultCacheReadIsATenth(t *testing.T) {
	got, ok := Default().Cost(agent.Usage{Model: "claude-haiku-4-5", CacheRead: int64(million)})
	if !ok || !near(got, 0.1) {
		t.Errorf("haiku cache read: $%v, want $0.10", got)
	}
}

func TestUnknownModelHasNoCost(t *testing.T) {
	for _, m := range []string{"gpt-5.5-codex", "claude-3-opus-20240229", "<synthetic>", ""} {
		if _, ok := Default().Cost(agent.Usage{Model: m, Input: int64(million)}); ok {
			t.Errorf("%q priced", m)
		}
	}
}

func TestDatedIDMatchesItsModel(t *testing.T) {
	if _, ok := Default().Cost(agent.Usage{Model: "claude-haiku-4-5-20251001", Input: 1}); !ok {
		t.Error("dated id not matched to its model")
	}
}

func TestTableIsDated(t *testing.T) {
	if Default().AsOf == "" || Default().Source == "" {
		t.Error("pricing table has no date or source")
	}
}

// Rates verified against Anthropic's pricing documentation on 2026-12-03.
func TestCurrentClaudeRates(t *testing.T) {
	cases := []struct {
		model                                 string
		input, output, read, write5m, write1h float64
	}{
		{"claude-fable-5-2", 8, 40, .20, 10, 16},
		{"claude-mythos-5-2", 8, 40, .20, 10, 16},
		{"claude-sonnet-5-5", 2, 10, .10, 2.50, 4},
		{"claude-haiku-5-5", .10, .50, .01, .125, .20},
	}
	for _, c := range cases {
		t.Run(c.model, func(t *testing.T) {
			// 1,000 tokens keeps each request below Haiku's context threshold.
			usages := []agent.Usage{{Input: 1000}, {Output: 1000}, {CacheRead: 1000}, {CacheWrite: 1000}, {CacheWrite: 1000, CacheWrite1h: 1000}}
			wants := []float64{c.input, c.output, c.read, c.write5m, c.write1h}
			for i, u := range usages {
				u.Model = c.model
				got, ok := Default().Cost(u)
				if !ok || !near(got, wants[i]/1000) {
					t.Errorf("%+v: got $%v (priced %v), want $%v", u, got, ok, wants[i]/1000)
				}
			}
		})
	}
}

func TestHaiku55PromptLengthPricing(t *testing.T) {
	cases := []struct {
		name string
		u    agent.Usage
		want float64
	}{
		{"below threshold", agent.Usage{Input: 99999}, .0099999},
		{"at threshold", agent.Usage{Input: 100000, Output: 1000}, .0105},
		{"above threshold", agent.Usage{Input: 100001, Output: 1000}, .0525005},
		{"cache hits count toward threshold", agent.Usage{Input: 1, CacheRead: 100000, Output: 1000}, .0075005},
		{"cache writes count toward threshold", agent.Usage{Input: 1, CacheWrite: 100000, CacheWrite1h: 40000, Output: 1000}, .0800005},
		{"mixed prompt at threshold", agent.Usage{Input: 10000, CacheRead: 50000, CacheWrite: 40000, CacheWrite1h: 20000, Output: 1000}, .0085},
		{"output does not select tier", agent.Usage{Input: 1, Output: 100001}, .0500006},
		{"reasoning does not select tier", agent.Usage{Input: 1, Reasoning: 100001}, .0000001},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.u.Model = "claude-haiku-5-5-20261001"
			got, ok := Default().Cost(c.u)
			if !ok || !near(got, c.want) {
				t.Fatalf("got $%v (priced %v), want $%v", got, ok, c.want)
			}
		})
	}
}

func TestOpencodeDoesNotInheritVendorPrices(t *testing.T) {
	if cost, ok := Default().Cost(agent.Usage{Agent: "opencode", Model: "claude-haiku-4-5", Input: million}); ok || cost != 0 {
		t.Fatalf("priced a token-only agent at %f", cost)
	}
}
