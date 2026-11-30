package services

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/store"
	"strings"
	"testing"
	"time"
)

func TestInstallHealthRetainsFormatWarningAcrossCleanUnchangedScan(t *testing.T) {
	s, _ := healthFixture(t)
	t.Setenv("PATH", t.TempDir())
	if e := s.hub.Store.Apply("fixture", store.FileState{Diagnostics: agent.FormatStats{Agent: "codex", Malformed: 3, Unknown: 2}}, nil); e != nil {
		t.Fatal(e)
	}
	s.overview.scanned = time.Now()
	s.overview.report = &ingest.Report{Agents: []ingest.AgentReport{{ID: "codex", Files: 1, Read: 0, Skipped: 0}}}
	row := healthItem(t, s.Get(), "files-codex")
	if row.Status != "warn" || !strings.Contains(row.Detail, "Persistent cache diagnostics") || !strings.Contains(row.Detail, "2 unrecognized") || !strings.Contains(row.Detail, "3 malformed") {
		t.Fatal(row)
	}
	if e := s.hub.Store.ResetFile("fixture"); e != nil {
		t.Fatal(e)
	}
	row = healthItem(t, s.Get(), "files-codex")
	if row.Status != "ok" {
		t.Fatal("deleted source warning retained", row)
	}
}

// Known records Hivemind does not read (Gemini's other step types) are
// said in the detail, with no warning.
func TestInstallHealthNamesUnreadRecordsWithoutWarning(t *testing.T) {
	s, _ := healthFixture(t)
	t.Setenv("PATH", t.TempDir())
	if e := s.hub.Store.Apply("fixture", store.FileState{Diagnostics: agent.FormatStats{Agent: "gemini", Lines: 9, Parsed: 4, Unread: 3}}, nil); e != nil {
		t.Fatal(e)
	}
	s.overview.scanned = time.Now()
	s.overview.report = &ingest.Report{Agents: []ingest.AgentReport{{ID: "gemini", Files: 1, Read: 1}}}
	row := healthItem(t, s.Get(), "files-gemini")
	if row.Status != "ok" || strings.Contains(row.Detail, "Persistent cache diagnostics") || !strings.Contains(row.Detail, "3 known records of a kind Hivemind does not read") {
		t.Fatal(row)
	}
}
