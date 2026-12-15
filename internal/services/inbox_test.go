package services

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/notify"
	"github.com/Andr0id88/hivemind/internal/prefs"
)

func inbox(t *testing.T, now *[]attention.Item) (*InboxService, *prefs.Prefs, *[]string, *int) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // no config.toml: only the inbox's switch
	p := prefs.Open(filepath.Join(t.TempDir(), "prefs.json"))
	var notes []string
	emits := 0
	s := &InboxService{prefs: p,
		notifier: notify.New(func(title, body string) { notes = append(notes, title) }),
		kinds:    func() notify.Kinds { return notifyKinds(p) },
		emit:     func() { emits++ },
		collect:  func(time.Time) []attention.Item { return *now }}
	return s, p, &notes, &emits
}

func TestInboxNotifiesOncePerNewWaitAndOnlyWhenOn(t *testing.T) {
	var now []attention.Item
	s, p, notes, emits := inbox(t, &now)
	t0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	idle := attention.Item{Agent: "codex", Session: "a", Project: "/p", Status: attention.Status{State: attention.Idle, Why: "finished its turn"}}
	work := attention.Item{Agent: "claude", Session: "b", Status: attention.Status{State: attention.Working}}

	p.Set("inbox.notify", "on")
	now = []attention.Item{idle}
	s.refresh(t0) // what was already waiting at start: no notification
	if len(*notes) != 0 || *emits != 1 {
		t.Fatalf("start: notes %v emits %d", *notes, *emits)
	}
	now = []attention.Item{idle, work}
	s.refresh(t0.Add(3 * time.Second))
	if len(*notes) != 0 {
		t.Errorf("a working agent notified: %v", *notes)
	}
	work.State = attention.Permission
	now = []attention.Item{work, idle}
	s.refresh(t0.Add(6 * time.Second))  // waiting, but not for the grace yet
	s.refresh(t0.Add(12 * time.Second)) // now it has
	s.refresh(t0.Add(15 * time.Second)) // still waiting: not again
	if len(*notes) != 1 || (*notes)[0] != "Claude Code needs you" {
		t.Errorf("notes = %v, want one for Claude Code", *notes)
	}
	p.Set("inbox.notify", "off")
	work.State = attention.Working
	now = []attention.Item{work, idle}
	s.refresh(t0.Add(18 * time.Second))
	work.State = attention.Idle
	now = []attention.Item{work, idle}
	s.refresh(t0.Add(21 * time.Second))
	s.refresh(t0.Add(30 * time.Second))
	if len(*notes) != 1 {
		t.Errorf("notified with notifications off: %v", *notes)
	}
	if *emits < 3 {
		t.Errorf("the window was not told of changes: %d", *emits)
	}
}

func TestInboxNotifiesWhenNothingWaitedAtStart(t *testing.T) {
	var now []attention.Item // no agents running when the app starts
	s, p, notes, _ := inbox(t, &now)
	p.Set("inbox.notify", "on")
	t0 := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	s.refresh(t0)
	now = []attention.Item{{Agent: "codex", Session: "a", Status: attention.Status{State: attention.Idle}}}
	s.refresh(t0.Add(3 * time.Second))
	s.refresh(t0.Add(9 * time.Second))
	if len(*notes) != 1 {
		t.Errorf("an agent that started waiting after an empty start was not announced: %v", *notes)
	}
}

func TestConfigTurnsNotificationsOn(t *testing.T) {
	var now []attention.Item
	s, _, _, _ := inbox(t, &now)
	// Only "an agent waits for me" is on by default.
	if k := s.kinds(); !k.Waiting || k.TaskDone || k.Quota {
		t.Errorf("defaults: %+v", k)
	}
	writeConfig(t, "[notify]\nwaiting = false\ntask_done = true\n")
	if k := s.kinds(); k.Waiting || !k.TaskDone || k.Quota {
		t.Errorf("%+v", k)
	}
}

// writeConfig writes config.toml under the test's XDG_CONFIG_HOME.
func writeConfig(t *testing.T, body string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "hivemind")
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsViewTurnsNotificationsOn(t *testing.T) {
	var now []attention.Item
	s, p, _, _ := inbox(t, &now)
	p.Set("set.notify.quota", "true")
	p.Set("set.notify.quota_min_pct", "50")
	if k := s.kinds(); !k.Quota || k.QuotaMinPct != 50 {
		t.Errorf("%+v", k)
	}
}

// The UI also reads physical terminals on inbox:changed. They can start or
// stop without any change in the list of conversations.
func TestInboxEmitsWhenTerminalTargetsChange(t *testing.T) {
	var items []attention.Item
	s, _, notes, emits := inbox(t, &items)
	s.sessions = &SessionsService{}
	now := time.Now()
	check := func(step string, want int) {
		t.Helper()
		s.refresh(now)
		now = now.Add(3 * time.Second)
		if *emits != want || len(*notes) != 0 {
			t.Fatalf("%s: got %d refresh events, want %d, notifications %v", step, *emits, want, *notes)
		}
	}
	check("empty", 0)
	target := UnlinkedTerminal{ID: "first", Agent: "codex", Project: "/sample", Pane: live.Pane{ID: "%1"}}
	s.sessions.unlinked = map[string]UnlinkedTerminal{target.ID: target}
	check("opened", 1)
	s.sessions.unlinked = map[string]UnlinkedTerminal{target.ID: target}
	check("unchanged", 1)
	target.ID = "replacement"
	s.sessions.unlinked = map[string]UnlinkedTerminal{target.ID: target}
	check("replaced", 2)
	s.sessions.unlinked = nil
	check("closed", 3)
	s.sessions.terminalError = errors.New("unreachable")
	check("failed", 4)
	s.sessions.terminalError = errors.New("unreachable")
	check("still failed", 4)
	s.sessions.terminalError = nil
	check("recovered", 5)
	items = []attention.Item{{Agent: "claude", Session: "one", PID: 10, Pane: &live.Pane{ID: "%4"}, Status: attention.Status{State: attention.Working}}}
	check("linked", 6)
	items[0].Pane = &live.Pane{ID: "%4"}
	check("same pane", 6)
	items[0].Pane = &live.Pane{ID: "%5"}
	check("moved", 7)
	items[0].PID = 11
	check("resumed", 8)
	items[0].Project = "/new-project"
	check("updated project", 9)
	check("same project", 9)
}
