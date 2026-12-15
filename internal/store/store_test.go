package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

var t0 = time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)

func TestUsageKeepsLargestOutput(t *testing.T) {
	s := openTest(t)
	u := agent.Usage{Agent: "claude", Key: "m/r", Session: "s", At: t0, Input: 3, Output: 240}
	early := u
	early.Output = 5
	// The streamed reply's final line first, then an earlier partial one
	// (as a rescan of a different file order could deliver them).
	if err := s.Apply("f1", FileState{Size: 10, Offset: 10}, []agent.Event{u, early}); err != nil {
		t.Fatal(err)
	}
	day, err := s.Daily(t0.Add(-24*time.Hour), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(day) != 1 || day[0].Tokens["claude"] != 243 {
		t.Errorf("daily = %+v; want one day with 243 claude tokens", day)
	}
}

func TestResetFileDropsItsRows(t *testing.T) {
	s := openTest(t)
	q := agent.Quota{Agent: "codex", Window: "7d", ObservedAt: t0, UsedPct: 10}
	u := agent.Usage{Agent: "codex", Key: "k", At: t0, Input: 100}
	if err := s.Apply("f1", FileState{Size: 5, Offset: 5}, []agent.Event{q, u}); err != nil {
		t.Fatal(err)
	}
	if err := s.ResetFile("f1"); err != nil {
		t.Fatal(err)
	}
	got, err := s.Snapshots("codex", "7d", t0.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("snapshots after reset: %+v", got)
	}
	if _, ok, _ := s.File("f1"); ok {
		t.Error("file state survived reset")
	}
}

func TestLatestQuotaPerWindow(t *testing.T) {
	s := openTest(t)
	evs := []agent.Event{
		agent.Quota{Agent: "claude", Window: "5h", ObservedAt: t0, UsedPct: 10},
		agent.Quota{Agent: "claude", Window: "5h", ObservedAt: t0.Add(time.Minute), UsedPct: 12},
		agent.Quota{Agent: "claude", Window: "7d", ObservedAt: t0, UsedPct: 40},
	}
	if err := s.Apply("tap", FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	latest, err := s.Latest("claude")
	if err != nil {
		t.Fatal(err)
	}
	if len(latest) != 2 || latest[0].Window != "5h" || latest[0].UsedPct != 12 || latest[1].Window != "7d" {
		t.Errorf("latest = %+v", latest)
	}
}

func TestLatestDropsWindowsNoLongerReported(t *testing.T) {
	s := openTest(t)
	evs := []agent.Event{
		// An old plan reported 5h and 7d; the current one reports only 7d.
		agent.Quota{Agent: "codex", Window: "5h", ObservedAt: t0, UsedPct: 20},
		agent.Quota{Agent: "codex", Window: "7d", ObservedAt: t0, UsedPct: 10},
		agent.Quota{Agent: "codex", Window: "7d", ObservedAt: t0.Add(48 * time.Hour), UsedPct: 3},
	}
	if err := s.Apply("f", FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	latest, err := s.Latest("codex")
	if err != nil {
		t.Fatal(err)
	}
	if len(latest) != 1 || latest[0].Window != "7d" {
		t.Errorf("latest = %+v; want only 7d", latest)
	}
}

func TestCacheIsPrivate(t *testing.T) {
	// The cache holds prompt text, and prompts hold whatever was pasted
	// into them.
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Apply("f", FileState{}, []agent.Event{agent.Usage{Agent: "a", Key: "k", At: t0}}); err != nil {
		t.Fatal(err)
	}
	s.Close()
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		st, err := os.Stat(p)
		if err != nil {
			continue // WAL files may be checkpointed away on close
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s mode %v, want no group/other access", filepath.Base(p), st.Mode().Perm())
		}
	}
}

func TestSessionsAndPrompts(t *testing.T) {
	s := openTest(t)
	evs := []agent.Event{
		agent.Prompt{Agent: "claude", Key: "s1@1", Session: "s1", Project: "/p", At: t0, Text: "first"},
		agent.Prompt{Agent: "claude", Key: "s1@2", Session: "s1", Project: "/p", At: t0.Add(time.Minute), Text: "second"},
		agent.Title{Agent: "claude", Session: "s1", Title: "generated", Rank: agent.RankGenerated},
		agent.Title{Agent: "claude", Session: "s1", Title: "mine", Rank: agent.RankUser},
		agent.Prompt{Agent: "codex", Key: "c@1", Session: "c", Project: "/q", At: t0.Add(2 * time.Minute), Text: "other"},
	}
	if err := s.Apply("f", FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	ss, err := s.Sessions("", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 2 || ss[0].Agent != "codex" || ss[1].Title != "mine" || ss[1].Prompts != 2 || ss[1].Project != "/p" {
		t.Errorf("sessions = %+v", ss)
	}
	only, _ := s.Sessions("claude", 10)
	if len(only) != 1 {
		t.Errorf("claude sessions = %+v", only)
	}
	ps, err := s.SessionPrompts("claude", "s1")
	if err != nil || len(ps) != 2 || ps[0].Text != "first" {
		t.Errorf("prompts = %+v, %v", ps, err)
	}
	all, err := s.AllPrompts()
	if err != nil || len(all) != 3 || all[0].Text != "other" {
		t.Errorf("all prompts, newest first = %+v, %v", all, err)
	}
	if err := s.ResetFile("f"); err != nil {
		t.Fatal(err)
	}
	if all, _ := s.AllPrompts(); len(all) != 0 {
		t.Errorf("prompts survived reset: %+v", all)
	}
}

func TestLatestKeepsEachLimitFamily(t *testing.T) {
	s := openTest(t)
	evs := []agent.Event{
		// A per-model limit reported once, the main limit reported later:
		// each family keeps its own latest windows.
		agent.Quota{Agent: "codex", Window: "gpt-reserve · 7d", ObservedAt: t0, UsedPct: 40},
		agent.Quota{Agent: "codex", Window: "7d", ObservedAt: t0.Add(48 * time.Hour), UsedPct: 8},
		agent.Quota{Agent: "codex", Window: "5h", ObservedAt: t0, UsedPct: 20}, // main family, older report
	}
	if err := s.Apply("f", FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	latest, _ := s.Latest("codex")
	var names []string
	for _, q := range latest {
		names = append(names, q.Window)
	}
	if strings.Join(names, ",") != "gpt-reserve · 7d,7d" {
		t.Errorf("latest = %v; want the per-model window kept and the main 5h dropped", names)
	}
}

func TestSessionFileIsTheTranscriptNotTheHistory(t *testing.T) {
	s := openTest(t)
	st := FileState{Size: 1, Offset: 1}
	// Claude's prompts come from history.jsonl, its usage from the transcript.
	s.Apply("/h/history.jsonl", st, []agent.Event{agent.Prompt{Agent: "claude", Key: "p1", Session: "s1", Project: "/p", At: t0, Text: "x"}})
	s.Apply("/h/projects/p/s1.jsonl", st, []agent.Event{agent.Usage{Agent: "claude", Key: "u1", Session: "s1", At: t0.Add(time.Minute), Output: 1}})
	if got := s.SessionFile("claude", "s1"); got != "/h/projects/p/s1.jsonl" {
		t.Errorf("claude s1 file = %q, want the transcript", got)
	}
	// A session with prompts only (no usage yet) falls back to its prompts' file,
	// except Claude's history, which says nothing about the turn.
	s.Apply("/c/rollout-x.jsonl", st, []agent.Event{agent.Prompt{Agent: "codex", Key: "p2", Session: "x", Project: "/p", At: t0, Text: "y"}})
	if got := s.SessionFile("codex", "x"); got != "/c/rollout-x.jsonl" {
		t.Errorf("codex x file = %q", got)
	}
	s.Apply("/h/history.jsonl", st, []agent.Event{agent.Prompt{Agent: "claude", Key: "p3", Session: "s2", Project: "/p", At: t0, Text: "z"}})
	if got := s.SessionFile("claude", "s2"); got != "" {
		t.Errorf("claude s2 with only history = %q, want none", got)
	}
}

func TestSessionFileIsNotASubagentsTranscript(t *testing.T) {
	s := openTest(t)
	st := FileState{Size: 1, Offset: 1}
	s.Apply("/h/projects/p/s1.jsonl", st, []agent.Event{agent.Usage{Agent: "claude", Key: "u1", Session: "s1", At: t0, Output: 1}})
	s.Apply("/h/projects/p/s1/subagents/agent-a.jsonl", st, []agent.Event{agent.Usage{Agent: "claude", Key: "u2", Session: "s1", At: t0.Add(time.Hour), Output: 1}})
	if got := s.SessionFile("claude", "s1"); got != "/h/projects/p/s1.jsonl" {
		t.Errorf("file = %q, want the session's own transcript", got)
	}
}

func TestCommandsByDirSessionStatusAndPage(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	evs := []agent.Event{
		agent.Command{Agent: "claude", Key: "a", Session: "s1", Dir: "/repo/x", At: at, Text: "make", Tool: "Bash"},
		agent.Command{Agent: "claude", Key: "b", Session: "s1", Dir: "/repo/x/sub", At: at, Text: "go test", Tool: "Bash"},
		agent.Command{Agent: "codex", Key: "c", Session: "s2", Dir: "/repo/xy", At: at, Text: "ls", Tool: "exec_command"},
		agent.Command{Agent: "codex", Key: "d", Session: "s2", Dir: "/repo/x", At: at.Add(time.Minute), Text: "rm x", Tool: "exec_command"},
		agent.CommandResult{Agent: "claude", Key: "b", Exit: 1, Failed: true},
		agent.CommandResult{Agent: "codex", Key: "d", Exit: -1, Blocked: true},
	}
	if err := s.Apply("f", FileState{Size: 1, Offset: 1}, evs); err != nil {
		t.Fatal(err)
	}
	keys := func(rows []CommandRow) string {
		var k []string
		for _, r := range rows {
			k = append(k, r.Key)
		}
		return strings.Join(k, ",")
	}
	// A directory is a project: it and what is below it, not /repo/xy.
	if got, _ := s.Commands(CommandQuery{Dir: "/repo/x/"}); keys(got) != "d,b,a" {
		t.Errorf("dir = %s", keys(got))
	}
	if got, _ := s.Commands(CommandQuery{Session: "s2"}); keys(got) != "d,c" {
		t.Errorf("session = %s", keys(got))
	}
	if got, _ := s.Commands(CommandQuery{Failed: true}); keys(got) != "b" {
		t.Errorf("failed = %s", keys(got))
	}
	if got, _ := s.Commands(CommandQuery{Blocked: true}); keys(got) != "d" {
		t.Errorf("blocked = %s", keys(got))
	}
	// Same time: agent, then key, decide, so a page never skips or repeats.
	if got, _ := s.Commands(CommandQuery{}); keys(got) != "d,c,b,a" {
		t.Errorf("order = %s", keys(got))
	}
	page, _ := s.Commands(CommandQuery{Limit: 2})
	last := page[len(page)-1]
	rest, _ := s.Commands(CommandQuery{Before: &CommandCursor{At: last.At, Agent: last.Agent, Key: last.Key}})
	if keys(page) != "d,c" || keys(rest) != "b,a" {
		t.Errorf("pages = %s | %s", keys(page), keys(rest))
	}
}

func TestActivityInterleavesCommandsAndWrites(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	evs := []agent.Event{
		agent.Command{Agent: "claude", Key: "c1", Session: "s1", Dir: "/repo/x", At: at, Text: "make", Tool: "Bash"},
		agent.FileWrite{Agent: "claude", Key: "w1", Session: "s1", Path: "/repo/x/main.go", At: at.Add(time.Second), Tool: "Edit"},
		agent.Command{Agent: "claude", Key: "c2", Session: "s1", Dir: "/repo/x", At: at.Add(2 * time.Second), Text: "go test", Tool: "Bash"},
		agent.FileWrite{Agent: "codex", Key: "w2", Session: "s2", Path: "/repo/xy/a.txt", At: at.Add(2 * time.Second), Tool: "apply_patch"},
		agent.CommandResult{Agent: "claude", Key: "c2", Exit: 1, Failed: true},
	}
	if err := s.Apply("f", FileState{Size: 1, Offset: 1}, evs); err != nil {
		t.Fatal(err)
	}
	keys := func(q ActivityQuery) string {
		var k []string
		err := s.EachActivity(q, func(r ActivityRow) bool {
			k = append(k, r.Kind+":"+r.Key)
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(k, ",")
	}
	if got := keys(ActivityQuery{}); got != "w:w2,c:c2,w:w1,c:c1" {
		t.Errorf("all = %s", got)
	}
	// A project holds the commands run in it and the files written under it.
	if got := keys(ActivityQuery{CommandQuery: CommandQuery{Dir: "/Repo"}}); got != "" {
		t.Errorf("activity from a different directory = %s", got)
	}
	if got := keys(ActivityQuery{CommandQuery: CommandQuery{Dir: "/repo/x"}}); got != "c:c2,w:w1,c:c1" {
		t.Errorf("dir = %s", got)
	}
	if got := keys(ActivityQuery{CommandQuery: CommandQuery{Terms: []string{"main.go"}}}); got != "w:w1" {
		t.Errorf("terms = %s", got)
	}
	if got := keys(ActivityQuery{Kind: "w"}); got != "w:w2,w:w1" {
		t.Errorf("writes = %s", got)
	}
	// A status is a command's: writes have none.
	if got := keys(ActivityQuery{CommandQuery: CommandQuery{Failed: true}}); got != "c:c2" {
		t.Errorf("failed = %s", got)
	}
	var first []ActivityRow
	s.EachActivity(ActivityQuery{}, func(r ActivityRow) bool { first = append(first, r); return len(first) < 2 })
	l := first[1]
	if got := keys(ActivityQuery{CommandQuery: CommandQuery{Before: &CommandCursor{At: l.At, Agent: l.Agent, Kind: l.Kind, Key: l.Key}}}); got != "w:w1,c:c1" {
		t.Errorf("next page = %s", got)
	}
}

func TestCommandsAndTheirResults(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	evs := []agent.Event{
		agent.Command{Agent: "claude", Key: "s1/t1", Session: "s1", Dir: "/p", At: at, Text: "kubectl delete pod x", Tool: "Bash"},
		agent.Command{Agent: "codex", Key: "s2/c1", Session: "s2", Dir: "/q", At: at.Add(time.Minute), Text: "go test ./... 100%_done", Tool: "exec_command"},
		agent.CommandResult{Agent: "claude", Key: "s1/t1", Exit: -1, Failed: true},
		agent.CommandResult{Agent: "claude", Key: "s1/nope", Exit: 0},
	}
	if err := s.Apply("f", FileState{Size: 1, Offset: 1}, evs); err != nil {
		t.Fatal(err)
	}
	all, _ := s.Commands(CommandQuery{})
	if len(all) != 2 || all[0].Agent != "codex" || all[1].Failed == nil || !*all[1].Failed || all[0].Exit != nil {
		t.Fatalf("all = %+v", all)
	}
	if got, _ := s.Commands(CommandQuery{Terms: []string{"KUBECTL", "delete"}}); len(got) != 1 || got[0].Dir != "/p" {
		t.Errorf("terms = %+v", got)
	}
	// % and _ are text, not wildcards.
	if got, _ := s.Commands(CommandQuery{Terms: []string{"100%_"}}); len(got) != 1 {
		t.Errorf("literal %% = %+v", got)
	}
	if got, _ := s.Commands(CommandQuery{Terms: []string{"%"}, Agent: "claude"}); len(got) != 0 {
		t.Errorf("a %% matched everything: %+v", got)
	}
	// Read again (the call without its result line): the result stays.
	s.Apply("f", FileState{Size: 1, Offset: 1}, evs[:1])
	if got, _ := s.Commands(CommandQuery{Agent: "claude"}); got[0].Failed == nil {
		t.Error("a reread lost the result")
	}
	s.ResetFile("f")
	if got, _ := s.Commands(CommandQuery{}); len(got) != 0 {
		t.Error("ResetFile left commands")
	}
}

func TestACommandIsKeptWhereItWasFirstRead(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "c.db"))
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	c := agent.Command{Agent: "claude", Key: "toolu_1", Session: "first", Dir: "/p", At: at, Text: "make", Tool: "Bash"}
	s.Apply("a", FileState{Size: 1, Offset: 1}, []agent.Event{c})
	c.Session = "resumed"
	s.Apply("b", FileState{Size: 1, Offset: 1}, []agent.Event{c, agent.CommandResult{Agent: "claude", Key: "toolu_1", Exit: -1, Blocked: true}})
	got, _ := s.Commands(CommandQuery{})
	if len(got) != 1 || got[0].Session != "first" || !got[0].Blocked {
		t.Fatalf("= %+v", got)
	}
	s.ResetFile("b")
	if got, _ := s.Commands(CommandQuery{}); len(got) != 1 {
		t.Error("resetting the second file removed the first's command")
	}
}

func TestFileWrites(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "c.db"))
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	s.Apply("f", FileState{Size: 1, Offset: 1}, []agent.Event{
		agent.FileWrite{Agent: "claude", Key: "w1", Session: "s", Path: "/v/projects/a/x.md", At: at, Tool: "Write"},
		agent.FileWrite{Agent: "codex", Key: "S/c@0", Session: "S", Path: "/home/u/.claude/projects/-p/memory/y.md", At: at.Add(time.Minute), Tool: "apply_patch"},
		agent.FileWrite{Agent: "claude", Key: "w2", Session: "s", Path: "/elsewhere/z.go", At: at, Tool: "Edit"},
	})
	got, err := s.FileWrites([]string{"/v/"}, []string{"/memory/"})
	if err != nil || len(got) != 2 || got[0].Agent != "codex" {
		t.Errorf("= %+v %v", got, err)
	}
	if got, err := s.FileWrites([]string{"/V/", "/_/"}, []string{"/Memory/", "/%/"}); err != nil || len(got) != 0 {
		t.Errorf("path filters must be literal and case-sensitive: %+v %v", got, err)
	}
}

func TestFailedWriteOnlyDropsMatchingCall(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	events := []agent.Event{
		agent.FileWrite{Agent: "codex", Key: "call_a@0", Session: "s", Path: "/a"},
		agent.FileWrite{Agent: "codex", Key: "call_A@0", Session: "s", Path: "/b"},
		agent.CommandResult{Agent: "codex", Key: "call_a", Failed: true},
	}
	if err := s.Apply("f", FileState{Size: 1, Offset: 1}, events); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SessionWrites("codex", "s"); err != nil || len(got) != 1 || got[0].Path != "/b" {
		t.Fatalf("remaining writes = %+v, %v", got, err)
	}
}

func TestRefusedWritesAndResetFileLeaveNoRow(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "c.db"))
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	s.Apply("f", FileState{Size: 1, Offset: 1}, []agent.Event{
		agent.FileWrite{Agent: "claude", Key: "denied", Session: "s", Path: "/v/a.md", At: at, Tool: "Edit"},
		agent.FileWrite{Agent: "claude", Key: "ok", Session: "s", Path: "/v/b.md", At: at, Tool: "Edit"},
		agent.FileWrite{Agent: "codex", Key: "call_1@0", Session: "S", Path: "/v/c.md", At: at, Tool: "apply_patch"},
		agent.CommandResult{Agent: "claude", Key: "denied", Exit: -1, Blocked: true},
		agent.CommandResult{Agent: "claude", Key: "ok"},
		agent.CommandResult{Agent: "codex", Key: "call_1", Exit: 1, Failed: true},
	})
	got, _ := s.FileWrites([]string{"/v/"}, nil)
	if len(got) != 1 || got[0].Path != "/v/b.md" {
		t.Errorf("= %+v", got)
	}
	s.Apply("g", FileState{Size: 1, Offset: 1}, []agent.Event{agent.FileWrite{Agent: "claude", Key: "g1", Session: "s", Path: "/v/d.md", At: at, Tool: "Write"}})
	s.ResetFile("g")
	if got, _ := s.FileWrites([]string{"/v/"}, nil); len(got) != 1 {
		t.Errorf("ResetFile kept its writes: %+v", got)
	}
}

func TestCompactKeepsEachTablesRule(t *testing.T) {
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	b := compact([]agent.Event{
		agent.Usage{Agent: "claude", Key: "m1", Output: 5, At: at},
		agent.Title{Agent: "claude", Session: "s", Rank: 1, Title: "first"},
		agent.Usage{Agent: "claude", Key: "m1", Output: 9, At: at},
		agent.Command{Agent: "claude", Key: "t1", Text: "ls", At: at},
		agent.Usage{Agent: "claude", Key: "m1", Output: 7, At: at}, // less output: loses
		agent.Title{Agent: "claude", Session: "s", Rank: 1, Title: "last"},
		agent.CommandResult{Agent: "claude", Key: "t1", Exit: 2, Failed: true},
		agent.CommandResult{Agent: "claude", Key: "earlier", Exit: 1, Failed: true}, // its command was read before
		agent.CommandResult{Agent: "claude", Key: "t9"},                             // no command here: an UPDATE, as before
	})
	var usage []agent.Usage
	var titles []string
	var results []string
	for _, e := range b.events {
		switch e := e.(type) {
		case agent.Usage:
			usage = append(usage, e)
		case agent.Title:
			titles = append(titles, e.Title)
		case agent.CommandResult:
			results = append(results, e.Key)
		}
	}
	if len(usage) != 1 || usage[0].Output != 9 {
		t.Errorf("usage %+v", usage)
	}
	if len(titles) != 1 || titles[0] != "last" {
		t.Errorf("titles %v", titles)
	}
	if r, ok := b.results[rowKey{"claude", "t1"}]; !ok || r.Exit != 2 {
		t.Errorf("t1's result not with its command: %+v", b.results)
	}
	// t1 failed, so it still runs (its write goes); the others as before.
	if strings.Join(results, ",") != "t1,earlier,t9" {
		t.Errorf("results left %v", results)
	}
}

// The same events through Apply, compacted or not, leave the same rows.
func TestApplyAfterCompactMatchesEveryRowWritten(t *testing.T) {
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	evs := []agent.Event{
		agent.Usage{Agent: "claude", Key: "m1", Session: "s", Output: 5, Input: 1, At: at},
		agent.Usage{Agent: "claude", Key: "m1", Session: "s", Output: 9, Input: 1, At: at},
		agent.Command{Agent: "claude", Key: "t1", Session: "s", Dir: "/p", Text: "make", At: at, Tool: "Bash"},
		agent.FileWrite{Agent: "claude", Key: "t2", Session: "s", Path: "/p/a.go", At: at, Tool: "Edit"},
		agent.CommandResult{Agent: "claude", Key: "t1", Exit: 2, Failed: true},
		agent.CommandResult{Agent: "claude", Key: "t2", Exit: -1, Blocked: true},
	}
	s, _ := Open(filepath.Join(t.TempDir(), "c.db"))
	defer s.Close()
	if err := s.Apply("f", FileState{Size: 1, Offset: 1}, evs); err != nil {
		t.Fatal(err)
	}
	tot, _ := s.Since("claude", time.Time{})
	if tot.Output != 9 {
		t.Errorf("output %d, want 9", tot.Output)
	}
	cmds, _ := s.Commands(CommandQuery{Limit: 10})
	if len(cmds) != 1 || cmds[0].Exit == nil || *cmds[0].Exit != 2 || cmds[0].Failed == nil || !*cmds[0].Failed {
		t.Errorf("commands %+v", cmds)
	}
	if ws, _ := s.FileWrites([]string{"/p/"}, nil); len(ws) != 0 {
		t.Errorf("a refused write was kept: %+v", ws)
	}
}

// The last result of a command is its result, as when each was applied in
// turn: a failure followed by a success is a success.
func TestLastResultWinsAfterCompact(t *testing.T) {
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name   string
		first  agent.CommandResult
		second agent.CommandResult
		exit   int
		failed bool
	}{
		{"failed then ok", agent.CommandResult{Agent: "codex", Key: "k", Exit: 1, Failed: true}, agent.CommandResult{Agent: "codex", Key: "k", Exit: 0}, 0, false},
		{"ok then failed", agent.CommandResult{Agent: "codex", Key: "k", Exit: 0}, agent.CommandResult{Agent: "codex", Key: "k", Exit: 1, Failed: true}, 1, true},
	} {
		s, _ := Open(filepath.Join(t.TempDir(), "c.db"))
		err := s.Apply("f", FileState{Size: 1, Offset: 1}, []agent.Event{
			agent.Command{Agent: "codex", Key: "k", Session: "S", Dir: "/p", Text: "make", At: at, Tool: "exec_command"},
			agent.FileWrite{Agent: "codex", Key: "k@0", Session: "S", Path: "/p/x.go", At: at, Tool: "apply_patch"},
			c.first, c.second,
		})
		cmds, _ := s.Commands(CommandQuery{Limit: 10})
		if err != nil || len(cmds) != 1 || cmds[0].Exit == nil || *cmds[0].Exit != c.exit || cmds[0].Failed == nil || *cmds[0].Failed != c.failed {
			t.Errorf("%s: %v %+v", c.name, err, cmds)
		}
		// Either way one result failed, and a failed call wrote nothing.
		if ws, _ := s.FileWrites([]string{"/p/"}, nil); len(ws) != 0 {
			t.Errorf("%s: write kept %+v", c.name, ws)
		}
		s.Close()
	}
}

