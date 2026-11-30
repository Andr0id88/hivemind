package services

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAnswerSearchScopePromptMaskAndRevisions(t *testing.T) {
	dir := t.TempDir()
	h, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	events := []agent.Event{
		agent.Prompt{Agent: "codex", Key: "p", Session: "s", Project: "/repo/app", At: at, Text: "explain cache token=secret-value"},
		agent.Answer{Agent: "codex", Key: "a", Session: "s", Project: "/repo/app", At: at.Add(time.Second), Text: "cache uses WAL token=secret-answer"},
		agent.Answer{Agent: "claude", Key: "a", Session: "s", Project: "/repo/other", At: at.Add(time.Second), Text: "cache unrelated"},
	}
	if err = h.Store.Apply("fixture", store.FileState{}, events); err != nil {
		t.Fatal(err)
	}
	svc := NewSessionsService(h)
	for _, tc := range []struct {
		mode  string
		count int
	}{{"prompts", 1}, {"answers", 1}, {"both", 2}} {
		hits, err := svc.SearchContent("cache", "", 20, "/repo/app", tc.mode)
		if err != nil || len(hits) != tc.count {
			t.Fatalf("%s: %+v %v", tc.mode, hits, err)
		}
		for _, hit := range hits {
			if strings.Contains(hit.Text, "secret-") || strings.Contains(hit.Prompt, "secret-") {
				t.Fatal("secret exposed", hit)
			}
			if hit.Kind == "answer" && !strings.Contains(hit.Prompt, "explain cache") {
				t.Fatal("missing related prompt", hit)
			}
		}
	}
	if _, err = svc.SearchContent("cache", "", 10, "", "unknown"); err == nil {
		t.Fatal("accepted unknown mode")
	}
	a := events[1].(agent.Answer)
	a.Text = "cache uses XYZ token=secret-answer"
	if err = h.Store.Apply("fixture", store.FileState{}, []agent.Event{a}); err != nil {
		t.Fatal(err)
	}
	hits, err := svc.SearchContent("'XYZ", "", 20, "", "answers")
	if err != nil || len(hits) != 1 {
		t.Fatalf("same-length revision not indexed: %+v %v", hits, err)
	}
	if err = h.Store.ResetFile("fixture"); err != nil {
		t.Fatal(err)
	}
	hits, err = svc.SearchContent("cache", "", 20, "", "both")
	if err != nil || len(hits) != 0 {
		t.Fatalf("reset retained answers: %+v %v", hits, err)
	}
}

func TestAnswerIndexCapsAtUTF8Boundary(t *testing.T) {
	dir := t.TempDir()
	h, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "cache.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	a := agent.Answer{Agent: "codex", Key: "a", Session: "s", Text: strings.Repeat("ø", agent.MaxAnswerText), At: time.Now()}
	if err = h.Store.Apply("fixture", store.FileState{}, []agent.Event{a}); err != nil {
		t.Fatal(err)
	}
	rows, err := h.Store.AllAnswers()
	if err != nil || len(rows) != 1 || len(rows[0].Text) > agent.MaxAnswerText || strings.ContainsRune(rows[0].Text, '�') {
		t.Fatalf("cap: %+v %v", rows, err)
	}
}
