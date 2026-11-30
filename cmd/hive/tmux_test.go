package main

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/store"
)

func win(label string, pct float64, st quota.State) overview.Window {
	return overview.Window{Name: label, Label: label, UsedPct: pct, State: st}
}

func TestSegmentShowsEachAgentsTightestWindow(t *testing.T) {
	ov := overview.Overview{Agents: []overview.Agent{
		{ID: "claude", Windows: []overview.Window{win("5h", 42, quota.Live), win("7d", 71, quota.Live)}},
		{ID: "codex", Windows: []overview.Window{win("5h", 8, quota.Stale), win("7d", 99, quota.Reset)}}, // reset: known wrong
		{ID: "copilot", Windows: []overview.Window{{Name: "premium", Unlimited: true, State: quota.Live}}},
	}}
	if got := segment(ov, 0, false); got != "C 71% X ~8%" {
		t.Errorf("plain = %q", got)
	}
	if got := segment(ov, 2, false); got != "C 71% X ~8% 2 waiting" {
		t.Errorf("waiting = %q", got)
	}
	if got := segment(overview.Overview{}, 0, false); got != "" {
		t.Errorf("nothing known = %q", got)
	}
}

func TestSegmentColoursForTmux(t *testing.T) {
	ov := overview.Overview{Agents: []overview.Agent{
		{ID: "claude", Windows: []overview.Window{win("5h", 93, quota.Live)}},
		{ID: "codex", Windows: []overview.Window{win("5h", 80, quota.Live)}},
		{ID: "copilot", Windows: []overview.Window{win("m", 10, quota.Live)}},
	}}
	got := segment(ov, 1, true)
	for _, want := range []string{"#[fg=#d95926]C#[default] #[fg=#e06c75]93%#[default]", "#[fg=#199e70]X#[default] #[fg=#e5c07b]80%#[default]", "#[fg=#9085e9]P#[default] 10%", "#[fg=#e5c07b]1 waiting#[default]"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	// A # in text is tmux syntax: none may come from anything but the codes.
	if strings.Count(got, "#[") != 12 { // six spans, each opened and closed
		t.Errorf("format codes in %q", got)
	}
}

func TestStatusLineNeverScansOrCreatesACache(t *testing.T) {
	d := scratch(t)
	// No cache yet: nothing printed, success, and no cache made.
	out, errOut, code := hive(t, "status", "--tmux")
	if code != exitOK || out != "" || errOut != "" {
		t.Errorf("no cache: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("XDG_DATA_HOME"), "hivemind", "cache.db")); err == nil {
		t.Error("the status line made a cache")
	}
	// A transcript the cache has not read yet stays unread: no scan.
	claude := filepath.Join(d, "claude")
	os.MkdirAll(claude, 0o755)
	hive(t, "status", "--no-probe") // makes the cache, scanning nothing
	os.WriteFile(filepath.Join(claude, "history.jsonl"), []byte(`{"display":"x","timestamp":1790758800000,"project":"/p","sessionId":"s1"}`+"\n"), 0o600)
	start := time.Now()
	if _, _, code := hive(t, "status", "--line"); code != exitOK {
		t.Errorf("--line: %d", code)
	}
	st, err := store.Open(filepath.Join(os.Getenv("XDG_DATA_HOME"), "hivemind", "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if ss, _ := st.Sessions("", 10); len(ss) != 0 {
		t.Errorf("the status line scanned: %+v", ss)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("slow: %v", time.Since(start))
	}
}

func TestStatusLineLeavesAnOldCacheAloneAndNeverAsksTmux(t *testing.T) {
	d := scratch(t)
	// A fake tmux that leaves a mark if anything runs it.
	bin := filepath.Join(d, "nobin")
	os.MkdirAll(bin, 0o755)
	mark := filepath.Join(d, "tmux-ran")
	os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\ntouch "+mark+"\n"), 0o755)
	hive(t, "status", "--no-probe") // a cache of this version
	cache := filepath.Join(os.Getenv("XDG_DATA_HOME"), "hivemind", "cache.db")
	if out, _, code := hive(t, "status", "--tmux"); code != exitOK || strings.Contains(out, "hive:") {
		t.Errorf("current cache: %d %q", code, out)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Error("the status line ran tmux")
	}
	// A cache from another version: nothing printed, and it is not touched.
	st, _ := store.Open(cache)
	st.Close()
	setVersion(t, cache, 6)
	before, _ := os.Stat(cache)
	out, errOut, code := hive(t, "status", "--tmux")
	after, _ := os.Stat(cache)
	if code != exitOK || out != "" || errOut != "" {
		t.Errorf("old cache: %d %q %q", code, out, errOut)
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || schemaOf(t, cache) != 6 {
		t.Error("the status line rebuilt a cache from another version")
	}
}

func TestPercentIsFlooredAndColouredAsShown(t *testing.T) {
	for _, c := range []struct {
		pct  float64
		want string
	}{
		{99.6, "C 99%"}, {100.4, "C 100%"}, {-2, "C 0%"},
	} {
		ov := overview.Overview{Agents: []overview.Agent{{ID: "claude", Windows: []overview.Window{win("5h", c.pct, quota.Live)}}}}
		if got := segment(ov, 0, false); got != c.want {
			t.Errorf("%v: %q, want %q", c.pct, got, c.want)
		}
	}
	ov := overview.Overview{Agents: []overview.Agent{{ID: "claude", Windows: []overview.Window{win("5h", 89.6, quota.Live)}}}}
	if got := segment(ov, 0, true); !strings.Contains(got, "#[fg=#e5c07b]89%") {
		t.Errorf("89.6 is amber 89%%: %q", got)
	}
	ov = overview.Overview{Agents: []overview.Agent{{ID: "not-an-agent", Windows: []overview.Window{win("5h", 50, quota.Live)}}}}
	if got := segment(ov, 0, true); got != "" {
		t.Errorf("an agent with no letter: %q", got)
	}
}

// setVersion and schemaOf are the cache's schema version, through SQLite
// itself (the store's driver is linked in by the store package).
func setVersion(t *testing.T, path string, v int) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", v)); err != nil {
		t.Fatal(err)
	}
}

func schemaOf(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}
