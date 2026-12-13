// Package route picks the agent with the most room left for a run, from the
// Overview's own quota states.
//
// Room is the tightest limited window: an agent with 90% of its 5h window
// left but 10% of its 7d window has 10%. A reading that is stale or has reset
// since it was taken is unknown, never empty -- an agent is not skipped for a
// number known to be out of date. The tiers, best first: known room (20% or
// more, and not forecast to run out before the reset), unknown, known low,
// exhausted (under 2%).
package route

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/record"
)

// Tier orders candidates; lower is better.
type Tier int

const (
	Room        Tier = iota // known, comfortable
	Unknown                 // no current reading
	Low                     // known, under LowPct, or forecast to run out
	Exhausted               // known, under EmptyPct
	Unavailable             // not installed
)

func (t Tier) String() string {
	return [...]string{"room", "unknown", "low", "exhausted", "unavailable"}[t]
}

const (
	LowPct   = 20.0
	EmptyPct = 2.0
)

// Candidate is one agent's standing.
type Candidate struct {
	Agent     string  `json:"agent"`
	Name      string  `json:"name"`
	Tier      Tier    `json:"tier"`
	TierName  string  `json:"tierName"`
	Left      float64 `json:"left"` // percent left in the tightest window; 100 when unlimited
	Unlimited bool    `json:"unlimited"`
	Note      string  `json:"note"`
}

// Decision is the pick and why.
type Decision struct {
	Agent      string      `json:"agent"` // "" when nothing is available
	Why        string      `json:"why"`
	Candidates []Candidate `json:"candidates"`
	ByRecord   bool        `json:"byRecord,omitempty"` // picked for its track record over more room
}

func assess(a overview.Agent, available bool) Candidate {
	c := Candidate{Agent: a.ID, Name: a.Name}
	if !available {
		c.Tier, c.Note = Unavailable, "not installed"
		return c
	}
	var limited []overview.Window
	unlimited := false
	for _, w := range a.Windows {
		// A per-model limit binds only runs on that model; a run uses the
		// agent's default, so only the main limit decides.
		if strings.Contains(w.Name, " · ") {
			continue
		}
		if w.Unlimited {
			unlimited = true
		} else {
			limited = append(limited, w)
		}
	}
	if len(limited) == 0 {
		if unlimited {
			c.Tier, c.Left, c.Unlimited, c.Note = Room, 100, true, "unlimited plan"
		} else if why := agent.Why(a.ID, agent.CapQuota); why != "" {
			// It reports no limits at all: say why, not "not observed yet".
			c.Tier, c.Note = Unknown, why
		} else {
			c.Tier, c.Note = Unknown, "no quota observed yet"
		}
		return c
	}
	// Live windows are known; a stale or reset one is not. A known tight
	// window decides on its own; otherwise any unknown one makes the whole
	// agent unknown.
	c.Left = 101
	var tight overview.Window
	var unknown string
	var onPace bool // any live window forecast to run out before it resets
	for _, w := range limited {
		if w.State != quota.Live {
			if unknown == "" {
				what := "is stale"
				if w.State != quota.Stale {
					what = string(w.State) + " since it was last seen"
				}
				unknown = fmt.Sprintf("%s reading %s", w.Name, what)
			}
			continue
		}
		if w.Forecast.Enough && w.Forecast.BeforeReset {
			onPace = true
		}
		if left := 100 - w.UsedPct; left < c.Left {
			c.Left, tight = left, w
		}
	}
	if c.Left == 101 { // no live window at all
		c.Tier, c.Left, c.Note = Unknown, 0, unknown
		return c
	}
	switch {
	case c.Left < EmptyPct:
		c.Tier = Exhausted
	case c.Left < LowPct || onPace:
		c.Tier = Low
	case unknown != "":
		c.Tier, c.Note = Unknown, unknown+fmt.Sprintf("; %.0f%% of its %s window left", c.Left, tight.Name)
		return c
	default:
		c.Tier = Room
	}
	c.Note = fmt.Sprintf("%.0f%% of its %s window left", c.Left, tight.Name)
	if onPace {
		c.Note += ", but on pace to run out before it resets"
	}
	return c
}

