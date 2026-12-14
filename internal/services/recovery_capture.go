package services

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/store"
)

// observations uses the existing conservative session matcher. Ambiguous
// processes are left without an ID; recovery never guesses the newest chat.
func (s *RecoveryService) observations() (map[string]live.Proc, error) {
	var rows []store.SessionInfo
	if s.hub != nil {
		var err error
		rows, err = s.hub.Store.Sessions("", 1000)
		if err != nil {
			return nil, fmt.Errorf("could not read workspace sessions: %w", err)
		}
	}
	return matchSessions(live.Scan(), rows), nil
}

// matchedByFolder reports whether recovery may take an agent's conversation
// id from live.Match's single-session-in-the-folder match. Not for
// Antigravity: its id is stored only when certain, from
// a source tied to the process itself. That source is live.Proc.Session,
// which live.Scan fills for agy from the presence lock that process holds
// and which is kept as it is (live.Match never matches agy by folder
// either). Without it, recovery offers ContinueLatest. opencode is matched
// by folder like the others, as a fallback: a terminal Hivemind starts names
// its session on the command line (opencode --session), which live.Scan
// reads, and a resumed one does too.
func matchedByFolder(agentID string) bool { return agentID != "gemini" }

// matchSessions is procs by terminal, each with the conversation id read from
// the process or, where allowed, matched to one stored session.
func matchSessions(procs []live.Proc, rows []store.SessionInfo) map[string]live.Proc {
	var candidates []live.Candidate
	for _, r := range rows {
		if matchedByFolder(r.Agent) {
			candidates = append(candidates, live.Candidate{Agent: r.Agent, ID: r.ID, Project: r.Project, Last: r.LastPrompt})
		}
	}
	matched := live.Match(procs, nil, candidates)
	for key, v := range matched {
		for i := range procs {
			if procs[i].PID == v.PID {
				_, procs[i].Session, _ = strings.Cut(key, "/")
			}
		}
	}
	byTTY := map[string]live.Proc{}
	for _, p := range procs {
		if p.TTY != "" {
			byTTY[p.TTY] = p
		}
	}
	return byTTY
}

