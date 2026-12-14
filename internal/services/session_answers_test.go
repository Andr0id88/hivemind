package services

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestAnswerSearchOnlyReturnsSessionsThatCanOpen(t *testing.T) {
	hub, dir := agyHub(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	events := []agent.Event{
		agent.Prompt{Agent: "codex", Session: "s", Key: "p", Project: dir, At: at, Text: "review"},
		agent.Answer{Agent: "codex", Session: "s", Key: "a", Project: dir, At: at.Add(time.Minute), Text: "result"},
		// A headless run can have a stored answer but no prompt of its own.
		agent.Answer{Agent: "opencode", Session: "s", Key: "b", Project: dir, At: at.Add(time.Hour), Text: "result"},
	}
	if err := hub.Store.Apply("fixture", storeState(), events); err != nil {
		t.Fatal(err)
	}
	svc := NewSessionsService(hub)
	svc.liveAt, svc.liveMap = time.Now(), map[string]live.Live{}
	hits, err := svc.SearchContent("result", "", 1, "", "answers")
	if err != nil || len(hits) != 1 {
		t.Fatalf("search returned %+v, %v", hits, err)
	}
	detail, err := svc.Get(hits[0].Agent, hits[0].Session)
	if err != nil || detail.Agent != "codex" {
		t.Fatalf("opening best hit %+v returned %+v, %v", hits[0], detail, err)
	}
}

func TestSessionDetailUsesSameLastActivityAsList(t *testing.T) {
	hub, dir := agyHub(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	end := at.Add(time.Hour)
	events := []agent.Event{
		agent.Prompt{Agent: "codex", Session: "s", Key: "p", Project: dir, At: at, Text: "review"},
		agent.Usage{Agent: "codex", Session: "s", Key: "u", Project: dir, At: end, Output: 10},
	}
	if err := hub.Store.Apply("fixture", storeState(), events); err != nil {
		t.Fatal(err)
	}
	svc := NewSessionsService(hub)
	svc.liveAt, svc.liveMap = time.Now(), map[string]live.Live{}
	rows, err := svc.List("", 10)
	if err != nil || len(rows) != 1 || !rows[0].Last.Equal(end) {
		t.Fatalf("list returned %+v, %v", rows, err)
	}
	detail, err := svc.Get("codex", "s")
	if err != nil || !detail.Last.Equal(end) {
		t.Fatalf("last activity in detail = %v, want %v, err = %v", detail.Last, end, err)
	}
}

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
	svc.liveAt, svc.liveMap = time.Now(), map[string]live.Live{}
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
