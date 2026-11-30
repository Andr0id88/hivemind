package quota

import (
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

var now = time.Date(2026, 9, 30, 12, 32, 0, 0, time.UTC)

func TestState(t *testing.T) {
	reset := now.Add(2 * time.Hour)
	cases := []struct {
		name string
		q    *agent.Quota
		want State
	}{
		{"never seen", nil, Unknown},
		{"just now", &agent.Quota{ObservedAt: now.Add(-2 * time.Minute), ResetsAt: reset}, Live},
		{"an hour ago", &agent.Quota{ObservedAt: now.Add(-time.Hour), ResetsAt: reset}, Stale},
		{"reset since", &agent.Quota{ObservedAt: now.Add(-3 * time.Hour), ResetsAt: now.Add(-time.Minute)}, Reset},
		{"old, no reset time", &agent.Quota{ObservedAt: now.Add(-3 * time.Hour)}, Stale},
	}
	for _, c := range cases {
		if got := StateOf(c.q, now); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func snap(minAgo int, pct float64, reset time.Time) agent.Quota {
	return agent.Quota{ObservedAt: now.Add(-time.Duration(minAgo) * time.Minute), UsedPct: pct, ResetsAt: reset}
}

func TestForecastRunsOutBeforeReset(t *testing.T) {
	reset := now.Add(146 * time.Minute) // 14:58
	// 0.4 % a minute: 50 % at 12:02, 62 % now.
	f := Forecast([]agent.Quota{snap(30, 50, reset), snap(15, 56, reset), snap(0, 62, reset)}, now)
	if !f.Enough {
		t.Fatal("not enough data")
	}
	want := now.Add(95 * time.Minute) // 38 % left at 0.4 %/min
	if d := f.Exhausts.Sub(want); d < -time.Minute || d > time.Minute {
		t.Errorf("exhausts %v, want about %v", f.Exhausts, want)
	}
	if !f.BeforeReset {
		t.Error("should run out before the reset")
	}
}

func TestForecastComfortable(t *testing.T) {
	reset := now.Add(60 * time.Minute)
	f := Forecast([]agent.Quota{snap(40, 30, reset), snap(0, 34, reset)}, now)
	if !f.Enough || f.BeforeReset {
		t.Errorf("forecast %+v; want enough data and no exhaustion before reset", f)
	}
}

func TestForecastNeedsData(t *testing.T) {
	reset := now.Add(time.Hour)
	cases := map[string][]agent.Quota{
		"one point":         {snap(0, 50, reset)},
		"too short a span":  {snap(5, 40, reset), snap(0, 45, reset)},
		"flat":              {snap(30, 40, reset), snap(0, 40, reset)},
		"other window only": {snap(60, 10, now.Add(-time.Hour)), snap(30, 20, now.Add(-time.Hour)), snap(0, 5, reset)},
	}
	for name, qs := range cases {
		if f := Forecast(qs, now); f.Enough {
			t.Errorf("%s: forecast %+v, want not enough", name, f)
		}
	}
}

func TestPace(t *testing.T) {
	// A 5-hour window resetting in 2h 26m is 51 % through.
	got := Pace("5h", now.Add(146*time.Minute), now)
	if got < 0.50 || got > 0.52 {
		t.Errorf("pace %.3f, want about 0.513", got)
	}
	if p := Pace("premium", now.Add(time.Hour), now); p != -1 {
		t.Errorf("unknown window length: pace %v, want -1", p)
	}
}

func TestForecastSpanScalesWithWindow(t *testing.T) {
	// Half an hour of a burst says something about a 5-hour window and
	// nothing about a 7-day one.
	reset := now.Add(50 * time.Hour)
	snaps := []agent.Quota{
		{Window: "7d", ObservedAt: now.Add(-30 * time.Minute), UsedPct: 39, ResetsAt: reset},
		{Window: "7d", ObservedAt: now, UsedPct: 41, ResetsAt: reset},
	}
	if f := Forecast(snaps, now); f.Enough {
		t.Errorf("7d forecast from 30 minutes: %+v, want not enough", f)
	}
	long := append([]agent.Quota{{Window: "7d", ObservedAt: now.Add(-10 * time.Hour), UsedPct: 20, ResetsAt: reset}}, snaps...)
	if f := Forecast(long, now); !f.Enough {
		t.Error("7d forecast from 10 hours: want enough")
	}
}

func TestLengthOfAFamilyWindow(t *testing.T) {
	if Length("GPT-5.3-Codex-Spark · 5h") != 5*time.Hour || Length("7d Opus") != 7*24*time.Hour {
		t.Error("window length not read from a labelled window")
	}
}

func TestLengthIsReadAfterTheFamily(t *testing.T) {
	if got := Length("Foo 1m · 7d"); got != 7*24*time.Hour {
		t.Errorf("length = %v; the model name's 1m is not the window", got)
	}
}
