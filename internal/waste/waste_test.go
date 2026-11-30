package waste

import (
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/store"
)

var t0 = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

func call(session string, min int, input, read, write, out int64) agent.Usage {
	return agent.Usage{Agent: "claude", Session: session, Project: "/p", Model: "claude-opus-5-5", At: t0.Add(time.Duration(min) * time.Minute),
		Input: input, CacheRead: read, CacheWrite: write, Output: out}
}

func find(t *testing.T, s []Session, kind string) *Finding {
	t.Helper()
	for i := range s {
		for j := range s[i].Findings {
			if s[i].Findings[j].Kind == kind {
				return &s[i].Findings[j]
			}
		}
	}
	return nil
}

func TestCacheRebuiltAfterBreaks(t *testing.T) {
	var u []agent.Usage
	// Working steadily, then three breaks longer than the cache lives,
	// each followed by the whole context written again.
	u = append(u, call("s", 0, 100, 0, 200000, 100), call("s", 1, 100, 200000, 1000, 100))
	for i, m := range []int{20, 40, 70} {
		u = append(u, call("s", m, 100, 0, 210000+int64(i)*1000, 100), call("s", m+1, 100, 211000, 500, 100))
	}
	got := Find(u, nil, pricing.Default())
	f := find(t, got, Rebuilt)
	if f == nil || f.Tokens != 633000 || !f.HasCost || f.Cost <= 0 || !strings.Contains(f.Text, "3 breaks") || f.Suggestion == "" {
		t.Fatalf("finding = %+v", f)
	}
	// A pause shorter than the cache lives costs nothing.
	quiet := Find([]agent.Usage{call("q", 0, 100, 0, 200000, 1), call("q", 3, 100, 200000, 100, 1)}, nil, pricing.Default())
	if find(t, quiet, Rebuilt) != nil {
		t.Error("a three-minute pause flagged")
	}
}

func TestBigContextAndJumps(t *testing.T) {
	var u []agent.Usage
	ctx := int64(20000)
	for i := 0; i < 30; i++ {
		if i == 10 {
			ctx += 90000 // one step read a huge output in full
		}
		ctx += 9000
		u = append(u, call("b", i, 50, ctx, 1000, 200))
	}
	got := Find(u, nil, pricing.Default())
	if f := find(t, got, BigContext); f == nil || !strings.Contains(f.Text, "k tokens") {
		t.Errorf("big context = %+v", f)
	}
	j := find(t, got, Jump)
	if j == nil || !strings.Contains(j.Text, "9") || j.Tokens < 90000*19 {
		t.Errorf("jump = %+v", j)
	}
}

func TestRetriedFailures(t *testing.T) {
	yes, no := true, false
	var cmds []store.CommandRow
	for i := 0; i < 6; i++ {
		cmds = append(cmds, store.CommandRow{Agent: "codex", Session: "r", Text: "go test ./... ", At: t0.Add(time.Duration(i) * time.Minute), Failed: &yes})
	}
	cmds = append(cmds, store.CommandRow{Agent: "codex", Session: "r", Text: "go build", Failed: &no, At: t0})
	got := Find([]agent.Usage{{Agent: "codex", Session: "r", Project: "/p", At: t0, Input: 1000, Output: 10}}, cmds, pricing.Default())
	f := find(t, got, Retried)
	if f == nil || !strings.Contains(f.Text, "6 times") || !strings.Contains(f.Text, "go test ./...") {
		t.Errorf("retried = %+v", f)
	}
	if got[0].HasCost {
		t.Error("cost for Codex")
	}
}

func TestQuietSessionsAreNotListedAndOrder(t *testing.T) {
	got := Find([]agent.Usage{call("ok", 0, 100, 0, 5000, 100), call("ok", 1, 100, 5000, 100, 100)}, nil, pricing.Default())
	if len(got) != 0 {
		t.Errorf("a quiet session listed: %+v", got)
	}
	var u []agent.Usage
	u = append(u, call("small", 0, 1, 0, 50000, 1), call("small", 30, 1, 0, 50000, 1), call("small", 60, 1, 0, 50000, 1))
	u = append(u, call("big", 0, 1, 0, 300000, 1), call("big", 30, 1, 0, 300000, 1), call("big", 60, 1, 0, 300000, 1))
	got = Find(u, nil, pricing.Default())
	if len(got) != 2 || got[0].Session != "big" {
		t.Errorf("order = %+v", got)
	}
}

