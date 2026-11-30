package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Andr0id88/hivemind/internal/recovery"
)

// RestartTerminal identifies a separate terminal and its current process without
// exposing command arguments. The workspace attachment is never a restart target.
type RestartTerminal struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Dir     string    `json:"dir"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
}

func (s *TerminalService) RestartTerminals() []RestartTerminal {
	s.wsTab.mu.Lock()
	attach := s.wsTab.id
	s.wsTab.mu.Unlock()
	result := []RestartTerminal{}
	for _, t := range s.mgr.List() {
		if t.ID != attach {
			result = append(result, RestartTerminal{t.ID, t.Title, t.Dir, t.PID, t.Started})
		}
	}
	return result
}

// CloseRestartTerminals closes only the exact set the user reviewed. It does not
// bypass build/update validation, unsaved-work checks or running-job guards.
func (s *TerminalService) CloseRestartTerminals(reviewed []RestartTerminal, confirmed bool) error {
	if !confirmed {
		return errors.New("confirm closing the listed terminals before restarting")
	}
	current := s.RestartTerminals()
	stale := errors.New("the open terminals changed; review the terminal list again before restarting")
	if len(current) != len(reviewed) {
		return stale
	}
	byID := make(map[string]RestartTerminal, len(reviewed))
	var ids []string
	for _, t := range reviewed {
		if _, exists := byID[t.ID]; exists {
			return stale
		}
		byID[t.ID] = t
		ids = append(ids, t.ID)
	}
	for _, t := range current {
		old, ok := byID[t.ID]
		if !ok || old.PID != t.PID || !old.Started.Equal(t.Started) {
			return stale
		}
	}
	closeTabs := func() {
		for _, id := range ids {
			s.mgr.Close(id)
		}
	}
	if s.recovery != nil {
		if err := s.recovery.closeTabsForRestart(ids, closeTabs); err != nil {
			return err
		}
	} else {
		closeTabs()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return s.mgr.WaitClosed(ctx, ids)
}

func (s *RecoveryService) closeTabsForRestart(ids []string, closeTabs func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.invalid {
		return errors.New("saved workspace needs recovery before closing terminals for restart")
	}
	next := s.snap
	next.Entries = slices.DeleteFunc(slices.Clone(s.snap.Entries), func(e recovery.Entry) bool {
		return slices.Contains(ids, e.Tab) && s.tabs[e.Tab] != "" && s.tabs[e.Tab] == e.ID
	})
	// Save before closing: a failed write must leave both terminals and saved
	// recovery intact. Hold the capture lock until closure to prevent re-saving them.
	if err := s.saveLocked(next); err != nil {
		return fmt.Errorf("could not remove terminals from saved workspace; nothing was closed: %w", err)
	}
	closeTabs()
	for _, id := range ids {
		delete(s.tabs, id)
	}
	return nil
}
