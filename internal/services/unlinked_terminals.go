package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
)

// UnlinkedTerminal is a verified workspace terminal, not a conversation. In
// particular, Codex's shared daemon cannot tell us which thread a TUI displays.
// Its process TTY still identifies a screen that can be captured and opened.
type UnlinkedTerminal struct {
	ID      string    `json:"id"`
	Agent   string    `json:"agent"`
	Project string    `json:"project"`
	Pane    live.Pane `json:"pane"`
	process live.Live
	tty     string
}

func matchLiveConversations(procs []live.Proc, panes map[string]live.Pane, candidates []live.Candidate, sharedCodex bool) map[string]live.Live {
	if sharedCodex {
		// A shared-daemon TUI can switch threads without changing its PID, cwd
		// or original `resume` argv. Neither that argv nor the newest transcript
		// proves which conversation is on screen. Keep the physical target only.
		procs = slices.DeleteFunc(slices.Clone(procs), func(p live.Proc) bool { return p.Agent == "codex" })
	}
	return live.Match(procs, panes, candidates)
}

func unlinkedTerminals(procs []live.Proc, panes map[string]live.Pane, mapped map[string]live.Live) map[string]UnlinkedTerminal {
	claimed := map[live.Pane]bool{}
	for _, p := range mapped {
		if p.Pane != nil {
			claimed[*p.Pane] = true
		}
	}
	// Several processes may share a terminal (wrapper or nested CLI). Keep one
	// screen, anchored to the newest observed agent process on that TTY.
	byPane := map[live.Pane]live.Proc{}
	for _, p := range procs {
		pane, ok := panes[p.TTY]
		if !ok || p.TTY == "" || p.Start.IsZero() || p.PID <= 0 || claimed[pane] {
			continue
		}
		previous, exists := byPane[pane]
		if !exists || p.Start.After(previous.Start) || (p.Start.Equal(previous.Start) && p.PID > previous.PID) {
			byPane[pane] = p
		}
	}
	out := map[string]UnlinkedTerminal{}
	for pane, p := range byPane {
		identity, _ := json.Marshal([]any{pane, p.PID, p.Start})
		hash := sha256.Sum256(identity)
		id := hex.EncodeToString(hash[:16])
		out[id] = UnlinkedTerminal{ID: id, Agent: p.Agent, Project: p.Cwd, Pane: pane, tty: p.TTY, process: live.Live{PID: p.PID, Start: p.Start, Cwd: p.Cwd, Pane: &pane}}
	}
	return out
}

// cachedUnlinked returns the immutable map published by the last scan.
func (s *SessionsService) cachedUnlinked() (map[string]UnlinkedTerminal, error) {
	s.liveMu.RLock()
	defer s.liveMu.RUnlock()
	return s.unlinked, s.terminalError
}

// UnlinkedTerminals shares the background discovery cache. A failed workspace
// read is an error, never an empty list implying that all terminals have ended.
func (s *SessionsService) UnlinkedTerminals() ([]UnlinkedTerminal, error) {
	s.lives()
	terminals, err := s.cachedUnlinked()
	if err != nil {
		return nil, fmt.Errorf("could not read workspace terminals: %w", err)
	}
	rows := make([]UnlinkedTerminal, 0, len(terminals))
	for _, t := range terminals {
		rows = append(rows, t)
	}
	slices.SortFunc(rows, func(a, b UnlinkedTerminal) int {
		if a.Agent != b.Agent {
			return strings.Compare(a.Agent, b.Agent)
		}
		return strings.Compare(a.Pane.ID, b.Pane.ID)
	})
	return rows, nil
}

var errTerminalListBusy = errors.New("terminal list is busy; waiting for refresh")

func (s *SessionsService) unlinkedTarget(id string) (*live.Live, error) {
	if !s.liveMu.TryRLock() {
		return nil, errTerminalListBusy
	}
	unavailable := s.terminalError != nil || s.liveAt.IsZero() || time.Since(s.liveAt) > 15*time.Second
	t, ok := s.unlinked[id]
	s.liveMu.RUnlock()
	if unavailable {
		return nil, errors.New("terminal list is unavailable or stale; waiting for refresh")
	}
	if ok && (s.ws == nil || t.Pane.Socket != s.ws.Socket) {
		return nil, errors.New("terminal is outside this workspace")
	}
	if !ok || !live.SameProcessTTY(t.process.PID, t.process.Start, t.tty) {
		return nil, errors.New("terminal changed or ended; refresh the terminal list")
	}
	return &t.process, nil
}

func (s *SessionsService) UnlinkedTerminalSnapshot(id string) (TerminalSnapshot, error) {
	l, err := s.unlinkedTarget(id)
	if err != nil {
		return TerminalSnapshot{Unavailable: err.Error(), Busy: errors.Is(err, errTerminalListBusy)}, nil
	}
	return s.captureTerminal(l)
}

func (s *SessionsService) JumpUnlinkedTerminal(id string) error {
	l, err := s.unlinkedTarget(id)
	if err != nil {
		return err
	}
	// Reuse the bounded capture's before/after server, pane and process checks
	// immediately before selecting. No caller-supplied pane/socket reaches tmux.
	shot, err := s.captureTerminal(l)
	if err != nil {
		return err
	}
	if shot.Unavailable != "" {
		return errors.New(shot.Unavailable)
	}
	return s.ws.Select(l.Pane.ID)
}
