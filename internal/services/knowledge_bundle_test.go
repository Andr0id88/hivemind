package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/knowledge"
	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
	"github.com/Andr0id88/hivemind/internal/onesource"
)

func bundleService(t *testing.T) *KnowledgeService {
	t.Helper()
	dir := t.TempDir()
	home := agent.Homes{Home: dir, Claude: filepath.Join(dir, "claude"), Codex: filepath.Join(dir, "codex"), Copilot: filepath.Join(dir, "copilot")}
	sources := filepath.Join(dir, "config", "instructions")
	os.MkdirAll(sources, 0700)
	return &KnowledgeService{library: &knowledge.Library{Homes: home, Sources: sources, Data: filepath.Join(dir, "data"), Engine: &onesource.Engine{State: filepath.Join(dir, "data", "state.json")}}}
}
func TestKnowledgeBundleImmutableExportExclusiveAndExpiry(t *testing.T) {
	s := bundleService(t)
	sc, _ := s.library.Scope("global")
	os.WriteFile(sc.Source, []byte("Reviewed rules"), 0600)
	p, e := s.PreviewBundleExport("global", knowledge.BundleSelection{Instructions: true})
	if e != nil {
		t.Fatal(e)
	}
	os.WriteFile(sc.Source, []byte("Changed after preview"), 0600)
	path := filepath.Join(s.library.Homes.Home, "backup.zip")
	if _, e = s.SaveBundleExport(p.Token, path); e != nil {
		t.Fatal(e)
	}
	raw, _ := os.ReadFile(path)
	b, e := knowledgebundle.Decode(raw)
	if e != nil || string(b.Files[0].Data) != "Reviewed rules" {
		t.Fatal("snapshot mutated", e)
	}
	st, _ := os.Stat(path)
	if st.Mode().Perm() != 0600 {
		t.Fatal("public archive")
	}
	if _, e = s.SaveBundleExport(p.Token, filepath.Join(s.library.Homes.Home, "second.zip")); e == nil {
		t.Fatal("token replayed")
	}
	p, e = s.PreviewBundleExport("global", knowledge.BundleSelection{Instructions: true})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveBundleExport(p.Token, path); e == nil {
		t.Fatal("existing archive overwritten")
	}
	again, _ := os.ReadFile(path)
	if string(raw) != string(again) {
		t.Fatal("archive changed")
	}
	p, e = s.PreviewBundleExport("global", knowledge.BundleSelection{Instructions: true})
	if e != nil {
		t.Fatal(e)
	}
	snapshot := s.bundles[p.Token]
	snapshot.created = time.Now().Add(-16 * time.Minute)
	s.bundles[p.Token] = snapshot
	if _, e = s.SaveBundleExport(p.Token, filepath.Join(s.library.Homes.Home, "expired.zip")); e == nil {
		t.Fatal("expired snapshot saved")
	}
}
func TestKnowledgeBundleRestorePreservesRecoveryAndStaleTokenCannotRetry(t *testing.T) {
	s := bundleService(t)
	sc, _ := s.library.Scope("global")
	os.WriteFile(sc.Source, []byte("Current rules"), 0600)
	d, e := onesource.ReadDocument(sc.Source)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.RememberDraft("global", d, "Unsaved editor draft"); e != nil {
		t.Fatal(e)
	}
	b, e := knowledgebundle.Build("global", []knowledgebundle.File{{Path: "instructions/source.md", Data: []byte("Restored rules")}}, nil, true)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := knowledgebundle.Encode(b)
	path := filepath.Join(s.library.Homes.Home, "import.zip")
	os.WriteFile(path, raw, 0600)
	p, e := s.PreviewBundleRestore(path, knowledge.BundleMapping{Scope: "global"})
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(strings.Join(p.Warnings, " "), "1 restored files have recovery drafts") {
		t.Fatal("draft warning missing")
	}
	os.WriteFile(path, []byte("archive changed"), 0600) // exact inspected bytes, no reread
	r, e := s.ApplyBundleRestore(p.Token)
	if e != nil || !r.Complete {
		t.Fatal(r, e)
	}
	recovered, e := s.RecoveryDrafts()
	if e != nil || len(recovered.Drafts) != 1 || recovered.Drafts[0].Text != "Unsaved editor draft" {
		t.Fatal("recovery discarded", e)
	}
	view, e := s.CompareDraft(recovered.Drafts[0].ID)
	if e != nil || !view.Conflict {
		t.Fatal("restored disk did not surface conflict", e)
	}
	if _, e = s.ApplyBundleRestore(p.Token); e == nil {
		t.Fatal("restore token replayed")
	}
}
