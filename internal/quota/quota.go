// Package quota turns quota observations into what the UI says about them:
// how fresh the last one is, how far through its window we are, and whether
// the current pace runs out before the reset.
//
// Agents only report quota while they run, so every number here is "last
// observed". The states exist to never show an old number as a current one.
package quota

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// State is how much an observation can be trusted now.
type State string

const (
	Unknown State = "unknown" // never observed
	Live    State = "live"    // observed within LiveFor
	Stale   State = "stale"   // older, but its window has not reset
	Reset   State = "reset"   // its window has reset since: the number is known to be wrong
)

// LiveFor is how recent an observation must be to count as live.
const LiveFor = 5 * time.Minute

func StateOf(q *agent.Quota, now time.Time) State {
	switch {
	case q == nil:
		return Unknown
	case !q.ResetsAt.IsZero() && !now.Before(q.ResetsAt):
		return Reset
	case now.Sub(q.ObservedAt) <= LiveFor:
		return Live
	default:
		return Stale
	}
}

var windowLen = regexp.MustCompile(`(?:^|\s)(\d+)([mhd])(?:\s|$)`)

// Length is a window's duration from its name ("5h", "7d", "7d Opus",
// "gpt-reserve · 7d"), or 0 for windows whose length is not in the name
// (Copilot's monthly ones).
func Length(window string) time.Duration {
	// A per-model window's length is after the family ("Foo 1m · 7d" is 7d).
	if i := strings.LastIndex(window, " · "); i >= 0 {
		window = window[i+len(" · "):]
	}
	m := windowLen.FindStringSubmatch(window)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	unit := map[string]time.Duration{"m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
	return time.Duration(n) * unit
}

// Pace is the fraction of the window that has passed, 0..1, or -1 when the
// window's length or reset is unknown.
func Pace(window string, resetsAt, now time.Time) float64 {
	l := Length(window)
	if l == 0 || resetsAt.IsZero() {
		return -1
	}
	start := resetsAt.Add(-l)
	f := float64(now.Sub(start)) / float64(l)
	return min(max(f, 0), 1)
}

// Outlook is the burn-rate forecast for one window.
type Outlook struct {
	Enough      bool      // enough data to say anything
	PerHour     float64   // percentage points per hour
	Exhausts    time.Time // when 100 % is reached at this pace
	BeforeReset bool      // Exhausts is before the window resets
}

// MinSpan is the least time the snapshots must cover before a slope means
// anything. Longer windows need proportionally more: half an hour of a burst
// says something about a 5-hour window and nothing about a 7-day one.
const MinSpan = 10 * time.Minute

// spanFraction of the window's length is the other lower bound on the span.
const spanFraction = 20

func minSpan(window string) time.Duration {
	return max(MinSpan, Length(window)/spanFraction)
}

// Forecast fits a line through the snapshots of the current window -- those
// sharing the newest snapshot's reset time -- and projects when it reaches
// 100 %. snaps must be oldest first.
func Forecast(snaps []agent.Quota, now time.Time) Outlook {
	if len(snaps) == 0 {
		return Outlook{}
	}
	cur := snaps[len(snaps)-1]
	var xs, ys []float64
	for _, s := range snaps {
		if s.ResetsAt.Equal(cur.ResetsAt) {
			xs = append(xs, s.ObservedAt.Sub(cur.ObservedAt).Hours())
			ys = append(ys, s.UsedPct)
		}
	}
	if len(xs) < 2 || -xs[0] < minSpan(cur.Window).Hours() {
		return Outlook{}
	}
	slope := leastSquares(xs, ys)
	if slope <= 0 {
		return Outlook{}
	}
	left := 100 - cur.UsedPct
	at := cur.ObservedAt.Add(time.Duration(left / slope * float64(time.Hour)))
	return Outlook{
		Enough:      true,
		PerHour:     slope,
		Exhausts:    at,
		BeforeReset: !cur.ResetsAt.IsZero() && at.Before(cur.ResetsAt),
	}
}

func leastSquares(xs, ys []float64) float64 {
	n := float64(len(xs))
	var sx, sy, sxx, sxy float64
	for i := range xs {
		sx += xs[i]
		sy += ys[i]
		sxx += xs[i] * xs[i]
		sxy += xs[i] * ys[i]
	}
	d := n*sxx - sx*sx
	if d == 0 {
		return 0
	}
	return (n*sxy - sx*sy) / d
}