// manual reports whether an agent is only started by an explicit choice.
func manual(id string) bool {
	a, _ := agent.Lookup(id)
	return a.Manual
}

// ManualNote is how a manual agent's candidate says it is never the pick.
const ManualNote = "starts only when chosen, never automatically"

// Pick chooses. available reports whether an agent's CLI is installed.
// A manual agent (agent.Info.Manual) is never the pick: it stays among the
// candidates, after every other agent, so callers that read the first
// candidate as the pick's standing still do.
func Pick(agents []overview.Agent, available func(string) bool) Decision {
	var cs []Candidate
	for _, a := range agents {
		c := assess(a, available(a.ID))
		c.TierName = c.Tier.String()
		if manual(a.ID) && c.Tier != Unavailable {
			c.Note = ManualNote + "; " + c.Note
		}
		cs = append(cs, c)
	}
	sort.SliceStable(cs, func(i, j int) bool {
		if mi, mj := manual(cs[i].Agent), manual(cs[j].Agent); mi != mj {
			return mj
		}
		if cs[i].Tier != cs[j].Tier {
			return cs[i].Tier < cs[j].Tier
		}
		return cs[i].Left > cs[j].Left
	})
	d := Decision{Candidates: cs}
	if len(cs) == 0 || cs[0].Tier == Unavailable || manual(cs[0].Agent) {
		d.Why = "no agent is installed"
		for _, c := range cs {
			if manual(c.Agent) && c.Tier != Unavailable {
				d.Why = fmt.Sprintf("no agent that can be chosen automatically is installed; %s %s", c.Name, ManualNote)
				break
			}
		}
		return d
	}
	best := cs[0]
	d.Agent = best.Agent
	switch best.Tier {
	case Room:
		d.Why = fmt.Sprintf("%s has the most room: %s", best.Name, best.Note)
	case Unknown:
		d.Why = fmt.Sprintf("no agent has known room; %s is unknown (%s), which is not the same as empty", best.Name, best.Note)
	default:
		var others []string
		for _, c := range cs[1:] {
			others = append(others, c.Name+": "+c.Note)
		}
		d.Why = fmt.Sprintf("every agent is low; %s has the most left (%s). %s", best.Name, best.Note, strings.Join(others, "; "))
	}
	return d
}

// Work is what a task is for, when known: its kind (record.Kind) and the
// repository's language.
type Work struct {
	Kind string `json:"kind"`
	Lang string `json:"lang"`
}

// Better is how much more often, as a share of tasks merged, another agent
// must have done this kind of work well to be picked over the one with the
// most room.
const Better = 0.25

// A no-history comparison needs stronger evidence than an established-record
// comparison: nine ended tasks and an exact merge ratio of at least eight ninths.
// These are local merge outcomes, not a calibrated measure of code quality.
const StrongMin = 9
const StrongNumerator = 8
const StrongDenominator = 9

func strongRequirement() string {
	return fmt.Sprintf("at least %d ended tasks and at least %d/%d merged", StrongMin, StrongNumerator, StrongDenominator)
}

// strongWithoutHistory may replace the quota pick only when both choices have
// current healthy quota. Unknown quota is deliberately insufficient here.
func strongWithoutHistory(d Decision, rec record.Record, w Work, lang string) (Decision, bool) {
	pc := d.Candidates[0] // Pick always puts its quota winner first.
	if pc.Tier != Room {
		return d, false
	}
	var best Candidate
	bm, bn := 0, 0
	for _, c := range d.Candidates {
		if c.Agent == d.Agent || c.Tier != Room || manual(c.Agent) {
			continue
		}
		m, n := rec.For(c.Agent, w.Kind, lang)
		if n < StrongMin || StrongDenominator*m < StrongNumerator*n {
			continue
		}
		// Equal outcome rates keep the quota advantage, then provider ID.
		// Sample size above the minimum is not an invented confidence weight.
		if bn == 0 || m*bn > bm*n || m*bn == bm*n && (c.Left > best.Left || c.Left == best.Left && c.Agent < best.Agent) {
			best, bm, bn = c, m, n
		}
	}
	if bn == 0 {
		return d, false
	}
	what := strings.TrimSpace(lang + " " + w.Kind)
	d.Why = fmt.Sprintf("%s: %s (%s); %s is the quota pick (%s) but has no ended %s tasks; both have known room, and the record exception requires %s", agent.DisplayName(best.Agent), record.Describe(bm, bn, w.Kind, lang), best.Note, agent.DisplayName(d.Agent), pc.Note, what, strongRequirement())
	d.Agent, d.ByRecord = best.Agent, true
	return d, true
}

