package overview

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/store"
)

func testHub(t *testing.T) *Hub {
	t.Helper()
	dir := t.TempDir()
	p := Paths{Data: dir, Cache: filepath.Join(dir, "cache.db"), Tap: filepath.Join(dir, "tap.jsonl"),
		TapState: filepath.Join(dir, "tap-state.json"), Settings: filepath.Join(dir, "settings.json")}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "no-claude"))
	t.Setenv("CODEX_HOME", filepath.Join(dir, "no-codex"))
	t.Setenv("COPILOT_HOME", filepath.Join(dir, "no-copilot"))
	t.Setenv("HOME", filepath.Join(dir, "home")) // Antigravity's ~/.gemini
	h, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.Close() })
	return h
}

func TestBuild(t *testing.T) {
	h := testHub(t)
	now := time.Date(2026, 9, 30, 12, 32, 0, 0, time.Local)
	reset := now.Add(146 * time.Minute)
	evs := []agent.Event{
		agent.Quota{Agent: "claude", Window: "5h", ObservedAt: now.Add(-30 * time.Minute), UsedPct: 50, ResetsAt: reset},
		agent.Quota{Agent: "claude", Window: "5h", ObservedAt: now.Add(-time.Minute), UsedPct: 62, ResetsAt: reset},
		agent.Quota{Agent: "codex", Window: "7d", ObservedAt: now.Add(-3 * time.Hour), UsedPct: 30, ResetsAt: now.Add(-time.Hour)},
		agent.Usage{Agent: "claude", Key: "a", Session: "s1", Project: "/p", At: now.Add(-time.Hour), Input: 100, Output: 50, CacheRead: 900},
		agent.Usage{Agent: "claude", Key: "b", Session: "s1", At: now.AddDate(0, 0, -20), Input: 1},
	}
	if err := h.Store.Apply("f", store.FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	ov, err := h.Build(context.Background(), now, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ov.Agents) != len(agent.IDs) {
		t.Fatalf("%d agents", len(ov.Agents))
	}
	cl := ov.Agents[0]
	if len(cl.Windows) != 1 || cl.Windows[0].State != quota.Live || !cl.Windows[0].Forecast.BeforeReset {
		t.Errorf("claude windows = %+v", cl.Windows)
	}
	if cl.Today.Tokens != 150 || cl.Today.CacheReadPct != 90 {
		t.Errorf("claude today = %+v, want 150 tokens, 90%% cache reads", cl.Today)
	}
	cx := ov.Agents[1]
	if cx.Windows[0].State != quota.Reset || cx.Windows[0].Forecast.Enough {
		t.Errorf("codex window = %+v; want reset, no forecast", cx.Windows[0])
	}
	if len(ov.Daily) != Days || ov.Daily[Days-1].Date != "2026-09-30" || ov.Daily[Days-1].Tokens["claude"] != 150 {
		t.Errorf("daily = %+v", ov.Daily)
	}
	if len(ov.Recent) != 1 || ov.Recent[0].Project != "/p" {
		t.Errorf("recent = %+v", ov.Recent)
	}
}

func TestUnprobedIsNotNotFound(t *testing.T) {
	h := testHub(t)
	ov, err := h.Build(context.Background(), time.Now(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range ov.Agents {
		if a.Probed {
			t.Errorf("%s marked probed with no probe result", a.ID)
		}
	}
	ov, _ = h.Build(context.Background(), time.Now(), map[string]agent.Probe{"claude": {Found: true}}, nil)
	if !ov.Agents[0].Probed || !ov.Agents[0].Found {
		t.Errorf("claude = %+v; want probed and found", ov.Agents[0])
	}
}

func TestOldPerModelLimitsAreHidden(t *testing.T) {
	h := testHub(t)
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	evs := []agent.Event{
		agent.Quota{Agent: "codex", Window: "7d", ObservedAt: now.Add(-time.Hour), UsedPct: 8, ResetsAt: now.Add(48 * time.Hour)},
		// Used months ago and reset since: not worth a line.
		agent.Quota{Agent: "codex", Window: "Spark · 5h", ObservedAt: now.AddDate(0, -7, 0), ResetsAt: now.AddDate(0, -7, 0).Add(5 * time.Hour)},
		// Used last week, reset since: still shown.
		agent.Quota{Agent: "codex", Window: "gpt-reserve · 7d", ObservedAt: now.AddDate(0, 0, -8), ResetsAt: now.AddDate(0, 0, -1)},
	}
	if err := h.Store.Apply("f", store.FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	ov, _ := h.Build(context.Background(), now, nil, nil)
	var names []string
	for _, w := range ov.Agents[1].Windows {
		names = append(names, w.Name)
	}
	if strings.Join(names, ",") != "7d,gpt-reserve · 7d" {
		t.Errorf("codex windows = %v", names)
	}
}

func TestProjectScopesUsageBeforeLimitsButKeepsAccountQuota(t *testing.T) {
	h := testHub(t)
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.Local)
	// SQL wildcard characters are literal directory names, and a sibling with
	// the same prefix must not count as a descendant.
	project := "/work/app_%"
	events := []agent.Event{
		agent.Quota{Agent: "claude", Window: "5h", ObservedAt: now.Add(-time.Minute), UsedPct: 62, ResetsAt: now.Add(time.Hour)},
		agent.Usage{Agent: "claude", Key: "root", Session: "main", Project: project, At: now.Add(-2 * time.Hour), Input: 100, Output: 50, CacheRead: 900},
		agent.Usage{Agent: "claude", Key: "child", Session: "child", Project: project + "/ui", At: now.Add(-time.Hour), Input: 20, Output: 5, CacheWrite: 5},
		agent.Usage{Agent: "claude", Key: "yesterday", Session: "main", Project: project, At: now.AddDate(0, 0, -1), Input: 40},
		agent.Usage{Agent: "claude", Key: "sibling", Session: "sibling", Project: project + "-other", At: now, Input: 4000},
		agent.Usage{Agent: "claude", Key: "wildcard", Session: "wildcard", Project: "/work/appXYZ", At: now, Input: 4000},
		agent.Usage{Agent: "claude", Key: "unknown", Session: "unknown", At: now, Input: 7},
	}
	for i := range 12 {
		events = append(events, agent.Usage{Agent: "claude", Key: fmt.Sprint(i), Session: fmt.Sprint(i), Project: "/other", At: now.Add(-time.Duration(i) * time.Minute), Input: 1000})
	}
	if err := h.Store.Apply("fixture", store.FileState{}, events); err != nil {
		t.Fatal(err)
	}
	all, err := h.Build(context.Background(), now, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	scoped, err := h.BuildProject(context.Background(), now, nil, nil, project)
	if err != nil {
		t.Fatal(err)
	}
	got := scoped.Agents[0].Today
	if got.Tokens != 180 || got.Sessions != 2 || math.Abs(got.CacheReadPct-100*900.0/1025) > 0.001 {
		t.Fatalf("project today = %+v", got)
	}
	if !reflect.DeepEqual(scoped.Agents[0].Windows, all.Agents[0].Windows) || len(scoped.Agents[0].Windows) != 1 {
		t.Fatal("project selection changed account quota")
	}
	if len(scoped.Daily) != Days || scoped.Daily[Days-1].Tokens["claude"] != 180 || scoped.Daily[Days-2].Tokens["claude"] != 40 {
		t.Fatalf("project daily = %+v", scoped.Daily)
	}
	if len(scoped.Recent) != 2 || scoped.Recent[0].ID != "child" || scoped.Recent[1].ID != "main" || scoped.Recent[1].Tokens != 190 {
		t.Fatalf("project recent was limited before filtering: %+v", scoped.Recent)
	}
	empty, err := h.BuildProject(context.Background(), now, nil, nil, "/missing")
	if err != nil || len(empty.Recent) != 0 || empty.Agents[0].Today != (Today{}) {
		t.Fatalf("empty project = %+v, %v", empty, err)
	}
	for _, d := range empty.Daily {
		if len(d.Tokens) != 0 {
			t.Fatal("empty project inherited another project's chart", d)
		}
	}
	restored, err := h.BuildProject(context.Background(), now, nil, nil, "")
	if err != nil || !reflect.DeepEqual(restored, all) || all.Agents[0].Today.Tokens != 20187 {
		t.Fatal("All projects did not restore the full overview", err)
	}
}
