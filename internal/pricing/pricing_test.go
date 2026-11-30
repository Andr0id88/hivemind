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
