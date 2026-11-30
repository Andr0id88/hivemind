// Package waste points out sessions that spend far more tokens than their
// work needs: a cache written again in full after each break, a context
// grown to hundreds of thousands of tokens, one step that put a huge output
// into it, the same failing command run again and again. It is computed
// from the usage and commands in the store, deterministically, with no
// agent run. Cost is Claude's only; the others show tokens.
package waste

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/commands"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/store"
)

// Kinds of waste.
const (
	Rebuilt    = "cache-rebuilt"
	BigContext = "big-context"
	Jump       = "big-step"
	Retried    = "retried"
)

// Finding is one way a session wasted tokens.
type Finding struct {
	Kind       string  `json:"kind"`
	Text       string  `json:"text"`
	Tokens     int64   `json:"tokens"` // what it cost in tokens, as far as known
	Cost       float64 `json:"cost"`
	HasCost    bool    `json:"hasCost"`
	Suggestion string  `json:"suggestion"`
}

// Session is a session with its findings.
type Session struct {
	Agent     string    `json:"agent"`
	Session   string    `json:"session"`
	Project   string    `json:"project"`
	First     time.Time `json:"first"`
	Last      time.Time `json:"last"`
	Calls     int       `json:"calls"`
	Tokens    int64     `json:"tokens"`
	Cost      float64   `json:"cost"`
	HasCost   bool      `json:"hasCost"`
	Findings  []Finding `json:"findings"`
	Waste     int64     `json:"waste"` // tokens the findings account for
	WasteCost float64   `json:"wasteCost"`
}

const (
	cacheTTL    = 5 * time.Minute // Claude's default cache lifetime
	cacheTTL1h  = time.Hour
	minRebuild  = 20_000  // a cache write this big after a break is the context written again
	bigContext  = 200_000 // a context above this ...
	bigCalls    = 20      // ... for this many calls is big, not just long
	bigShare    = 0.4     // and what it re-reads above reread is this share of it
	reread      = 100_000 // what a call re-reads above this is the cost of a big context
	bigStep     = 50_000  // one step that adds this much read in a huge output
	minRetries  = 3       // failures of one command in a row
	maxEvidence = 3
)