func TestRetriesWithoutUsage(t *testing.T) {
	yes := true
	var cmds []store.CommandRow
	for i := 0; i < 3; i++ {
		cmds = append(cmds, store.CommandRow{Agent: "codex", Session: "nu", Dir: "/r", Text: "make", At: t0.Add(time.Duration(i) * time.Minute), Failed: &yes})
	}
	got := Find(nil, cmds, pricing.Default())
	if len(got) != 1 || got[0].Project != "/r" || find(t, got, Retried) == nil {
		t.Errorf("= %+v", got)
	}
}

func inFile(u agent.Usage, f string) agent.Usage { u.File = f; return u }

// A subagent writes into its parent's session: its small context is not a
// drop and a jump of the parent's.
func TestSubagentsAreTimelinesOfTheirOwn(t *testing.T) {
	var u []agent.Usage
	for i := 0; i < 30; i++ {
		u = append(u, inFile(call("p", i, 100, 120000+int64(i)*100, 500, 50), "main.jsonl"))
		u = append(u, inFile(call("p", i, 100, 15000, 500, 50), "subagents/a.jsonl"))
	}
	got := Find(u, nil, pricing.Default())
	if f := find(t, got, Jump); f != nil {
		t.Errorf("interleaved timelines read as jumps: %+v", f)
	}
}

func TestACompactionEndsAStepsCost(t *testing.T) {
	var u []agent.Usage
	ctx := int64(40000)
	for i := 0; i < 100; i++ {
		switch i {
		case 10:
			ctx += 80000 // a big output
		case 20:
			ctx = 30000 // compacted
		}
		u = append(u, call("c", i, 10, ctx, 100, 10))
	}
	j := find(t, Find(u, nil, pricing.Default()), Jump)
	if j == nil || j.Tokens != 80000*9 {
		t.Errorf("jump = %+v, want the 9 calls before the compaction", j)
	}
}

func TestWasteNeverExceedsWhatTheSessionSpent(t *testing.T) {
	var u []agent.Usage
	ctx := int64(20000)
	for i := 0; i < 60; i++ {
		if i%10 == 0 {
			ctx += 120000
		}
		ctx += 5000
		gap := i
		if i%15 == 0 {
			gap = i * 30
		}
		u = append(u, call("w", gap, 10, ctx, 30000, 10))
	}
	for _, s := range Find(u, nil, pricing.Default()) {
		if s.Waste > s.Tokens || s.WasteCost > s.Cost+1e-9 {
			t.Errorf("waste %d of %d, $%.2f of $%.2f", s.Waste, s.Tokens, s.WasteCost, s.Cost)
		}
	}
}

func TestAnHourCacheLivesAnHour(t *testing.T) {
	a := call("h", 0, 100, 0, 200000, 100)
	a.CacheWrite1h = 200000
	b := call("h", 20, 100, 0, 200000, 100) // 20 minutes: inside the hour
	c := call("h", 40, 100, 0, 200000, 100)
	if f := find(t, Find([]agent.Usage{a, b, c}, nil, pricing.Default()), Rebuilt); f != nil {
		t.Errorf("an hour cache read as rebuilt: %+v", f)
	}
}

func TestRetriesMaskBeforeCuttingAndRedGreenIsWork(t *testing.T) {
	yes, no := true, false
	token := "ghp_abcdefghijklmnopqrstuvwxyz0123456789"
	long := "curl -s https://api.example.org/a/very/long/path/that/goes/on/and/on?x=1 -H 'X: " + token + "'"
	var cmds []store.CommandRow
	for i := 0; i < 4; i++ {
		cmds = append(cmds, store.CommandRow{Agent: "codex", Session: "m", Text: long, At: t0.Add(time.Duration(i) * time.Minute), Failed: &yes})
	}
	// TDD: fail, pass, fail, pass, fail: never three in a row.
	for i, f := range []*bool{&yes, &no, &yes, &no, &yes} {
		cmds = append(cmds, store.CommandRow{Agent: "codex", Session: "m", Text: "go test ./...", At: t0.Add(time.Duration(10+i) * time.Minute), Failed: f})
	}
	got := Find(nil, cmds, pricing.Default())
	if len(got) != 1 || len(got[0].Findings) != 1 {
		t.Fatalf("= %+v", got)
	}
	if f := got[0].Findings[0]; strings.Contains(f.Text, "ghp_") || !strings.Contains(f.Text, "4 times in a row") {
		t.Errorf("retried = %q", f.Text)
	}
}

func TestHuman(t *testing.T) {
	if human(999_600) != "1.0M" || human(1500) != "2k" || human(999) != "999" {
		t.Errorf("%s %s %s", human(999_600), human(1500), human(999))
	}
}
