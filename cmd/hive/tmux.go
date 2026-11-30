package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
)

// One Dark's warning and danger, for tmux. The agents' letters and colours
// are the registry's.
var (
	warnColour = "#e5c07b"
	hotColour  = "#e06c75"
)

// segment is one short line for a status bar: each agent's tightest quota
// window, and how many agents are waiting for me. A window that has reset
// since it was seen is left out (its number is known to be wrong), and one
// that is not live is marked ~. tmux adds tmux colour codes.
func segment(ov overview.Overview, waiting int, tmux bool) string {
	paint := func(colour, s string) string {
		if !tmux || colour == "" {
			return s
		}
		return "#[fg=" + colour + "]" + s + "#[default]"
	}
	var parts []string
	for _, a := range ov.Agents {
		var tight *overview.Window
		for i, w := range a.Windows {
			if w.Unlimited || w.State == quota.Reset || w.State == quota.Unknown {
				continue
			}
			if tight == nil || w.UsedPct > tight.UsedPct {
				tight = &a.Windows[i]
			}
		}
		if tight == nil {
			continue
		}
		info, ok := agent.Lookup(a.ID)
		if !ok { // only registered agents; never text from data
			continue
		}
		letter := info.Letter
		// Floored and clamped, and coloured by the number shown: 99.6 is
		// not 100% (used up), and 89.6 is not yet red.
		used := min(max(math.Floor(tight.UsedPct), 0), 100)
		pct := fmt.Sprintf("%.0f%%", used)
		if tight.State != quota.Live {
			pct = "~" + pct
		}
		colour := ""
		switch {
		case used >= 90:
			colour = hotColour
		case used >= 75:
			colour = warnColour
		}
		parts = append(parts, paint(info.Colour, letter)+" "+paint(colour, pct))
	}
	if waiting > 0 {
		// Words, not an emoji: tmux and the terminal can disagree on a wide
		// glyph's width, and the character after it is drawn over.
		parts = append(parts, paint(warnColour, fmt.Sprintf("%d waiting", waiting)))
	}
	return strings.Join(parts, " ")
}

// statusLine prints the segment from the cache as it is. tmux runs it every
// status-interval, so it never scans, never asks a binary its version, and
// opens the cache read-only: with no cache, or one from another version of
// Hivemind (between an update and the app's restart), it prints nothing,
// and changes nothing. The numbers are as fresh as the app's last scan.
func statusLine(c *call, tmux bool) error {
	h, err := overview.OpenReadOnly(c.paths)
	if err != nil {
		return nil // nothing to show is not an error a status bar should print
	}
	defer h.Close()
	ov, err := h.Build(context.Background(), time.Now(), nil, nil)
	if err != nil {
		return nil
	}
	waiting := 0
	if items, err := waitingNow(h); err == nil {
		for _, it := range items {
			if it.NeedsYou() {
				waiting++
			}
		}
	}
	if s := segment(ov, waiting, tmux); s != "" {
		fmt.Fprintln(c.out, s)
	}
	return nil
}

// waitingNow is running(h) without tmux panes: they only say where a
// session is, and asking tmux from inside tmux's own status job every tick
// costs a client and a round trip for nothing.
func waitingNow(h *overview.Hub) ([]attention.Item, error) {
	recent, err := h.Store.Sessions("", 200)
	if err != nil {
		return nil, err
	}
	var cands []live.Candidate
	for _, r := range recent {
		cands = append(cands, live.Candidate{Agent: r.Agent, ID: r.ID, Project: r.Project, Last: r.LastPrompt})
	}
	return attention.Collect(h.Store, live.Match(live.Scan(), nil, cands), time.Now(), false, h.Paths.Data), nil
}
