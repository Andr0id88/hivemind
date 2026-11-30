package services

import (
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/workspace"
	"testing"
	"time"
)

func TestTerminalSnapshotOnlyAcceptsTrustedMappedTargets(t *testing.T) {
	for _, mode := range []string{"missing", "unmapped", "foreign socket", "invalid pane"} {
		t.Run(mode, func(t *testing.T) {
			s := &SessionsService{ws: &workspace.Workspace{Socket: "fixture"}, liveAt: time.Now(), liveMap: map[string]live.Live{}}
			if mode != "missing" {
				p := &live.Pane{Socket: "fixture", ID: "%4"}
				if mode == "unmapped" {
					p = nil
				}
				if mode == "foreign socket" {
					p.Socket = "untrusted"
				}
				if mode == "invalid pane" {
					p.ID = ";new-window"
				}
				s.liveMap["claude/session"] = live.Live{PID: 1, Start: time.Now(), Pane: p}
			}
			got, err := s.TerminalSnapshot("claude", "session")
			if err != nil || got.Unavailable == "" || got.Text != "" {
				t.Fatalf("unexpected %+v %v", got, err)
			}
		})
	}
}

// Snapshot requests must never initiate live discovery: inbox's background
// refresh owns it. A cold/stale map and a busy shared DB/index mutex cannot
// delay previews or fan out unbounded tmux/process scans.
func TestTerminalSnapshotUsesOnlyFreshCachedMapping(t *testing.T) {
	for _, mode := range []string{"cold", "stale", "busy"} {
		t.Run(mode, func(t *testing.T) {
			s := &SessionsService{liveAt: time.Now(), liveMap: map[string]live.Live{}}
			if mode == "cold" {
				s.liveMap = nil
			}
			if mode == "stale" {
				s.liveAt = time.Now().Add(-time.Minute)
			}
			if mode == "busy" {
				s.mu.Lock()
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				got, err := s.TerminalSnapshot("claude", "session")
				if err != nil || got.Unavailable == "" || got.Text != "" {
					t.Errorf("expected explicit unavailable snapshot: %+v %v", got, err)
				}
			}()
			select {
			case <-done:
				if mode == "busy" {
					s.mu.Unlock()
				}
			case <-time.After(250 * time.Millisecond):
				if mode == "busy" {
					s.mu.Unlock()
				}
				t.Fatal("snapshot waited for discovery or the shared index mutex")
			}
		})
	}
}

func TestTerminalSnapshotBoundsSaturatedRequestQueue(t *testing.T) {
	for i := 0; i < cap(thumbnailSlots); i++ {
		thumbnailSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(thumbnailSlots); i++ {
			<-thumbnailSlots
		}
	}()
	done := make(chan error, 1)
	s := &SessionsService{liveAt: time.Now(), liveMap: map[string]live.Live{"claude/session": {PID: 1, Pane: &live.Pane{ID: "%1"}}}}
	go func() { _, err := s.TerminalSnapshot("claude", "session"); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("saturated queue must return an explicit timeout error")
		}
	case <-time.After(2500 * time.Millisecond):
		t.Fatal("snapshot deadline did not cover waiting for a capture slot")
	}
}
