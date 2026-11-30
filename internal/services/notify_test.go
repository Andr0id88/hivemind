package services

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/notify"
	"github.com/Andr0id88/hivemind/internal/overview"
)

func TestNotifyServiceTellsOfEndedRunsOnlyWhenOn(t *testing.T) {
	var notes []string
	on := notify.Kinds{}
	runs := []hive.Run{{ID: "r1", Agent: "codex", Dir: "/r/hivemind", Status: hive.Running, Why: "board task"}}
	s := &NotifyService{
		notifier: notify.New(func(title, body string) { notes = append(notes, title+" | "+body) }),
		kinds:    func() notify.Kinds { return on },
		runs:     func() []hive.Run { return runs },
		overview: func() (overview.Overview, error) { return overview.Overview{}, nil },
		lookPath: func(string) (string, error) { return "/usr/bin/notify-send", nil },
	}
	now := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	s.step(now, true)
	runs[0].Status = hive.Done
	s.step(now, false) // off: it ended unannounced
	on.TaskDone = true
	s.step(now, false)
	if len(notes) != 0 {
		t.Fatalf("an old ending was announced when turned on: %v", notes)
	}
	runs = append(runs, hive.Run{ID: "r2", Agent: "claude", Dir: "/r/nova", Status: hive.Running})
	s.step(now, false)
	runs[1].Status = hive.Failed
	s.step(now, false)
	if len(notes) != 1 || !strings.Contains(notes[0], "Claude Code failed") || !strings.Contains(notes[0], "nova") {
		t.Errorf("notes %v", notes)
	}
}

func TestNotifyProblemOnlyWhenOnAndMissing(t *testing.T) {
	on := notify.Kinds{}
	missing := func(string) (string, error) { return "", errors.New("not found") }
	s := &NotifyService{kinds: func() notify.Kinds { return on }, lookPath: missing}
	if p := s.Problem(); p != "" {
		t.Errorf("off: %q", p)
	}
	on.Quota = true
	if p := s.Problem(); !strings.Contains(p, "notify-send") {
		t.Errorf("on and missing: %q", p)
	}
	s.lookPath = func(string) (string, error) { return "/usr/bin/notify-send", nil }
	if p := s.Problem(); p != "" {
		t.Errorf("on and there: %q", p)
	}
}
