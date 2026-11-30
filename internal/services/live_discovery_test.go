package services

import (
	"errors"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
)

func TestDaemonDiscoveryKeepsHonestPartialSnapshot(t *testing.T) {
	s := &SessionsService{}
	now := time.Now()
	root := live.Live{PID: 20, Discovery: "codex-daemon", RuntimeState: "active"}
	claude := live.Live{PID: 10, Pane: &live.Pane{ID: "%1"}}
	first := map[string]live.Live{"claude/c": claude}
	s.mergeDaemon(first, live.DaemonSnapshot{Available: true, Sessions: map[string]live.Live{"codex/root": root}}, nil, now)
	if len(first) != 2 || first["codex/root"].Pane != nil || s.discovery.Stale || !s.discovery.Limited {
		t.Fatalf("first discovery = %+v, %+v", first, s.discovery)
	}
	failed := map[string]live.Live{"claude/c": claude}
	s.mergeDaemon(failed, live.DaemonSnapshot{Available: true}, errors.New("read failed"), now.Add(time.Second))
	if len(failed) != 2 || !failed["codex/root"].Stale || failed["claude/c"].Stale || !s.discovery.Stale || s.discovery.Error == "" || !s.discovery.ObservedAt.Equal(now) {
		t.Fatalf("failed read lost last known/partial results = %+v, %+v", failed, s.discovery)
	}
	if first["codex/root"].Stale {
		t.Fatal("failure mutated previously returned snapshot")
	}
	// An explicit direct terminal match wins over cached daemon metadata.
	direct := map[string]live.Live{"codex/root": {PID: 30, Pane: &live.Pane{ID: "%9"}}}
	s.mergeDaemon(direct, live.DaemonSnapshot{Available: true, Sessions: map[string]live.Live{"codex/root": root}}, nil, now.Add(2*time.Second))
	if direct["codex/root"].PID != 30 || direct["codex/root"].Stale || s.discovery.Stale || s.discovery.Error != "" {
		t.Fatalf("direct match overwritten = %+v, %+v", direct, s.discovery)
	}
	// A successful empty observation removes retained sessions after their turn.
	ended := map[string]live.Live{"claude/c": claude}
	s.mergeDaemon(ended, live.DaemonSnapshot{Available: true, Sessions: map[string]live.Live{}}, nil, now.Add(3*time.Second))
	if len(ended) != 1 || s.discovery.Stale {
		t.Fatalf("ended root stayed live = %+v", ended)
	}
}

func TestDaemonInitialFailureHasNoSuccessfulObservation(t *testing.T) {
	s := &SessionsService{}
	m := map[string]live.Live{}
	s.mergeDaemon(m, live.DaemonSnapshot{}, errors.New("identity unreadable"), time.Now())
	if s.discovery.Error == "" || !s.discovery.Stale || !s.discovery.ObservedAt.IsZero() || len(m) != 0 {
		t.Fatalf("initial error looked successful: %+v, %+v", m, s.discovery)
	}
}
