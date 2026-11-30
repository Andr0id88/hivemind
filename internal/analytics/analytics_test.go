package analytics

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

var now = time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

func seeded(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m := int64(1_000_000)
	evs := []agent.Event{
		agent.Prompt{Agent: "claude", Key: "p1", Session: "s1", Project: "/home/u/hivemind", At: now.Add(-2 * time.Hour), Text: "build the analytics view"},
		agent.Usage{Agent: "claude", Key: "a", Session: "s1", Project: "/home/u/hivemind", Model: "claude-opus-5-5", At: now.Add(-2*time.Hour + time.Minute),
			Input: m, Output: m / 10, CacheRead: 9 * m},
		agent.Usage{Agent: "claude", Key: "b", Session: "s1", Project: "/home/u/hivemind", Model: "claude-haiku-4-5", At: now.Add(-time.Hour), Input: m / 10},
		agent.Usage{Agent: "codex", Key: "c", Session: "x", Project: "/home/u/dotfiles", Model: "gpt-5.5-codex", At: now.Add(-3 * time.Hour), Input: 2 * m, Output: m},
		// Outside a 7-day window.
		agent.Usage{Agent: "claude", Key: "old", Session: "s0", Project: "/home/u/old", Model: "claude-opus-5-5", At: now.AddDate(0, 0, -20), Input: 5 * m},
	}
	if err := st.Apply("f", store.FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestBuild(t *testing.T) {
	r, err := Build(seeded(t), 7, now)
	if err != nil {
		t.Fatal(err)
	}
	// Ordered by tokens: dotfiles (3M) before hivemind (1.2M), whatever the cost.
	if len(r.ByProject) != 2 || r.ByProject[0].Key != "/home/u/dotfiles" {
		t.Fatalf("by project = %+v", r.ByProject)
	}
	hm := r.ByProject[1]
	// opus: 1M in $4 + 0.1M out $2 + 9M read $1.80 = $7.80; haiku 0.1M in $0.10.
	if hm.Cost < 7.899 || hm.Cost > 7.901 || hm.Calls != 2 || hm.Sessions != 1 {
		t.Errorf("hivemind = %+v; want $7.90 over 2 calls, 1 session", hm)
	}
	if hm.CacheHitPct < 89 || hm.CacheHitPct > 89.2 { // 9M read of 10.1M input side
		t.Errorf("cache hit %.2f%%, want ~89.1%%", hm.CacheHitPct)
	}
	df := r.ByProject[0]
	if df.Cost != 0 || df.Unpriced != 3_000_000 {
		t.Errorf("codex project = %+v; want no cost and 3M unpriced tokens", df)
	}
	if len(r.TopCalls) == 0 || r.TopCalls[0].Model != "claude-opus-5-5" || r.TopCalls[0].Prompt != "build the analytics view" {
		t.Errorf("top call = %+v; want the opus call with its prompt", r.TopCalls)
	}
	var claude *Group
	for i := range r.ByAgent {
		if r.ByAgent[i].Key == "claude" {
			claude = &r.ByAgent[i]
		}
	}
	if claude == nil || claude.Calls != 2 {
		t.Errorf("by agent = %+v; the 20-day-old call must be outside the period", r.ByAgent)
	}
}

func TestMarkdown(t *testing.T) {
	r, _ := Build(seeded(t), 7, now)
	md := Markdown(r)
	for _, want := range []string{"# Hivemind report", "hivemind", "$7.90", "API-equivalent", "2026-09-25", "Codex"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
}

func TestLabelDisambiguates(t *testing.T) {
	all := []string{"/r/nova-center/web", "/r/orderbot/web", "/r/hivemind"}
	if got := Label("/r/nova-center/web", all); got != "nova-center/web" {
		t.Errorf("duplicate base: %q", got)
	}
	if got := Label("/r/hivemind", all); got != "hivemind" {
		t.Errorf("unique base: %q", got)
	}
}

func TestMarkdownNamesCallsWithoutADirectory(t *testing.T) {
	r := Report{Days: 7, TopCalls: []Call{{Model: "claude-opus-5-5", Priced: true, Cost: 1}}}
	if md := Markdown(r); strings.Contains(md, " · . · ") || !strings.Contains(md, "(unknown directory)") {
		t.Errorf("markdown:\n%s", md)
	}
}

func TestScopedReportKeepsTotalsAndExportInOneProject(t *testing.T) {
	st := seeded(t)
	r, err := BuildProject(st, 7, now, "/home/u/hivemind")
	if err != nil || len(r.ByProject) != 1 || len(r.ByAgent) != 1 || r.Total.Calls != 2 {
		t.Fatalf("scoped report: %+v %v", r, err)
	}
	if strings.Contains(Markdown(r), "dotfiles") {
		t.Fatal("export escaped scope")
	}
	empty, err := BuildProject(st, 7, now, "/home/u/hive")
	if err != nil || empty.Total.Calls != 0 {
		t.Fatal("prefix matched sibling", err)
	}
}