func rate(m, n int) float64 { return float64(m) / float64(n) }

// better is whether m of n is at least Better (a quarter) over pm of pn, in
// whole numbers: 4 of 6 is exactly a quarter over 5 of 12, and counts.
func better(m, n, pm, pn int) bool { return 4*m*pn >= 4*pm*n+n*pn }

// PickFor is Pick, with each agent's track record for the work weighed next
// to quota: an agent with room (or unknown quota) whose record for this kind
// of work is clearly better than the quota pick's is picked instead, and
// the why says so. Comparing existing records needs record.Min ended tasks
// each. With zero matching history for the quota pick, the stronger exception
// above applies only when both choices have known healthy quota.
func PickFor(agents []overview.Agent, available func(string) bool, rec record.Record, w Work) Decision {
	d := Pick(agents, available)
	if d.Agent == "" || w.Kind == "" || w.Kind == "other" {
		return d
	}
	// In the repository's language when there is enough of it, else any.
	langs := []string{""}
	if w.Lang != "" {
		langs = []string{w.Lang, ""}
	}
	for _, lang := range langs {
		pm, pn := rec.For(d.Agent, w.Kind, lang)
		if pn < record.Min {
			if pn == 0 {
				if strong, ok := strongWithoutHistory(d, rec, w, lang); ok {
					return strong
				}
			}
			if lang == "" {
				if pn == 0 {
					d.Why += fmt.Sprintf("; no ended %s tasks for the quota pick; no alternative meets the no-history rule (%s, with both choices having known room)", w.Kind, strongRequirement())
				} else {
					d.Why += fmt.Sprintf("; the quota pick has only %d ended %s tasks; comparing existing records requires at least %d each", pn, w.Kind, record.Min)
				}
				return d
			}
			continue
		}
		best, bm, bn := "", 0, 0
		for _, c := range d.Candidates {
			if c.Agent == d.Agent || c.Tier > Unknown || manual(c.Agent) {
				continue
			}
			m, n := rec.For(c.Agent, w.Kind, lang)
			if n < record.Min || !better(m, n, pm, pn) {
				continue
			}
			if best == "" || rate(m, n) > rate(bm, bn) {
				best, bm, bn = c.Agent, m, n
			}
		}
		if best == "" {
			d.Why += fmt.Sprintf(" (its record: %s)", record.Describe(pm, pn, w.Kind, lang))
			return d
		}
		// Say what is true of quota too: "has more room" only when it does,
		// and the new pick's own standing (unknown is not empty).
		pick := d.Agent
		var pc, bc Candidate
		for _, c := range d.Candidates {
			switch c.Agent {
			case pick:
				pc = c
			case best:
				bc = c
			}
		}
		than := fmt.Sprintf("%s is the quota pick but %d of %d", agent.DisplayName(pick), pm, pn)
		if pc.Tier == Room && (bc.Tier > pc.Tier || bc.Left < pc.Left) {
			than = fmt.Sprintf("%s has more room but %d of %d", agent.DisplayName(pick), pm, pn)
		}
		d.Agent = best
		d.Why = fmt.Sprintf("%s: %s (%s); %s", agent.DisplayName(best), record.Describe(bm, bn, w.Kind, lang), bc.Note, than)
		d.ByRecord = true
		return d
	}
	return d
}
