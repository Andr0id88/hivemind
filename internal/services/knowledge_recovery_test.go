package services

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/knowledge"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"os"
	"path/filepath"
	"testing"
)

func TestKnowledgeRecoverySaveAndDiscard(t *testing.T) {
	dir := t.TempDir()
	home := agent.Homes{Home: dir, Claude: filepath.Join(dir, "claude"), Codex: filepath.Join(dir, "codex"), Copilot: filepath.Join(dir, "copilot")}
	if err := os.MkdirAll(home.Claude, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home.Claude, "CLAUDE.md")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	s := KnowledgeService{library: &knowledge.Library{Homes: home, Sources: filepath.Join(dir, "sources"), Data: filepath.Join(dir, "data"), Engine: &onesource.Engine{State: filepath.Join(dir, "data", "state.json")}}}
	d, err := s.Open("global", path)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RememberDraft("global", d, "unsaved"); err != nil {
		t.Fatal(err)
	}
	rows, err := s.RecoveryDrafts()
	if err != nil || len(rows.Drafts) != 1 {
		t.Fatal(rows, err)
	}
	if _, err = s.CompareDraft(rows.Drafts[0].ID); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Save("global", d, "unsaved"); err == nil {
		t.Fatal("stale save succeeded")
	}
	rows, _ = s.RecoveryDrafts()
	if len(rows.Drafts) != 1 {
		t.Fatal("failed save removed recovery")
	}
	current, err := s.Open("global", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Save("global", current, "unsaved"); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.RecoveryDrafts()
	if len(rows.Drafts) != 0 {
		t.Fatal("successful save left recovery")
	}
	if err = s.RememberDraft("global", current, "another unsaved"); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.RecoveryDrafts()
	if err = s.DiscardDraft(rows.Drafts[0].ID); err != nil {
		t.Fatal(err)
	}
	rows, _ = s.RecoveryDrafts()
	if len(rows.Drafts) != 0 {
		t.Fatal("discard did not remove entry")
	}
	content, _ := os.ReadFile(path)
	if string(content) != "unsaved" {
		t.Fatal("discard changed target")
	}
}