func human(n int64) string {
	switch {
	case n >= 999_500:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
	return fmt.Sprint(n)
}

// span is a pause in words: minutes, hours or days.
func span(d time.Duration) string {
	switch m := math.Round(d.Minutes()); {
	case m < 90:
		return fmt.Sprintf("%.0f minutes", m)
	case m < 48*60:
		return fmt.Sprintf("%.0f hours", math.Round(d.Hours()))
	default:
		return fmt.Sprintf("%.0f days", math.Round(d.Hours()/24))
	}
}

func context(u agent.Usage) int64 { return u.Input + u.CacheRead + u.CacheWrite }

// price is what tokens of one kind cost on a model, and whether it is
// known (Claude's, from the pricing file).
func price(p *pricing.Table, u agent.Usage) (float64, bool) {
	if u.Agent != "claude" || p == nil {
		return 0, false
	}
	return p.Cost(u)
}

// tally is what one timeline (one transcript: a session, or one of its
// subagents) wasted, by kind, and per call once.
type tally struct {
	rebuildTokens, bigTokens, jumpTokens int64
	rebuildCost, bigCost, jumpCost       float64
	breaks                               int
	shortest, longest, ttl               time.Duration
	peak                                 int64
	bigCalls                             int
	steps                                int
	biggest                              int64
	after                                int
	union                                int64 // per call, the most any finding claims of it: never counted twice
	unionCost                            float64
	known                                bool
}

// analyze reads one timeline, oldest first.
func analyze(us []agent.Usage, prices *pricing.Table) tally {
	var t tally
	n := len(us)
	ctx := make([]int64, n)
	for i, u := range us {
		ctx[i] = context(u)
		t.peak = max(t.peak, ctx[i])
		if u.CacheWrite1h > 0 {
			t.ttl = cacheTTL1h
		}
	}
	if t.ttl == 0 {
		t.ttl = cacheTTL
	}
	readCost := func(u agent.Usage, tokens int64) float64 {
		c, ok := price(prices, agent.Usage{Agent: u.Agent, Model: u.Model, CacheRead: tokens})
		t.known = t.known || ok
		return c
	}
	// A cache written again in full after a pause longer than it lives.
	rebuild := make([]int64, n)
	for i := 1; i < n; i++ {
		gap := us[i].At.Sub(us[i-1].At)
		if gap <= t.ttl || us[i].CacheWrite < minRebuild || us[i].CacheRead >= ctx[i-1]/2 {
			continue
		}
		rebuild[i] = us[i].CacheWrite
		t.breaks++
		if t.shortest == 0 || gap < t.shortest {
			t.shortest = gap
		}
		t.longest = max(t.longest, gap)
		t.rebuildTokens += us[i].CacheWrite
		if c, ok := price(prices, agent.Usage{Agent: us[i].Agent, Model: us[i].Model, CacheWrite: us[i].CacheWrite, CacheWrite1h: us[i].CacheWrite1h}); ok {
			t.rebuildCost += c
			t.known = true
		}
	}
	// A context that stays big: what each call re-reads above reread.
	var above int
	var excessSum, ctxSum int64
	for i := range us {
		ctxSum += ctx[i]
		if ctx[i] > bigContext {
			above++
		}
		excessSum += max(0, ctx[i]-rebuild[i]-reread)
	}
	sustained := above >= bigCalls && ctxSum > 0 && float64(excessSum)/float64(ctxSum) >= bigShare
	bigEx := make([]int64, n)
	if sustained {
		for i, u := range us {
			if e := max(0, ctx[i]-rebuild[i]-reread); e > 0 {
				bigEx[i] = e
				t.bigTokens += e
				t.bigCost += readCost(u, e)
				if ctx[i] > bigContext {
					t.bigCalls++
				}
			}
		}
	}
	// One step that added a lot, re-read by the calls after it until a
	// compaction drops it.
	jumpEx := make([]int64, n)
	for i := 1; i < n; i++ {
		d := ctx[i] - rebuild[i] - ctx[i-1]
		if d < bigStep {
			continue
		}
		t.steps++
		later := 0
		for j := i + 1; j < n && ctx[j] >= ctx[i-1]+d/2; j++ {
			jumpEx[j] += d
			t.jumpTokens += d
			t.jumpCost += readCost(us[j], d)
			later++
		}
		if d > t.biggest {
			t.biggest, t.after = d, later
		}
	}
	for i, u := range us {
		claim := max(bigEx[i], jumpEx[i])
		t.union += rebuild[i] + claim
		if c, ok := price(prices, agent.Usage{Agent: u.Agent, Model: u.Model, CacheWrite: rebuild[i], CacheWrite1h: min(rebuild[i], u.CacheWrite1h)}); ok && rebuild[i] > 0 {
			t.unionCost += c
		}
		if claim > 0 {
			t.unionCost += readCost(u, claim)
		}
	}
	return t
}

func (s *Session) add(f Finding) { s.Findings = append(s.Findings, f) }

// Find is the sessions with waste in them, the most wasteful first.
func Find(usage []agent.Usage, cmds []store.CommandRow, prices *pricing.Table) []Session {
	// A subagent's transcript carries its parent's session id: each file
	// is a timeline of its own, or the two contexts read as wild jumps.
	bySession := map[string]map[string][]agent.Usage{}
	for _, u := range usage {
		k := u.Agent + "/" + u.Session
		if bySession[k] == nil {
			bySession[k] = map[string][]agent.Usage{}
		}
		bySession[k][u.File] = append(bySession[k][u.File], u)
	}
	byCmd := map[string][]store.CommandRow{}
	for _, c := range cmds {
		k := c.Agent + "/" + c.Session
		byCmd[k] = append(byCmd[k], c)
	}
	for k, cs := range byCmd {
		if _, ok := bySession[k]; !ok && len(cs) > 0 {
			bySession[k] = nil
		}
	}
	var out []Session
	for k, files := range bySession {
		var s Session
		var all []agent.Usage
		for _, us := range files {
			all = append(all, us...)
		}
		sort.SliceStable(all, func(i, j int) bool { return all[i].At.Before(all[j].At) })
		if len(all) > 0 {
			s = Session{Agent: all[0].Agent, Session: all[0].Session, Project: all[0].Project, First: all[0].At, Last: all[len(all)-1].At, Calls: len(all)}
		} else {
			cs := byCmd[k]
			s = Session{Agent: cs[0].Agent, Session: cs[0].Session, Project: cs[0].Dir, First: cs[0].At, Last: cs[0].At}
			for _, c := range cs {
				if c.At.Before(s.First) {
					s.First = c.At
				}
				if c.At.After(s.Last) {
					s.Last = c.At
				}
			}
		}
		for _, u := range all {
			s.Tokens += u.Input + u.Output + u.CacheRead + u.CacheWrite
			if c, ok := price(prices, u); ok {
				s.Cost += c
				s.HasCost = true
			}
		}
		var sum tally
		timelines := 0
		for _, us := range files {
			sort.SliceStable(us, func(i, j int) bool { return us[i].At.Before(us[j].At) })
			t := analyze(us, prices)
			timelines++
			sum.rebuildTokens += t.rebuildTokens
			sum.rebuildCost += t.rebuildCost
			sum.breaks += t.breaks
			if t.breaks > 0 && (sum.shortest == 0 || t.shortest < sum.shortest) {
				sum.shortest = t.shortest
			}
			sum.longest = max(sum.longest, t.longest)
			sum.ttl = max(sum.ttl, t.ttl)
			sum.bigTokens += t.bigTokens
			sum.bigCost += t.bigCost
			sum.bigCalls += t.bigCalls
			if t.bigTokens > 0 {
				sum.peak = max(sum.peak, t.peak)
			}
			sum.jumpTokens += t.jumpTokens
			sum.jumpCost += t.jumpCost
			sum.steps += t.steps
			if t.biggest > sum.biggest {
				sum.biggest, sum.after = t.biggest, t.after
			}
			sum.union += t.union
			sum.unionCost += t.unionCost
			sum.known = sum.known || t.known
		}
		report(&s, sum)
		retried(&s, byCmd[k])
		// Never more than the session spent, whatever the findings claim.
		s.Waste, s.WasteCost = min(sum.union, s.Tokens), min(sum.unionCost, s.Cost)
		if len(s.Findings) > 0 {
			out = append(out, s)
		}
	}
	// The most wasted first; retries, which cost no known tokens, by how
	// many findings, then the newest.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Waste != out[j].Waste {
			return out[i].Waste > out[j].Waste
		}
		if len(out[i].Findings) != len(out[j].Findings) {
			return len(out[i].Findings) > len(out[j].Findings)
		}
		return out[i].Last.After(out[j].Last)
	})
	return out
}

