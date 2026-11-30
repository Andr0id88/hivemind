package notify

import (
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
)

type sent struct{ title, body string }

func recorder() (*Notifier, *[]sent) {
	var got []sent
	n := New(func(title, body string) { got = append(got, sent{title, body}) })
	return n, &got
}

var t0 = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

func waiting(state attention.State, since time.Time) attention.Item {
	return attention.Item{Agent: "claude", Session: "s1", Project: "/home/u/repo/nova", Title: "fix the & <tap>",
		Status: attention.Status{State: state, Since: since, Why: "asking to run make"}}
}

func TestWaitingNotifiesOnceAfterAGrace(t *testing.T) {
	n, got := recorder()
	on := Kinds{Waiting: true}
	n.Waiting(on, nil, t0) // the first look: what already waits is old news
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0)}, t0.Add(time.Second))
	if len(*got) != 0 {
		t.Fatalf("notified before the grace: %v", *got)
	}
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0)}, t0.Add(4*time.Second))
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0)}, t0.Add(7*time.Second))
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0)}, t0.Add(10*time.Second))
	if len(*got) != 1 || !strings.Contains((*got)[0].title, "Claude Code needs you") {
		t.Fatalf("want one notification, got %v", *got)
	}
	// The repository and why, never the session's title.
	if b := (*got)[0].body; !strings.Contains(b, "asking to run make") || !strings.Contains(b, "nova") || strings.Contains(b, "tap") {
		t.Errorf("body %q", b)
	}
	// Answered, then asking again: a new notification.
	n.Waiting(on, nil, t0.Add(11*time.Second))
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0.Add(12*time.Second))}, t0.Add(12*time.Second))
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0.Add(12*time.Second))}, t0.Add(18*time.Second))
	if len(*got) != 2 {
		t.Errorf("want 2, got %v", *got)
	}
}

func TestWaitingAnsweredQuicklyNeverNotifies(t *testing.T) {
	n, got := recorder()
	on := Kinds{Waiting: true}
	n.Waiting(on, nil, t0)
	n.Waiting(on, []attention.Item{waiting(attention.Permission, t0)}, t0.Add(time.Second))
	n.Waiting(on, nil, t0.Add(3*time.Second)) // answered within the grace
	n.Waiting(on, nil, t0.Add(9*time.Second))
	if len(*got) != 0 {
		t.Errorf("notified %v", *got)
	}
	// Turned off: nothing, however long it waits.
	n.Waiting(Kinds{}, []attention.Item{waiting(attention.Idle, t0)}, t0.Add(20*time.Second))
	n.Waiting(Kinds{}, []attention.Item{waiting(attention.Idle, t0)}, t0.Add(40*time.Second))
	if len(*got) != 0 {
		t.Errorf("notified while off %v", *got)
	}
}

func TestRunsNotifyOnceWhenTheyEnd(t *testing.T) {
	n, got := recorder()
	on := Kinds{TaskDone: true}
	running := hive.Run{ID: "r1", Agent: "codex", Dir: "/home/u/repo/hivemind", Status: hive.Running, Prompt: "SECRET prompt text", Why: "review of Claude Code's change"}
	old := hive.Run{ID: "r0", Agent: "claude", Dir: "/x", Status: hive.Done, Ended: t0}
	n.Runs(on, []hive.Run{running, old}) // the first look: r0 had ended already
	n.Runs(on, []hive.Run{running, old})
	if len(*got) != 0 {
		t.Fatalf("%v", *got)
	}
	ended := running
	ended.Status, ended.Ended = hive.Failed, t0
	n.Runs(on, []hive.Run{ended, old})
	n.Runs(on, []hive.Run{ended, old})
	if len(*got) != 1 {
		t.Fatalf("want 1, got %v", *got)
	}
	s := (*got)[0]
	if !strings.Contains(s.title, "Codex") || !strings.Contains(s.title, "failed") || !strings.Contains(s.body, "hivemind") || !strings.Contains(s.body, "a review · hivemind") {
		t.Errorf("%+v", s)
	}
	if strings.Contains(s.title+s.body, "SECRET") {
		t.Errorf("prompt text in a notification: %+v", s)
	}
}

