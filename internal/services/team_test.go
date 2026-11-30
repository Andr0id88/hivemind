package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/team"
)

type historyWorkspace struct {
	team.Workspace
	server   string
	selected string
}

func (w *historyWorkspace) ServerID() string         { return w.server }
func (w *historyWorkspace) Select(pane string) error { w.selected = pane; return nil }
func TestTeamOpenRejectsPaneIDsFromAnOlderTmuxServer(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(data, "teams", "team-test")
	os.MkdirAll(dir, 0700)
	record := team.Team{ID: "team-test", Dir: "/project", Server: "old", Members: []team.Member{{Role: "lead", Agent: "codex", Pane: "%0"}, {Role: "quality", Agent: "codex", Pane: "%1"}}}
	b, _ := json.Marshal(record)
	os.WriteFile(filepath.Join(dir, "team.json"), b, 0600)
	ws := &historyWorkspace{server: "new"}
	svc := TeamService{launcher: team.Launcher{Data: data, WS: ws}}
	if _, err := svc.OpenPane(record.ID, "lead"); err == nil || ws.selected != "" {
		t.Fatal("selected reused pane ID in new server")
	}
	ws.server = "old"
	got, err := svc.OpenPane(record.ID, "lead")
	if err != nil || got != "/project" || ws.selected != "%0" {
		t.Fatal("could not reopen original pane", err)
	}
}

func TestTeamReportPreviewSnapshotsValidatedBytes(t *testing.T) {
	data := t.TempDir()
	dir := filepath.Join(data, "teams", "team-test")
	os.MkdirAll(dir, 0700)
	record := team.Team{ID: "team-test", Dir: "/project", Members: []team.Member{{Role: "lead", Agent: "codex"}, {Role: "quality", Agent: "codex"}}}
	b, _ := json.Marshal(record)
	os.WriteFile(filepath.Join(dir, "team.json"), b, 0600)
	os.WriteFile(filepath.Join(dir, "quality.md"), []byte("# Original report"), 0600)
	svc := TeamService{launcher: team.Launcher{Data: data}}
	set, err := svc.PreviewReport(record.ID, "quality.md")
	if err != nil {
		t.Fatal(err)
	}
	original, err := svc.Report(record.ID, "quality.md")
	if err != nil || set.Hash == "" || set.Hash != original.Hash {
		t.Fatal("preview acknowledgment must identify the displayed bytes", set.Hash, err)
	}
	os.WriteFile(filepath.Join(dir, "quality.md"), []byte("# Changed report"), 0600)
	if err := svc.MarkReviewed(record.ID, "quality.md", set.Hash); err == nil {
		t.Fatal("marked a changed report read using the preview's stale hash")
	}
	viewer := PreviewService{dir: filepath.Join(data, "previews")}
	html, err := viewer.Doc(set.ID, 0)
	if err != nil || !strings.Contains(html, "Original report") || strings.Contains(html, "Changed report") {
		t.Fatal("preview was not a durable snapshot", html, err)
	}
}
