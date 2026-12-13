package analytics

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"path/filepath"
	"testing"
	"time"
)

func TestWeeklyBudgetsScopeCostForecastAndReset(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	start, end := BudgetWeek(now)
	if start.Format("2006-01-02") != "2026-11-02" || end.Format("2006-01-02") != "2026-11-09" {
		t.Fatal(start, end)
	}
	events := []agent.Event{
		agent.Usage{Agent: "claude", Key: "before", Project: "/work/app", At: start.Add(-time.Second), Input: 9999999},
		agent.Usage{Agent: "codex", Key: "first", Project: "/work/app", At: start.Add(time.Hour), Input: 100, CacheRead: 90000},
		agent.Usage{Agent: "codex", Key: "second", Project: "/work/tree/sub", At: start.Add(25 * time.Hour), Input: 500, Output: 50, CacheWrite: 50},
		agent.Usage{Agent: "claude", Key: "nested", Project: "/work/app/nested", At: start.Add(time.Hour), Input: 200},
		agent.Usage{Agent: "claude", Key: "priced", Project: "/work/cost", At: start.Add(time.Hour), Model: "claude-haiku-4-5", Input: 1000000},
		agent.Usage{Agent: "codex", Key: "unpriced", Project: "/work/cost", At: start.Add(25 * time.Hour), Model: "claude-haiku-4-5", Input: 1000000},
		agent.Usage{Agent: "codex", Key: "future", Project: "/work/app", At: now.Add(time.Hour), Input: 9999999},
	}
	if err := st.Apply("fixture", store.FileState{}, events); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]userconfig.Budget{"/work/app": {Tokens: 1000}, "/work/app/nested": {Tokens: 1000}, "/work/cost": {USD: 2}, "/work/empty": {Tokens: 100}}
	ts := []tasks.Task{{Repo: "/work/app", Worktree: "/work/tree"}}
	r, err := BuildBudgets(st, ts, cfg, now, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Repositories) != 4 {
		t.Fatalf("%+v", r)
	}
	a := r.Repositories[0]
	if a.Used != 700 || !a.Forecast.Enough || !a.Warning || a.Reached {
		t.Fatalf("token forecast %+v", a)
	}
	c := r.Repositories[2]
	if c.Used != 1 || c.UnpricedCalls != 1 || c.Warning {
		t.Fatalf("cost %+v", c)
	}
	low := map[string]userconfig.Budget{"/work/cost": {USD: 0.5}}
	reached, _ := BuildBudgets(st, ts, low, now, "")
	if !reached.Repositories[0].Reached || !reached.Repositories[0].Warning || reached.Repositories[0].UsedPct != 200 {
		t.Fatalf("reached %+v", reached)
	}
	if r.Repositories[3].Forecast.Enough || r.Repositories[3].Used != 0 {
		t.Fatalf("empty %+v", r.Repositories[3])
	}
	scoped, err := BuildBudgets(st, ts, cfg, now, "/work/tree")
	if err != nil || len(scoped.Repositories) != 2 {
		t.Fatalf("scope %+v %v", scoped, err)
	}
	reset, _ := BuildBudgets(st, ts, cfg, end, "")
	if reset.Repositories[0].Used != 0 || reset.Repositories[0].Warning {
		t.Fatal("week did not reset")
	}
	short, _ := BuildBudgets(st, ts, cfg, start.Add(2*time.Hour), "")
	if short.Repositories[0].Forecast.Enough {
		t.Fatal("predicted with too little history")
	}
	st.Close()
	if _, err := BuildBudgets(st, ts, cfg, now, ""); err == nil {
		t.Fatal("failed read hidden")
	}
}

func TestBudgetCalendarWeekDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Oslo")
	if err != nil {
		t.Fatal(err)
	}
	a, b := BudgetWeek(time.Date(2026, 3, 29, 12, 0, 0, 0, loc))
	if a.Weekday() != time.Monday || b.Sub(a) != 167*time.Hour {
		t.Fatal(a, b)
	}
}

func TestOpencodeNeverCountsAsUnpricedInBudgets(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)
	start, _ := BudgetWeek(now)
	ev := agent.Usage{Agent: "opencode", Key: "o", Project: "/work/cost", At: start.Add(time.Hour), Model: "claude-haiku-4-5", Input: 1000000}
	if err := st.Apply("fixture", store.FileState{}, []agent.Event{ev}); err != nil {
		t.Fatal(err)
	}
	r, err := BuildBudgets(st, nil, map[string]userconfig.Budget{"/work/cost": {USD: 2}}, now, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Repositories) != 1 || r.Repositories[0].UnpricedCalls != 0 || r.Repositories[0].Used != 0 {
		t.Fatalf("%+v", r.Repositories)
	}
}
