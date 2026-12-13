// Package analytics answers "where did the tokens go": usage over a period
// broken down by agent, project and model, with cache efficiency, the most
// expensive calls and the prompt that led to each, and API-equivalent cost
// where a published price exists.
package analytics

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/store"
)

// Group is usage summed over one key: an agent, a project or a model.
type Group struct {
	Key        string   `json:"key"`
	Agents     []string `json:"agents"`
	Input      int64    `json:"input"`
	Output     int64    `json:"output"`
	CacheRead  int64    `json:"cacheRead"`
	CacheWrite int64    `json:"cacheWrite"`
	Calls      int      `json:"calls"`
	Sessions   int      `json:"sessions"`
	// Cost is the API-equivalent cost of the priced part; Unpriced counts
	// the tokens of models without a published price.
	Cost        float64 `json:"cost"`
	Unpriced    int64   `json:"unpriced"`
	CacheHitPct float64 `json:"cacheHitPct"` // cache reads over all input-side tokens
	// NoCost is true when every call counted here came from an agent that
	// reports tokens only (opencode); such a group shows no cost at all.
	NoCost   bool `json:"noCost"`
	costed   int
	sessions map[string]bool
	agents   map[string]bool
}

// Tokens is input, output and cache writes: the tokens that were processed
// at close to full price. Cache reads are counted apart.
func (g Group) Tokens() int64 { return g.Input + g.Output + g.CacheWrite }

// Call is one expensive model call.
type Call struct {
	Agent      string    `json:"agent"`
	Model      string    `json:"model"`
	Project    string    `json:"project"`
	Session    string    `json:"session"`
	At         time.Time `json:"at"`
	Input      int64     `json:"input"`
	Output     int64     `json:"output"`
	CacheRead  int64     `json:"cacheRead"`
	CacheWrite int64     `json:"cacheWrite"`
	Cost       float64   `json:"cost"`
	Priced     bool      `json:"priced"`
	NoCost     bool      `json:"noCost"`
	Prompt     string    `json:"prompt"` // the prompt typed before it, trimmed
}

// Report is a period's analytics.
type Report struct {
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Days      int       `json:"days"`
	ByAgent   []Group   `json:"byAgent"`
	ByProject []Group   `json:"byProject"`
	ByModel   []Group   `json:"byModel"`
	TopCalls  []Call    `json:"topCalls"`
	Total     Group     `json:"total"`
	PriceAsOf string    `json:"priceAsOf"`
	PriceFrom string    `json:"priceFrom"`
}

// TopN is how many expensive calls a report lists.
const TopN = 15

// Build reads the last days of usage.
func Build(st *store.Store, days int, now time.Time) (Report, error) {
	return BuildProject(st, days, now, "")
}

func BuildProject(st *store.Store, days int, now time.Time, scope string) (Report, error) {
	if days <= 0 {
		days = 7
	}
	from := now.AddDate(0, 0, -days)
	rows, err := st.UsageSince(from)
	if err != nil {
		return Report{}, err
	}
	price := pricing.Default()
	r := Report{From: from, To: now, Days: days, PriceAsOf: price.AsOf, PriceFrom: price.Source}
	byAgent, byProject, byModel := map[string]*Group{}, map[string]*Group{}, map[string]*Group{}
	total := &Group{Key: "total"}
	var calls []Call
	for _, u := range rows {
		if scope != "" && u.Project != scope && !strings.HasPrefix(u.Project, strings.TrimRight(scope, "/")+"/") {
			continue
		}
		var cost float64
		var ok bool
		if Costed(u.Agent) {
			cost, ok = price.Cost(u)
		}
		project := u.Project
		if project == "" {
			project = "(unknown directory)"
		}
		model := u.Model
		if model == "" {
			model = "(unknown model)"
		}
		for _, g := range []*Group{get(byAgent, u.Agent), get(byProject, project), get(byModel, model), total} {
			add(g, u, cost, ok)
		}
		calls = append(calls, Call{Agent: u.Agent, Model: u.Model, Project: u.Project, Session: u.Session, At: u.At,
			Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, CacheWrite: u.CacheWrite, Cost: cost, Priced: ok, NoCost: !Costed(u.Agent)})
	}
	r.ByAgent, r.ByProject, r.ByModel = sorted(byAgent), sorted(byProject), sorted(byModel)
	finish(total)
	r.Total = *total

	// Most expensive first; unpriced calls rank by their tokens after priced
	// ones with the same weight would, which keeps a heavy Codex call visible.
	sort.SliceStable(calls, func(i, j int) bool { return weight(calls[i]) > weight(calls[j]) })
	if len(calls) > TopN {
		calls = calls[:TopN]
	}
	for i := range calls {
		p, err := st.PromptBefore(calls[i].Agent, calls[i].Session, calls[i].At)
		if err != nil {
			return r, err
		}
		calls[i].Prompt = trim(p, 240)
	}
	r.TopCalls = calls
	return r, nil
}

// weight ranks calls: cost where known, otherwise tokens at a nominal rate,
// so priced and unpriced calls can share one list.
func weight(c Call) float64 {
	if c.Priced {
		return c.Cost
	}
	return float64(c.Input+c.Output+c.CacheWrite) / 1e6
}

func get(m map[string]*Group, k string) *Group {
	g, ok := m[k]
	if !ok {
		g = &Group{Key: k, sessions: map[string]bool{}, agents: map[string]bool{}}
		m[k] = g
	}
	return g
}