func TestQuotaNotifiesOncePerWindowAndReset(t *testing.T) {
	n, got := recorder()
	on := Kinds{Quota: true}
	resets := t0.Add(3 * time.Hour)
	ov := func(before bool, reset time.Time) overview.Overview {
		exhausts := reset.Add(-2 * time.Hour) // before the reset, after now
		w := overview.Window{Name: "5h", Label: "5h", UsedPct: 70, State: quota.Live, ResetsAt: &reset,
			Forecast: overview.Forecast{Enough: true, BeforeReset: before, Exhausts: &exhausts}}
		return overview.Overview{Agents: []overview.Agent{{ID: "claude", Name: "Claude Code", Windows: []overview.Window{w}}}}
	}
	n.Quota(on, ov(false, resets), t0)
	n.Quota(on, ov(true, resets), t0)
	n.Quota(on, ov(true, resets), t0.Add(time.Minute))
	if len(*got) != 1 || !strings.Contains((*got)[0].title, "Claude Code") || !strings.Contains((*got)[0].body, "5h") {
		t.Fatalf("want 1, got %v", *got)
	}
	// The next window: it may warn again.
	n.Quota(on, ov(true, resets.Add(5*time.Hour)), t0.Add(4*time.Hour))
	if len(*got) != 2 {
		t.Errorf("want 2, got %v", *got)
	}
}

func TestKindIsShort(t *testing.T) {
	for why, want := range map[string]string{
		"auto: no agent has known room; Claude Code is unknown": "a run",
		"manual":                   "a run",
		"review of Codex's change": "a review",
		"council":                  "a council answer",
		"council synthesis":        "the council's synthesis",
		"pipeline p1: verify":      "a pipeline step",
	} {
		if got := kind(why); got != want {
			t.Errorf("kind(%q) = %q, want %q", why, got, want)
		}
	}
}

func TestQuotaIgnoresStaleOrPastForecasts(t *testing.T) {
	n, got := recorder()
	on := Kinds{Quota: true}
	resets := t0.Add(48 * time.Hour)
	past := t0.Add(-20 * time.Hour)
	future := t0.Add(time.Hour)
	mk := func(st quota.State, ex time.Time) overview.Overview {
		w := overview.Window{Name: "7d", Label: "7d", UsedPct: 100, State: st, ResetsAt: &resets,
			Forecast: overview.Forecast{Enough: true, BeforeReset: true, Exhausts: &ex}}
		return overview.Overview{Agents: []overview.Agent{{ID: "claude", Name: "Claude Code", Windows: []overview.Window{w}}}}
	}
	n.Quota(on, mk(quota.Live, past), t0)    // already used up: no "in -20h"
	n.Quota(on, mk(quota.Stale, future), t0) // not live: an old pace
	if len(*got) != 0 {
		t.Errorf("%v", *got)
	}
	n.Quota(on, mk(quota.Live, future), t0)
	if len(*got) != 1 || strings.Contains((*got)[0].body, "-") {
		t.Errorf("%v", *got)
	}
}

func TestWaitingOnceEvenIfItDropsOutOfALook(t *testing.T) {
	n, got := recorder()
	on := Kinds{Waiting: true}
	n.Waiting(on, nil, t0)
	w := waiting(attention.Idle, t0.Add(time.Second))
	n.Waiting(on, []attention.Item{w}, t0.Add(2*time.Second))
	n.Waiting(on, []attention.Item{w}, t0.Add(8*time.Second)) // told
	n.Waiting(on, nil, t0.Add(11*time.Second))                // missed one look
	n.Waiting(on, []attention.Item{w}, t0.Add(14*time.Second))
	n.Waiting(on, []attention.Item{w}, t0.Add(20*time.Second))
	if len(*got) != 1 {
		t.Errorf("want 1, got %v", *got)
	}
}

func TestWaitingThatBeganBeforeTheFirstLookIsOld(t *testing.T) {
	n, got := recorder()
	on := Kinds{Waiting: true}
	n.Waiting(on, nil, t0) // the first look did not see it: not scanned yet
	old := waiting(attention.Permission, t0.Add(-10*time.Minute))
	n.Waiting(on, []attention.Item{old}, t0.Add(30*time.Second))
	n.Waiting(on, []attention.Item{old}, t0.Add(40*time.Second))
	if len(*got) != 0 {
		t.Errorf("a wait from before the app started: %v", *got)
	}
}