func TestOpenReadOnlyNeverWritesOrMigrates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cache.db")
	if _, err := OpenReadOnly(path); err == nil {
		t.Error("opened a cache that is not there")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a read-only open made a cache")
	}
	s, _ := Open(path)
	s.Apply("f", FileState{Size: 1, Offset: 1}, []agent.Event{agent.Prompt{Agent: "claude", Key: "k", Session: "s", Project: "/p", At: time.Now(), Text: "x"}})
	s.db.Exec(`PRAGMA user_version = 6`) // a cache from another hive
	s.Close()
	before, _ := os.Stat(path)
	if _, err := OpenReadOnly(path); !errors.Is(err, ErrOtherSchema) {
		t.Errorf("another schema: %v", err)
	}
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
		t.Error("the read-only open replaced or changed the cache")
	}
	// The same schema reads, and refuses writes.
	s, _ = Open(filepath.Join(dir, "ok.db"))
	s.Apply("f", FileState{Size: 1, Offset: 1}, []agent.Event{agent.Prompt{Agent: "claude", Key: "k", Session: "s", Project: "/p", At: time.Now(), Text: "x"}})
	s.Close()
	ro, err := OpenReadOnly(filepath.Join(dir, "ok.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if ss, err := ro.Sessions("", 10); err != nil || len(ss) != 1 {
		t.Errorf("read: %v %v", ss, err)
	}
	if err := ro.Apply("g", FileState{}, nil); err == nil {
		t.Error("a write went through a read-only store")
	}
}

