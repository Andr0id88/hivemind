package services

import (
	"context"
	"errors"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/termthumb"
)

type TerminalSnapshot struct {
	termthumb.Screen
	CapturedAt  time.Time `json:"capturedAt"`
	Unavailable string    `json:"unavailable,omitempty"`
	Busy        bool      `json:"busy,omitempty"` // a transient cache conflict, not a lost target
}

// Bound simultaneous read-only tmux commands across all Overview cards/windows.
var thumbnailSlots = make(chan struct{}, 2)

// TerminalSnapshot resolves a session through the existing trusted live map.
// No caller-provided socket or target reaches tmux. Bytes stay in this RPC reply,
// never the event stream, logs, a file or a persistent preview collection.
func (s *SessionsService) TerminalSnapshot(agent, id string) (TerminalSnapshot, error) {
	if agent == "" || id == "" {
		return TerminalSnapshot{Unavailable: "Choose a running session"}, nil
	}
	// The inbox refreshes this trusted map in the background every three seconds.
	// Do not call lives here: discovery can block on tmux, /proc or storage. The
	// preview may skip a refresh while the next mapping is being published.
	if !s.liveMu.TryRLock() {
		return TerminalSnapshot{Busy: true, Unavailable: "Live session mapping is busy; waiting for refresh"}, nil
	}
	if s.liveMap == nil || s.liveAt.IsZero() || time.Since(s.liveAt) > 15*time.Second {
		s.liveMu.RUnlock()
		return TerminalSnapshot{Unavailable: "Live session mapping is stale; waiting for refresh"}, nil
	}
	l := liveOf(s.liveMap, agent, id)
	s.liveMu.RUnlock()
	return s.captureTerminal(l)
}

func (s *SessionsService) captureTerminal(l *live.Live) (TerminalSnapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	select {
	case thumbnailSlots <- struct{}{}:
		defer func() { <-thumbnailSlots }()
	case <-ctx.Done():
		return TerminalSnapshot{}, errors.New("terminal preview is busy; retry shortly")
	}
	if l == nil || l.Pane == nil {
		return TerminalSnapshot{Unavailable: "No connected terminal for this session"}, nil
	}
	// The live map only discovers these two servers. Keep that boundary explicit.
	socket := l.Pane.Socket
	if socket != "" && (s.ws == nil || socket != s.ws.Socket) {
		return TerminalSnapshot{Unavailable: "Terminal is outside this workspace"}, nil
	}
	base := []string{}
	if socket != "" {
		base = []string{"-L", socket}
	}
	screen, err := termthumb.Capture(ctx, l.Pane.ID, func(ctx context.Context, args ...string) (string, error) {
		return termthumb.Run(ctx, "tmux", append(append([]string{}, base...), args...))
	}, func(tty string) bool { return live.SameProcessTTY(l.PID, l.Start, tty) })
	if errors.Is(err, termthumb.ErrIdentity) {
		return TerminalSnapshot{Unavailable: "Terminal changed or ended; waiting for the live list"}, nil
	}
	if err != nil {
		return TerminalSnapshot{}, err
	}
	return TerminalSnapshot{Screen: screen, CapturedAt: time.Now()}, nil
}