func TestBodyKeepsQuotesAndLeavesTitlesOut(t *testing.T) {
	n, got := recorder()
	on := Kinds{Waiting: true, TaskDone: true}
	n.Waiting(on, nil, t0)
	w := waiting(attention.Idle, t0.Add(time.Second))
	w.Project, w.Why = "/r/it's <mine> & yours", `finished "its" turn`
	n.Waiting(on, []attention.Item{w}, t0.Add(2*time.Second))
	n.Waiting(on, []attention.Item{w}, t0.Add(8*time.Second))
	if len(*got) != 1 {
		t.Fatalf("%v", *got)
	}
	b := (*got)[0].body
	if !strings.Contains(b, "it's &lt;mine&gt; &amp; yours") || !strings.Contains(b, `"its"`) || strings.Contains(b, "&#") {
		t.Errorf("body %q", b)
	}
	if strings.Contains(b, "fix the") { // the session's title: often a summary of the prompt
		t.Errorf("title in body %q", b)
	}
	// A run I cancelled myself is no news.
	n.Runs(on, []hive.Run{{ID: "c", Status: hive.Running}})
	n.Runs(on, []hive.Run{{ID: "c", Status: hive.Cancelled}})
	if len(*got) != 1 {
		t.Errorf("cancelled run notified: %v", *got)
	}
}

func quotaAt(pct float64, reset time.Time) overview.Overview {
	exhausts := reset.Add(-2 * time.Hour)
	w := overview.Window{Name: "5h", Label: "5h", UsedPct: pct, State: quota.Live, ResetsAt: &reset,
		Forecast: overview.Forecast{Enough: true, BeforeReset: true, Exhausts: &exhausts}}
	return overview.Overview{Agents: []overview.Agent{{ID: "claude", Name: "Claude Code", Windows: []overview.Window{w}}}}
}

func TestQuotaFloorWaitsUntilTheWindowIsThatFull(t *testing.T) {
	n, got := recorder()
	on := Kinds{Quota: true, QuotaMinPct: 80}
	resets := t0.Add(3 * time.Hour)
	n.Quota(on, quotaAt(70, resets), t0)
	if len(*got) != 0 {
		t.Fatalf("warned below the floor: %v", *got)
	}
	// Below the floor it was not told, so it can still warn once it is full enough.
	n.Quota(on, quotaAt(85, resets), t0.Add(time.Minute))
	if len(*got) != 1 {
		t.Errorf("want 1 at 85%%, got %v", *got)
	}
}

func TestQuietAcrossMidnight(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 10, 1, h, m, 0, 0, time.Local) }
	for _, c := range []struct {
		start, end string
		h, m       int
		quiet      bool
	}{
		{"22:00", "07:00", 23, 30, true},
		{"22:00", "07:00", 6, 59, true},
		{"22:00", "07:00", 7, 0, false},
		{"22:00", "07:00", 21, 59, false},
		{"22:00", "07:00", 22, 0, true},
		{"12:00", "13:00", 12, 30, true},
		{"12:00", "13:00", 13, 30, false},
		{"", "07:00", 3, 0, false},
		{"22:00", "", 23, 0, false},
		{"09:00", "09:00", 9, 0, false}, // an empty range is never quiet
	} {
		if got := Quiet(c.start, c.end, at(c.h, c.m)); got != c.quiet {
			t.Errorf("Quiet(%s–%s) at %02d:%02d = %v", c.start, c.end, c.h, c.m, got)
		}
	}
}

func TestGateDropsButStillCountsAsTold(t *testing.T) {
	var got []string
	open := false
	n := New(Gate(func(title, body string) { got = append(got, title) }, func() bool { return open }))
	resets := t0.Add(3 * time.Hour)
	n.Quota(Kinds{Quota: true}, quotaAt(90, resets), t0) // quiet: dropped
	open = true
	n.Quota(Kinds{Quota: true}, quotaAt(90, resets), t0.Add(time.Minute))
	if len(got) != 0 {
		t.Errorf("a warning held back must not arrive later: %v", got)
	}
}
