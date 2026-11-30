package services

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/overview"
)

func TestScanTellsTheWindowOnlyWhenSomethingChanged(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex"))
	t.Setenv("COPILOT_HOME", filepath.Join(dir, "copilot"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	tr := filepath.Join(claude, "projects", "p", "s.jsonl")
	os.MkdirAll(filepath.Dir(tr), 0o755)
	line := `{"type":"assistant","sessionId":"s","requestId":"r","timestamp":"2026-10-01T10:00:00Z","message":{"id":"m","model":"claude-opus-5-5","usage":{"input_tokens":5,"output_tokens":7}}}` + "\n"
	os.WriteFile(tr, []byte(line), 0o644)

	p := overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db"), Tap: filepath.Join(dir, "tap"), TapState: filepath.Join(dir, "ts"), Settings: filepath.Join(dir, "settings.json")}
	hub, err := overview.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	s := NewOverviewService(hub)
	n := 0
	s.emit = func() { n++ }

	s.scan(context.Background())
	if n != 1 {
		t.Fatalf("first scan with new data: %d events, want 1", n)
	}
	s.scan(context.Background())
	if n != 1 {
		t.Errorf("scan with nothing new: %d events, want still 1", n)
	}
	f, _ := os.OpenFile(tr, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"type":"assistant","sessionId":"s","requestId":"r2","timestamp":"2026-10-01T10:01:00Z","message":{"id":"m2","model":"claude-opus-5-5","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n")
	f.Close()
	s.scan(context.Background())
	if n != 2 {
		t.Errorf("scan after an append: %d events, want 2", n)
	}
}

func TestScanTellsTheWindowWhenAFileIsDeleted(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, "claude")
	t.Setenv("CLAUDE_CONFIG_DIR", claude)
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex"))
	t.Setenv("COPILOT_HOME", filepath.Join(dir, "copilot"))
	t.Setenv("HOME", filepath.Join(dir, "home"))
	tr := filepath.Join(claude, "projects", "p", "s.jsonl")
	os.MkdirAll(filepath.Dir(tr), 0o755)
	os.WriteFile(tr, []byte(`{"type":"assistant","sessionId":"s","requestId":"r","timestamp":"2026-10-01T10:00:00Z","message":{"id":"m","model":"x","usage":{"input_tokens":5}}}`+"\n"), 0o644)
	hub, _ := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db"), Tap: filepath.Join(dir, "tap"), TapState: filepath.Join(dir, "ts"), Settings: filepath.Join(dir, "settings.json")})
	defer hub.Close()
	s := NewOverviewService(hub)
	n := 0
	s.emit = func() { n++ }
	s.scan(context.Background())
	os.Remove(tr)
	s.scan(context.Background())
	if n != 2 {
		t.Errorf("events = %d, want 2 (the read, then the deletion)", n)
	}
}

func TestStatusShowsOnlyAScanThatTakesAWhile(t *testing.T) {
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		p    ingest.Progress
		want bool
	}{
		{ingest.Progress{}, false},
		{ingest.Progress{Running: true, Started: now.Add(-300 * time.Millisecond), Done: 10, Total: 1600}, false}, // a warm scan: gone before it is seen
		{ingest.Progress{Running: true, Started: now.Add(-3 * time.Second), Done: 812, Total: 1600}, true},
	} {
		if got := scanning(c.p, now); (got != nil) != c.want {
			t.Errorf("scanning(%+v) = %+v", c.p, got)
		}
	}
}