func TestWritesBySessionAndToAPath(t *testing.T) {
	s, _ := Open(filepath.Join(t.TempDir(), "c.db"))
	defer s.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	s.Apply("f", FileState{Size: 1, Offset: 1}, []agent.Event{
		agent.FileWrite{Agent: "claude", Key: "w1", Session: "s1", Path: "/r/a.go", At: at, Tool: "Write"},
		agent.FileWrite{Agent: "claude", Key: "w2", Session: "s1", Path: "/r/a.go", At: at.Add(time.Minute), Tool: "Edit"},
		agent.FileWrite{Agent: "claude", Key: "w3", Session: "s1", Path: "/r/b.go", At: at, Tool: "Edit"},
		agent.FileWrite{Agent: "codex", Key: "c@0", Session: "s1", Path: "/r/a.go", At: at.Add(time.Hour), Tool: "apply_patch"}, // another agent's s1
		agent.FileWrite{Agent: "codex", Key: "c2@0", Session: "x9", Path: "/r/a.go", At: at.Add(2 * time.Hour), Tool: "apply_patch"},
	})
	ws, err := s.SessionWrites("claude", "s1")
	if err != nil || len(ws) != 3 || ws[0].Path != "/r/a.go" || ws[0].Tool != "Write" {
		t.Errorf("session writes %v %+v", err, ws)
	}
	to, err := s.WritesTo("/r/a.go")
	if err != nil || len(to) != 4 || to[0].Agent != "codex" || to[0].Session != "x9" {
		t.Errorf("writes to %v %+v", err, to)
	}
}