func (s *RecoveryService) captureLocked() {
	// Snapshot launch identities before listing live processes. Only these
	// identities are eligible for expiry, never launches racing with the scan.
	s.t.metadataMu.Lock()
	metadata := maps.Clone(s.t.metadata)
	s.t.metadataMu.Unlock()
	panes, server, err := s.t.ws.RecoveryPanes()
	if err != nil {
		s.captureErr = err
		return
	}
	byTTY, err := s.observations()
	if err != nil {
		s.captureErr = err
		return
	}
	s.captureErr = nil
	next := s.snap
	next.Entries = []recovery.Entry{}
	// Unselected/unavailable items are never erased by a successful partial save.
	for _, e := range s.snap.Entries {
		if e.Pending {
			next.Entries = append(next.Entries, e)
		}
	}
	for _, p := range panes {
		key := "pane:" + server + ":" + p.ID
		launchInfo := metadata[key]
		delete(metadata, key)
		var old recovery.Entry
		for _, e := range s.snap.Entries {
			if matchesRecoveryPane(e, p, server) {
				old = e
				break
			}
		}
		if old.Pending {
			continue
		}
		e := old
		if e.ID == "" {
			e.ID = recoveryID()
		}
		if e.Group == "" {
			e.Group = fmt.Sprintf("%s/%d", server, p.Window)
			e.SourcePane = p.ID
		}
		partial := slices.ContainsFunc(s.snap.Entries, func(peer recovery.Entry) bool { return peer.Pending && peer.Group == e.Group })
		if !partial {
			e.SourcePane, e.SourceLayout, e.Group = p.ID, p.Layout, fmt.Sprintf("%s/%d", server, p.Window)
		}
		e.Pane, e.Server, e.Window, e.Index, e.Layout = p.ID, server, p.Window, p.Index, p.Layout
		e.Title, e.Dir, e.Active, e.WindowActive = p.WindowName, p.Dir, p.Active, p.WindowActive
		if e.Dir == "" {
			e.Dir = old.Dir
		}
		e.Kind, e.Conversation, e.AgentPID = "interrupted", "", 0
		if slices.Contains([]string{"sh", "bash", "zsh", "fish", "dash", "ksh"}, p.Command) {
			e.Kind = "shell"
		}
		if pr, ok := byTTY[p.TTY]; ok {
			e.Kind, e.Conversation, e.AgentPID = pr.Agent, pr.Session, pr.PID
			if e.Conversation == "" && old.Kind == pr.Agent && old.AgentPID == pr.PID {
				e.Conversation = old.Conversation
			}
		}
		if r := launchInfo; r.PID != 0 && r.PID == p.PID && (e.Kind == r.Kind || e.Kind == "interrupted") && e.Conversation == "" {
			e.Kind, e.Conversation = r.Kind, r.Resume
		}
		// A recovery launch has a known ID before /proc observes its agent.
		if p.Recovery == old.ID && old.Conversation != "" && e.Conversation == "" && (e.Kind == old.Kind || p.Dead || (old.AgentPID == 0 && (e.Kind == "interrupted" || e.Kind == "shell"))) {
			e.Kind, e.Conversation = old.Kind, old.Conversation
		}
		// A pane continued on the agent's latest conversation keeps its kind
		// and still no id: the next recovery offers the same explicit choice.
		// Until the agent has started, its login shell is the pane's command
		// (a slow machine): that is the launch under way, not a shell.
		if p.Recovery == old.ID && old.Conversation == "" && len(launch.Continue(old.Kind, "").Argv) > 0 &&
			(e.Kind == "interrupted" || (e.Kind == "shell" && old.ContinuedLatest)) {
			e.Kind = old.Kind
		}
		e.Pending, e.Problem = p.Dead, ""
		if p.Dead {
			e.Problem = "The restored process exited. Its terminal contains the error; remove this item when resolved."
		}
		next.Entries = append(next.Entries, e)
	}
	s.t.wsTab.mu.Lock()
	attach := s.t.wsTab.id
	s.t.wsTab.mu.Unlock()

	for _, t := range s.t.mgr.List() {
		r, known := metadata[t.ID]
		delete(metadata, t.ID)
		if t.ID == attach {
			continue
		}
		id := s.tabs[t.ID]
		if id == "" {
			id = recoveryID()
			s.tabs[t.ID] = id
		}
		if slices.ContainsFunc(next.Entries, func(e recovery.Entry) bool { return e.ID == id }) {
			continue
		}
		e := recovery.Entry{ID: id, Tab: t.ID, Title: t.Title, Dir: t.Dir, Kind: "interrupted"}
		// A tab continued on its agent's latest conversation keeps saying so.
		e.ContinuedLatest = slices.ContainsFunc(s.snap.Entries, func(old recovery.Entry) bool { return old.ID == id && old.ContinuedLatest })
		if known {
			e.Kind, e.Conversation = r.Kind, r.Resume
		}
		tty, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/0", t.PID))
		if pr, ok := byTTY[tty]; ok {
			e.Kind, e.AgentPID = pr.Agent, pr.PID
			if pr.Session != "" {
				e.Conversation = pr.Session
			}
			if pr.Cwd != "" {
				e.Dir = pr.Cwd
			}
		}
		if e.Conversation == "" {
			for _, old := range s.snap.Entries {
				if old.ID == e.ID && old.Kind == e.Kind && old.AgentPID != 0 && old.AgentPID == e.AgentPID {
					e.Conversation = old.Conversation
					break
				}
			}
		}
		next.Entries = append(next.Entries, e)
	}
	// Entries left in the copy belong to closed tabs or vanished panes.
	// A failed listing above must leave all launch metadata intact.
	if len(metadata) > 0 {
		s.t.metadataMu.Lock()
		for key, old := range metadata {
			if s.t.metadata[key] == old {
				delete(s.t.metadata, key)
			}
		}
		s.t.metadataMu.Unlock()
	}
	// An agent which fails to launch remains recoverable even when its PTY
	// disappears before the next observation. Closing a tab explicitly forgets it.
	for _, old := range s.snap.Entries {
		// Losing the server between captures must not erase conversations.
		// Closing a pane on a surviving server still removes that pane.
		lostAgent := old.Pane != "" && old.Server != server && (old.Conversation != "" || old.ContinuedLatest)
		lostTab := old.Tab != "" && s.tabs[old.Tab] == old.ID
		if (lostAgent || lostTab) && !old.Pending && !slices.ContainsFunc(next.Entries, func(e recovery.Entry) bool { return e.ID == old.ID }) {
			old.Pending = true
			old.Problem = "The terminal process exited. Retry the saved conversation or remove it."
			next.Entries = append(next.Entries, old)
		}
	}

	// Stable order prevents a hash change on every process scan.
	slices.SortStableFunc(next.Entries, func(a, b recovery.Entry) int { return strings.Compare(a.ID, b.ID) })
	_ = s.saveLocked(next)
}
