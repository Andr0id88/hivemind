package overview

import (
	"context"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/store"
	"strings"
	"testing"
	"time"
)

func TestOverviewPersistentFormatWarningDoesNotBlameCurrentVersion(t *testing.T) {
	h := testHub(t)
	if e := h.Store.Apply("fixture", store.FileState{Diagnostics: agent.FormatStats{Agent: "codex", Unknown: 2, HadActivity: true, ZeroAfterPrior: true}}, nil); e != nil {
		t.Fatal(e)
	}
	for _, report := range []*ingest.Report{nil, {Agents: []ingest.AgentReport{{ID: "codex", Files: 1, Read: 0, Skipped: 0}}}} {
		ov, e := h.Build(context.Background(), time.Now(), map[string]agent.Probe{"codex": {Found: true, Version: "fixture-version"}}, report)
		if e != nil {
			t.Fatal(e)
		}
		found := false
		for _, a := range ov.Agents {
			if a.ID == "codex" {
				found = true
				if !strings.Contains(a.FormatWarning, "2 unrecognized") || !strings.Contains(a.FormatWarning, "Possible local format change") || strings.Contains(a.FormatWarning, "fixture-version") {
					t.Fatal(a)
				}
			}
		}
		if !found {
			t.Fatal("missing codex")
		}
	}
}