// Costed reports whether an agent's usage is priced. Agents marked NoCost
// (opencode) count tokens only, whatever their model is called; pricing is
// keyed by model alone, so this must be decided before any price lookup.
func Costed(agentID string) bool {
	info, ok := agent.Lookup(agentID)
	return !ok || !info.NoCost
}

func add(g *Group, u agent.Usage, cost float64, priced bool) {
	if g.sessions == nil {
		g.sessions, g.agents = map[string]bool{}, map[string]bool{}
	}
	g.Input += u.Input
	g.Output += u.Output
	g.CacheRead += u.CacheRead
	g.CacheWrite += u.CacheWrite
	g.Calls++
	g.sessions[u.Agent+"/"+u.Session] = true
	g.agents[u.Agent] = true
	if !Costed(u.Agent) {
		return // token-only calls contribute neither a price nor unpriced tokens
	}
	g.costed++
	if priced {
		g.Cost += cost
	} else {
		g.Unpriced += u.Input + u.Output + u.CacheWrite
	}
}

func finish(g *Group) {
	g.Sessions = len(g.sessions)
	g.NoCost = g.Calls > 0 && g.costed == 0
	g.Agents = nil
	for a := range g.agents {
		g.Agents = append(g.Agents, a)
	}
	sort.Strings(g.Agents)
	if in := g.Input + g.CacheRead + g.CacheWrite; in > 0 {
		g.CacheHitPct = 100 * float64(g.CacheRead) / float64(in)
	}
}

// sorted orders groups by tokens: the one measure every agent has, and the
// one the view's bars encode, so the order and the bar lengths agree.
func sorted(m map[string]*Group) []Group {
	out := make([]Group, 0, len(m))
	for _, g := range m {
		finish(g)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens() != out[j].Tokens() {
			return out[i].Tokens() > out[j].Tokens()
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// Label names a path by its last component, or its last two when another
// path in the list ends the same way ("nova-center/web", "orderbot/web").
func Label(path string, all []string) string {
	b := filepath.Base(path)
	n := 0
	for _, p := range all {
		if filepath.Base(p) == b {
			n++
		}
	}
	if n <= 1 {
		return b
	}
	return filepath.Join(filepath.Base(filepath.Dir(path)), b)
}

func trim(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}

// Markdown renders the report for `hive report`.
func Markdown(r Report) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w("# Hivemind report — last %d days\n\n", r.Days)
	w("%s to %s. Tokens are input, output and cache writes; cache reads are listed apart.\n", r.From.Local().Format("Mon 2 Jan"), r.To.Local().Format("Mon 2 Jan 15:04"))
	w("Cost is API-equivalent at list prices as of %s, for Claude models only.\n\n", r.PriceAsOf)

	w("## By agent\n\n| Agent | Tokens | Cache reads | Cache hit | Calls | Sessions | API-equivalent |\n|---|---:|---:|---:|---:|---:|---:|\n")
	for _, g := range r.ByAgent {
		name := agent.DisplayName(g.Key)
		w("| %s | %s | %s | %.0f%% | %d | %d | %s |\n", name, human(g.Tokens()), human(g.CacheRead), g.CacheHitPct, g.Calls, g.Sessions, money(g))
	}
	w("| **Total** | **%s** | %s | %.0f%% | %d | %d | **%s** |\n\n", human(r.Total.Tokens()), human(r.Total.CacheRead), r.Total.CacheHitPct, r.Total.Calls, r.Total.Sessions, money(r.Total))

	w("## By project\n\n| Project | Agents | Tokens | Calls | API-equivalent |\n|---|---|---:|---:|---:|\n")
	var paths []string
	for _, g := range r.ByProject {
		paths = append(paths, g.Key)
	}
	for i, g := range r.ByProject {
		if i == 15 {
			w("| … %d more | | | | |\n", len(r.ByProject)-15)
			break
		}
		w("| %s | %s | %s | %d | %s |\n", Label(g.Key, paths), strings.Join(g.Agents, ", "), human(g.Tokens()), g.Calls, money(g))
	}
	w("\n## By model\n\n| Model | Tokens | Cache hit | Calls | API-equivalent |\n|---|---:|---:|---:|---:|\n")
	for _, g := range r.ByModel {
		w("| %s | %s | %.0f%% | %d | %s |\n", g.Key, human(g.Tokens()), g.CacheHitPct, g.Calls, money(g))
	}
	w("\n## Most expensive calls\n\n")
	for _, c := range r.TopCalls {
		cost := "no published price"
		if c.NoCost {
			cost = "tokens only"
		}
		if c.Priced {
			cost = fmt.Sprintf("$%.2f", c.Cost)
		}
		project := "(unknown directory)"
		if c.Project != "" {
			project = filepath.Base(c.Project)
		}
		w("- **%s** · %s · %s · %s in / %s out / %s cache read · %s\n", cost, c.Model, project,
			human(c.Input+c.CacheWrite), human(c.Output), human(c.CacheRead), c.At.Local().Format("Mon 2 Jan 15:04"))
		if c.Prompt != "" {
			w("  > %s\n", c.Prompt)
		}
	}
	w("\n---\nPrices: %s.\n", r.PriceFrom)
	return b.String()
}

func money(g Group) string {
	switch {
	case g.NoCost:
		return ""
	case g.Cost == 0 && g.Unpriced > 0:
		return "—"
	case g.Unpriced > 0:
		return fmt.Sprintf("$%.2f + unpriced", g.Cost)
	}
	return fmt.Sprintf("$%.2f", g.Cost)
}

func human(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