func TestModelsAreAnAgentsOwnNewestFirst(t *testing.T) {
	s := openTest(t)
	use := func(a, key, model string, at time.Duration) agent.Event {
		return agent.Usage{Agent: a, Key: key, Model: model, At: t0.Add(at), Output: 1}
	}
	s.Apply("f", FileState{}, []agent.Event{
		use("claude", "1", "claude-sonnet-5-5", time.Minute),
		use("claude", "2", "claude-opus-5-5", 3*time.Minute),
		use("claude", "3", "claude-sonnet-5-5", 2*time.Minute),
		use("claude", "4", "<synthetic>", 9*time.Minute),
		use("claude", "5", "", 9*time.Minute),
		use("codex", "6", "gpt-5.5-codex", 9*time.Minute),
	})
	got, err := s.Models("claude", 10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "claude-opus-5-5,claude-sonnet-5-5" {
		t.Errorf("models = %q", got)
	}
	if got, _ := s.Models("claude", 1); len(got) != 1 {
		t.Errorf("limit 1 = %q", got)
	}
}

func TestSessionActivityAndAutomation(t *testing.T) {
	s := openTest(t)
	evs := []agent.Event{
		agent.Prompt{Agent: "codex", Key: "a@1", Session: "a", Project: "/p", At: t0, Text: "one prompt, hours of work"},
		agent.Usage{Agent: "codex", Key: "a#u1", Session: "a", Project: "/p", At: t0.Add(3 * time.Hour), Input: 1},
		agent.Prompt{Agent: "codex", Key: "b@1", Session: "b", Project: "/p", At: t0.Add(time.Hour), Text: "review", Automated: true},
	}
	if err := s.Apply("f", FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	ss, err := s.Sessions("", 10)
	if err != nil || len(ss) != 2 {
		t.Fatalf("sessions = %+v, %v", ss, err)
	}
	if ss[0].ID != "a" || !ss[0].Last.Equal(t0.Add(3*time.Hour)) || ss[0].Automated {
		t.Errorf("activity: %+v", ss[0])
	}
	if !ss[1].Automated {
		t.Errorf("automated flag lost: %+v", ss[1])
	}
	one, ok, err := s.SessionOf("codex", "a")
	if err != nil || !ok || one.ID != "a" || one.Prompts != 1 {
		t.Errorf("SessionOf = %+v %v %v", one, ok, err)
	}
	if _, ok, _ := s.SessionOf("codex", "gone"); ok {
		t.Error("a missing session was found")
	}
}

// Lists rank by activity, but telling which running process is which
// session goes by the last prompt: an agent's turns in an older session
// must not make it look like the one a newer process was typed into.
func TestLastPromptIsKeptBesideActivity(t *testing.T) {
	s := openTest(t)
	evs := []agent.Event{
		agent.Prompt{Agent: "claude", Key: "a@1", Session: "a", Project: "/p", At: t0, Text: "start"},
		agent.Usage{Agent: "claude", Key: "a#u", Session: "a", Project: "/p", At: t0.Add(2 * time.Hour), Input: 1},
	}
	if err := s.Apply("f", FileState{}, evs); err != nil {
		t.Fatal(err)
	}
	ss, _ := s.Sessions("", 10)
	if len(ss) != 1 || !ss[0].LastPrompt.Equal(t0) || !ss[0].Last.Equal(t0.Add(2*time.Hour)) {
		t.Errorf("session = %+v", ss)
	}
}

func TestCachePathIsLiteralForAppAndReadOnlyCLI(t *testing.T) {
	for _, name := range []string{"cache?demo.db", "cache#one.db", "cache%23one.db"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, name)
			s, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			st, err := os.Stat(path)
			if err != nil || st.Size() == 0 {
				t.Fatalf("the selected cache was left empty: %v", err)
			}
			ro, err := OpenReadOnly(path)
			if err != nil {
				t.Fatal(err)
			}
			defer ro.Close()
			if _, err := ro.db.Exec("CREATE TABLE unexpected(x)"); err == nil {
				t.Error("read-only handle allowed a write")
			}
			files, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range files {
				if !strings.HasPrefix(entry.Name(), name) {
					t.Errorf("unexpected file %q", entry.Name())
				}
			}
		})
	}
}
