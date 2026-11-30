package services

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
)

func settingsService(t *testing.T) *SettingsService {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	return NewSettingsService(prefs.Open(filepath.Join(dir, "prefs.json")), dir)
}

func TestViewsMerge(t *testing.T) {
	s := settingsService(t)
	if got := s.Views(); !reflect.DeepEqual(got, settings.ViewIDs) {
		t.Errorf("default = %v", got)
	}
	s.Set("views.order", []any{"hive", "nosuch", "overview"})
	s.Set("views.hidden", []any{"brain", "sessions"})
	want := []string{"hive", "overview", "terminals", "sessions", "brain"}
	if got := s.Views(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestFocus(t *testing.T) {
	s := settingsService(t)
	t.Cleanup(func() { s.Focus(false) }) // the flag is the process's
	if s.Focused() {
		t.Error("focused before the page said so")
	}
	s.Focus(true)
	if !s.Focused() {
		t.Error("focus not kept")
	}
}

func TestNotifyAllowed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	p := prefs.Open(filepath.Join(t.TempDir(), "prefs.json"))
	at := func(h int) time.Time { return time.Date(2026, 10, 1, h, 0, 0, 0, time.Local) }
	if !notifyAllowed(p, true, at(23)) {
		t.Error("defaults: always allowed")
	}
	p.Set("set.notify.quiet_start", `"22:00"`)
	p.Set("set.notify.quiet_end", `"07:00"`)
	if notifyAllowed(p, false, at(23)) || !notifyAllowed(p, false, at(12)) {
		t.Error("quiet hours not kept")
	}
	p.Set("set.notify.when_focused", "false")
	if notifyAllowed(p, true, at(12)) || !notifyAllowed(p, false, at(12)) {
		t.Error("when_focused=false must hold back only while focused")
	}
}

func TestWorkspaceLegacyViews(t *testing.T) {
	s := settingsService(t)
	s.Set("views.order", []any{"analytics", "tasks", "hive"})
	if got := s.Views(); len(got) < 2 || got[0] != "overview" || got[1] != "hive" {
		t.Fatal(got)
	}
	s.Set("views.hidden", []any{"hive"})
	if len(s.Views()) != len(settings.ViewIDs) {
		t.Fatal("old hidden Hive hid visible Work")
	}
	s.Set("views.hidden", []any{"hive", "tasks"})
	if len(s.Views()) != len(settings.ViewIDs)-1 {
		t.Fatal("combined hidden hub remains visible")
	}
	if err := s.Set("startup.view", "tasks"); err != nil {
		t.Fatal(err)
	}
}

func TestMergedViewPreferences(t *testing.T) {
	s := settingsService(t)
	for _, pair := range [][2]string{{"overview", "analytics"}, {"sessions", "commands"}, {"brain", "config"}} {
		if err := s.Set("startup.view", pair[1]); err != nil {
			t.Fatal(err)
		}
		s.Set("views.order", []any{pair[1], pair[0]})
		s.Set("views.hidden", []any{pair[0]})
		if got := s.Views(); len(got) != len(settings.ViewIDs) || got[0] != pair[0] {
			t.Fatalf("visible legacy section lost: %v", got)
		}
		s.Set("views.hidden", []any{pair[0], pair[1]})
		for _, id := range s.Views() {
			if id == pair[0] {
				t.Fatalf("hidden hub remains: %s", id)
			}
		}
	}
}
