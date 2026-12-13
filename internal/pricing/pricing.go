// Package pricing turns token counts into API-equivalent cost: what the same
// usage would have cost at Anthropic's list prices. For a subscription it is
// a measure of value, not a bill.
//
// Prices live in pricing.json, dated and sourced, not in code. Only Claude
// models have published per-token prices this app can check, so Codex and
// Copilot usage has no cost at all rather than a guessed one.
package pricing

import (
	_ "embed"
	"encoding/json"
	"regexp"

	"github.com/Andr0id88/hivemind/internal/agent"
)

//go:embed pricing.json
var table []byte

const million = 1_000_000

// Price is USD per million tokens.
type Price struct {
	Input       float64           `json:"input"`
	Output      float64           `json:"output"`
	CacheRead   *float64          `json:"cacheRead,omitempty"` // default 0.1x input
	LongContext *LongContextPrice `json:"longContext,omitempty"`
}

// LongContextPrice applies to the entire request when its input, cache reads
// and cache writes together exceed AboveInputTokens. Output is not prompt length.
type LongContextPrice struct {
	AboveInputTokens int64   `json:"aboveInputTokens"`
	Input            float64 `json:"input"`
	Output           float64 `json:"output"`
	CacheRead        float64 `json:"cacheRead"`
}

type Table struct {
	AsOf   string           `json:"asOf"`
	Source string           `json:"source"`
	Note   string           `json:"note"`
	Models map[string]Price `json:"models"`
}

var def = func() *Table {
	var t Table
	if err := json.Unmarshal(table, &t); err != nil {
		panic("pricing.json: " + err.Error())
	}
	return &t
}()

// Default is the embedded table.
func Default() *Table { return def }

var dated = regexp.MustCompile(`-\d{8}$`)

func (t *Table) lookup(model string) (Price, bool) {
	if p, ok := t.Models[model]; ok {
		return p, true
	}
	p, ok := t.Models[dated.ReplaceAllString(model, "")]
	return p, ok
}

// Cost is the usage's API-equivalent cost in USD, and whether the model has a
// known price. Uses standard API token rates, excluding fast mode, regional
// modifiers and server-side tool fees. Apply per request, before aggregation.
func (t *Table) Cost(u agent.Usage) (float64, bool) {
	if info, _ := agent.Lookup(u.Agent); info.NoCost {
		return 0, false
	}
	p, ok := t.lookup(u.Model)
	if !ok {
		return 0, false
	}
	if tier := p.LongContext; tier != nil && u.Input+u.CacheRead+u.CacheWrite > tier.AboveInputTokens {
		p.Input, p.Output, p.CacheRead = tier.Input, tier.Output, &tier.CacheRead
	}
	read := 0.1 * p.Input
	if p.CacheRead != nil {
		read = *p.CacheRead
	}
	w1h := u.CacheWrite1h
	w5m := u.CacheWrite - w1h
	usd := float64(u.Input)*p.Input + float64(u.Output)*p.Output + float64(u.CacheRead)*read +
		float64(w5m)*1.25*p.Input + float64(w1h)*2*p.Input
	return usd / million, true
}
