package services

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestInboxContextChangesEmitWithoutChangingAgentActivity(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 11, 3, 2, 0, 0, 0, time.UTC)
	path := filepath.Join(root, "s.jsonl")
	write := func(tokens string) {
		t.Helper()
		line := `{"type":"event_msg","timestamp":"2026-11-03T01:59:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":` + tokens + `},"model_context_window":128000}}}`
		if err := os.WriteFile(path, []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("64000")
	if err = st.Apply(path, store.FileState{}, []agent.Event{agent.Usage{Agent: "codex", Key: "u", Session: "s", At: now}}); err != nil {
		t.Fatal(err)
	}
	rows := []attention.Item{{Agent: "codex", Session: "s", StartedAt: now.Add(-time.Hour), Status: attention.Status{State: attention.Working}}}
	s, _, _, emits := inbox(t, &rows)
	s.hub = &overview.Hub{Store: st, Paths: overview.Paths{Tap: filepath.Join(root, "tap")}}
	s.refresh(now)
	got := s.Get()
	if len(got) != 1 || got[0].Context == nil || got[0].Context.Tokens == nil || *got[0].Context.Tokens != 64000 {
		t.Fatalf("rows=%+v", got)
	}
	before := *emits
	write("96000")
	s.refresh(now.Add(time.Second))
	if *emits != before+1 {
		t.Fatal("context changed without inbox refresh event")
	}
	before = *emits
	s.refresh(now.Add(2 * time.Second))
	if *emits != before {
		t.Fatal("unchanged context emitted on every poll")
	}
	os.Remove(path)
	s.refresh(now.Add(3 * time.Second))
	if got = s.Get(); got[0].Context.Error == "" || got[0].Context.Tokens != nil {
		t.Fatalf("read failure should show unavailable, got %+v", got[0].Context)
	}
}
