package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
)

func TestCorrectionsProposeDismissAndAdd(t *testing.T) {
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	claude := filepath.Join(home, ".claude")
	os.MkdirAll(claude, 0o755)
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("COPILOT_HOME", "")
	md := filepath.Join(claude, "CLAUDE.md")
	os.WriteFile(md, []byte("# Rules\n"), 0o644)
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	var evs []agent.Event
	for i, id := range []string{"s1", "s2"} {
		evs = append(evs,
			agent.Prompt{Agent: "claude", Key: id + "a", Session: id, Project: "/p", At: at.AddDate(0, 0, i), Text: "deploy it"},
			agent.Prompt{Agent: "claude", Key: id + "b", Session: id, Project: "/p", At: at.AddDate(0, 0, i).Add(time.Minute), Text: "no, don't run kubectl apply on mgmt"})
	}
	if err := hub.Store.Apply("f", storeState(), evs); err != nil {
		t.Fatal(err)
	}
	s := NewCorrectionsService(hub)
	ps, err := s.Proposals()
	if err != nil || len(ps) != 1 {
		t.Fatalf("proposals %+v %v", ps, err)
	}
	if ts := s.RuleTargets(); len(ts) != 1 || ts[0].Path != md {
		t.Fatalf("targets = %+v", ts)
	}
	pv, err := s.PreviewRule(md, ps[0].Rule)
	if err != nil || pv.Diff.Added != 1 || !strings.HasSuffix(pv.Text, ps[0].Rule+"\n") {
		t.Fatalf("preview %+v %v", pv, err)
	}
	if err := s.AddRule(md, ps[0].Rule, pv.Text); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(md); string(b) != pv.Text {
		t.Errorf("file = %q", b)
	}
	outside := filepath.Join(dir, "notes", "CLAUDE.md")
	os.MkdirAll(filepath.Dir(outside), 0o755)
	os.WriteFile(outside, []byte("x"), 0o644)
	if _, err := s.PreviewRule("/etc/passwd", "- x"); err == nil {
		t.Error("previewed outside the instructions files")
	}
	if err := s.Dismiss(ps[0].ID); err != nil {
		t.Fatal(err)
	}
	if ps, _ := NewCorrectionsService(hub).Proposals(); len(ps) != 0 {
		t.Errorf("a dismissed proposal came back: %+v", ps)
	}
	// A file named like an instructions file, but not one rules go to.
	if _, err := s.PreviewRule(outside, "- x"); err == nil {
		t.Error("previewed a file the page never offers")
	}
	// A broken dismissals file is an error, not a fresh start.
	os.WriteFile(filepath.Join(dir, "corrections.json"), []byte("{broken"), 0o600)
	if _, err := NewCorrectionsService(hub).Proposals(); err == nil {
		t.Error("a broken dismissals file read as empty")
	}
	if err := NewCorrectionsService(hub).Dismiss("x"); err == nil {
		t.Error("dismissed over a broken file")
	}
}