// report turns a session's tally into its findings.
func report(s *Session, t tally) {
	if t.breaks >= 2 && t.rebuildTokens >= 50_000 || t.rebuildTokens >= 300_000 {
		gaps := span(t.shortest)
		if t.longest-t.shortest >= time.Minute {
			gaps = span(t.shortest) + " to " + span(t.longest)
		}
		brk := "breaks"
		if t.breaks == 1 {
			brk = "break"
		}
		s.add(Finding{Kind: Rebuilt, Tokens: t.rebuildTokens, Cost: t.rebuildCost, HasCost: t.known && t.rebuildCost > 0,
			Text:       fmt.Sprintf("wrote %s tokens of cache again after %d %s of %s: the cache lives %s", human(t.rebuildTokens), t.breaks, brk, gaps, span(t.ttl)),
			Suggestion: "After a break, /compact or start a new session from a short summary: a cold cache is written again in full."})
	}
	if t.bigTokens > 0 {
		s.add(Finding{Kind: BigContext, Tokens: t.bigTokens, Cost: t.bigCost, HasCost: t.known && t.bigCost > 0,
			Text:       fmt.Sprintf("the context grew to %s tokens and stayed over %s for %d calls, each re-reading what was above %s", human(t.peak), human(bigContext), t.bigCalls, human(reread)),
			Suggestion: "Compact earlier, or split the task: a long session pays for its whole history on every call."})
	}
	if t.steps > 0 && t.jumpTokens > 0 {
		text := fmt.Sprintf("one step added %s tokens to the context, re-read by the %d calls after it", human(t.biggest), t.after)
		if t.steps > 1 {
			text = fmt.Sprintf("%d steps each added over %s tokens to the context (the biggest %s), re-read until it was compacted", t.steps, human(bigStep), human(t.biggest))
		}
		s.add(Finding{Kind: Jump, Tokens: t.jumpTokens, Cost: t.jumpCost, HasCost: t.known && t.jumpCost > 0, Text: text,
			Suggestion: "Filter a big output before the agent reads it (grep, head, a narrower query), or have it write the output to a file."})
	}
}

// retried: the same command failing again and again, in a row: a failure
// after it passed again (red, green, red) is ordinary work.
func retried(s *Session, cmds []store.CommandRow) {
	sorted := append([]store.CommandRow(nil), cmds...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].At.Before(sorted[j].At) })
	streak, worst := map[string]int{}, map[string]int{}
	var order []string
	for _, c := range sorted {
		if c.Blocked || c.Failed == nil {
			continue // it never ran, or its end is not known
		}
		t := strings.Join(strings.Fields(c.Text), " ")
		if _, seen := worst[t]; !seen {
			order = append(order, t)
			worst[t] = 0
		}
		if *c.Failed {
			streak[t]++
			worst[t] = max(worst[t], streak[t])
		} else {
			streak[t] = 0
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return worst[order[i]] > worst[order[j]] })
	for i, t := range order {
		if i == maxEvidence || worst[t] < minRetries {
			break
		}
		s.add(Finding{Kind: Retried,
			Text:       fmt.Sprintf("ran `%s` %d times in a row, failing each time", cut(commands.Mask(t), 80), worst[t]),
			Suggestion: "Stop after the second failure and have it read the error and say why, before it runs the command again."})
	}
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}
