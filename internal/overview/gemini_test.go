package overview

import (
	"context"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

// Gemini keeps no limits locally: its overview names no source and says
// why, and counts the turns typed today instead.
func TestGeminiHasNoQuotaButTodaysTurns(t *testing.T) {
	h := testHub(t)
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.Local)
	events := []agent.Event{
		agent.Prompt{Agent: "gemini", Key: "c1/0", Session: "c1", Project: "/work/repo", At: now.Add(-time.Hour), Text: "first"},
		agent.Prompt{Agent: "gemini", Key: "c1/2", Session: "c1", Project: "/work/repo", At: now.Add(-30 * time.Minute), Text: "second"},
		agent.Prompt{Agent: "gemini", Key: "c2/0", Session: "c2", Project: "/work/other", At: now.Add(-10 * time.Minute), Text: "elsewhere"},
		agent.Prompt{Agent: "gemini", Key: "old/0", Session: "old", Project: "/work/repo", At: now.AddDate(0, 0, -1), Text: "yesterday"},
		agent.Prompt{Agent: "gemini", Key: "auto/0", Session: "auto", Project: "/work/repo", At: now.Add(-time.Minute), Text: "a sub-agent", Automated: true},
		agent.Prompt{Agent: "claude", Key: "x", Session: "x", Project: "/work/repo", At: now.Add(-time.Minute), Text: "not gemini"},
		agent.Usage{Agent: "gemini", Key: "c1/gen/1", Session: "c1", Project: "/work/repo", Model: "gemini-test-model", At: now.Add(-time.Hour), Input: 100, Output: 20},
	}
	if err := h.Store.Apply("fixture", store.FileState{}, events); err != nil {
		t.Fatal(err)
	}
	ov, err := h.Build(context.Background(), now, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var g Agent
	for _, a := range ov.Agents {
		if a.ID == "gemini" {
			g = a
		}
	}
	if g.QuotaFrom != "not available" || g.QuotaReason != "Gemini does not report limits locally" || len(g.Windows) != 0 {
		t.Errorf("gemini quota = %q, %q, %v", g.QuotaFrom, g.QuotaReason, g.Windows)
	}
	if g.Today.Turns != 3 || g.Today.Tokens != 120 || g.Today.Sessions != 1 {
		t.Errorf("gemini today = %+v", g.Today)
	}
	scoped, err := h.BuildProject(context.Background(), now, nil, nil, "/work/repo")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range scoped.Agents {
		if a.ID == "gemini" && a.Today.Turns != 2 {
			t.Errorf("project turns = %d", a.Today.Turns)
		}
		if a.ID == "claude" && (a.QuotaReason != "" || a.QuotaFrom != "statusline tap") {
			t.Errorf("claude quota changed: %+v", a)
		}
	}
}
