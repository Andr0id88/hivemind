package handover

import (
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// Readers of running processes and panes, replaced in tests.
var (
	scanProcs = live.Scan
	listPanes = func(ws *workspace.Workspace) ([]workspace.Pane, error) { return ws.Panes() }
	pollEvery = time.Second
)

// FindConversation names the conversation the partner in pane runs, using
// the same conservative matching as workspace recovery: the ID its process
// reports, else the single session of that agent in its folder touched since
// it started. A new session can take a few seconds to be indexed, so it looks
// again until wait passes. Ambiguity or no match returns "": the caller then
// keeps the pane rather than guess.
func FindConversation(ws *workspace.Workspace, pane, agentID, dir string, since time.Time, candidates func() []live.Candidate, wait time.Duration) (string, error) {
	deadline := time.Now().Add(wait)
	for {
		id, err := findOnce(ws, pane, agentID, dir, since, candidates)
		if id != "" || err != nil || !time.Now().Before(deadline) {
			return id, err
		}
		time.Sleep(pollEvery)
	}
}

// PartnerOnPane reports the command tmux shows for pane while a process of
// agentID runs on its terminal. Agents classify by their process, not their
// pane command (Copilot runs as node), so closing checks both.
func PartnerOnPane(ws *workspace.Workspace, pane, agentID string, since time.Time) (string, bool) {
	panes, err := listPanes(ws)
	if err != nil {
		return "", false
	}
	for _, p := range panes {
		if p.ID != pane || p.TTY == "" {
			continue
		}
		for _, proc := range scanProcs() {
			if proc.TTY == p.TTY && proc.Agent == agentID && startedAfter(proc, since) {
				return p.Command, true
			}
		}
	}
	return "", false
}

// startedAfter allows two seconds for the ID's whole-second time and the
// clock-tick start time of a process.
func startedAfter(p live.Proc, since time.Time) bool {
	return !p.Start.Before(since.Add(-2 * time.Second))
}

func findOnce(ws *workspace.Workspace, pane, agentID, dir string, since time.Time, candidates func() []live.Candidate) (string, error) {
	panes, err := listPanes(ws)
	if err != nil {
		return "", err
	}
	tty := ""
	for _, p := range panes {
		if p.ID == pane {
			tty = p.TTY
		}
	}
	if tty == "" {
		return "", nil
	}
	procs := scanProcs()
	var partner *live.Proc
	for i := range procs {
		if procs[i].TTY == tty && procs[i].Agent == agentID && startedAfter(procs[i], since) {
			if procs[i].Cwd == "" {
				procs[i].Cwd = dir
			}
			partner = &procs[i]
		}
	}
	if partner == nil {
		return "", nil
	}
	if partner.Session != "" {
		return partner.Session, nil
	}
	// All processes take part, so two that could claim one session claim none.
	for key, l := range live.Match(procs, nil, candidates()) {
		if l.PID == partner.PID {
			_, id, _ := strings.Cut(key, "/")
			return id, nil
		}
	}
	return "", nil
}
