package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// parseFile runs a fresh parser over every line of a fixture, the way ingest
// does, and returns the events and the number of lines it rejected.
func parseFile(t *testing.T, path string, p agent.Parser) ([]agent.Event, int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var events []agent.Event
	bad := 0
	for _, line := range splitLines(data) {
		evs, err := p.Line(line)
		if err != nil {
			bad++
			continue
		}
		events = append(events, evs...)
	}
	return events, bad
}

func splitLines(b []byte) [][]byte {
	var out [][]byte
	start := 0
	for i, c := range b {
		if c == '\n' {
			if i > start {
				out = append(out, b[start:i])
			}
			start = i + 1
		}
	}
	return out
}

func usages(evs []agent.Event) []agent.Usage {
	var out []agent.Usage
	for _, e := range evs {
		if u, ok := e.(agent.Usage); ok {
			out = append(out, u)
		}
	}
	return out
}

func TestTranscriptUsage(t *testing.T) {
	evs, bad := parseFile(t, "testdata/projects/-home-u-proj/sess1.jsonl", newTranscriptParser())
	if bad != 1 {
		t.Errorf("rejected %d lines, want 1 (the non-JSON line)", bad)
	}
	us := usages(evs)
	// Two lines for msg_A (streamed), none for the zero-usage synthetic
	// message, none for the message without usage.
	if len(us) != 2 {
		t.Fatalf("got %d usage events, want 2: %+v", len(us), us)
	}
	// Both msg_A lines share one key, so ingest keeps one row for them.
	if us[0].Key != us[1].Key || us[0].Key != "msg_A/req_A" {
		t.Errorf("keys %q, %q; want both msg_A/req_A", us[0].Key, us[1].Key)
	}
	last := us[1]
	want := agent.Usage{
		Agent: "claude", Key: "msg_A/req_A", Session: "sess1", Project: "/home/u/proj",
		Model: "claude-opus-5-5", At: time.Date(2026, 9, 30, 10, 0, 6, 0, time.UTC),
		Input: 3, Output: 240, CacheRead: 20000, CacheWrite: 1000, CacheWrite1h: 600, Reasoning: 90,
	}
	if last != want {
		t.Errorf("got %+v\nwant %+v", last, want)
	}
}

func TestSubagentTranscriptsAreSources(t *testing.T) {
	a := &Adapter{Home: "testdata"}
	srcs, err := a.Sources()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range srcs {
		names = append(names, filepath.Base(s.Path))
	}
	found := map[string]bool{}
	for _, n := range names {
		found[n] = true
	}
	if !found["sess1.jsonl"] || !found["agent-x.jsonl"] {
		t.Errorf("sources %v; want the session and its subagent transcript", names)
	}
}

func TestTapQuota(t *testing.T) {
	p := newTapParser()
	line := []byte(`{"at":"2026-09-30T10:05:00Z","model":"claude-opus-5-5","rate_limits":{"five_hour":{"used_percentage":62.5,"resets_at":1790787480},"seven_day":{"used_percentage":41,"resets_at":1791010800},"seven_day_opus":null}}`)
	evs, err := p.Line(line)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 {
		t.Fatalf("got %d events, want 2 (null window skipped): %+v", len(evs), evs)
	}
	q := evs[0].(agent.Quota)
	want := agent.Quota{Agent: "claude", Window: "5h", ObservedAt: time.Date(2026, 9, 30, 10, 5, 0, 0, time.UTC),
		UsedPct: 62.5, ResetsAt: time.Unix(1790787480, 0).UTC()}
	if q != want {
		t.Errorf("got %+v\nwant %+v", q, want)
	}
	if w := evs[1].(agent.Quota).Window; w != "7d" {
		t.Errorf("second window %q, want 7d", w)
	}
}

func TestHistoryPrompts(t *testing.T) {
	evs, bad := parseFile(t, "testdata/history.jsonl", newHistoryParser())
	if bad != 0 {
		t.Errorf("rejected %d lines", bad)
	}
	if len(evs) != 2 {
		t.Fatalf("got %d prompts, want 2 (the line without a session is skipped)", len(evs))
	}
	p := evs[0].(agent.Prompt)
	want := agent.Prompt{Agent: "claude", Key: "sess1@1790758800000", Session: "sess1", Project: "/home/u/proj",
		At: time.UnixMilli(1790758800000).UTC(), Text: "fix the flaky test"}
	if p != want {
		t.Errorf("got %+v\nwant %+v", p, want)
	}
}

func TestTranscriptTitles(t *testing.T) {
	evs, _ := parseFile(t, "testdata/projects/-home-u-proj/sess1.jsonl", newTranscriptParser())
	var titles []agent.Title
	for _, e := range evs {
		if tt, ok := e.(agent.Title); ok {
			titles = append(titles, tt)
		}
	}
	if len(titles) != 2 || titles[0].Rank != agent.RankGenerated || titles[1].Rank != agent.RankUser ||
		titles[1].Title != "flaky-test hunt" || titles[1].Session != "sess1" {
		t.Errorf("titles = %+v", titles)
	}
}

func TestHistoryIsASource(t *testing.T) {
	srcs, _ := (&Adapter{Home: "testdata"}).Sources()
	for _, s := range srcs {
		if filepath.Base(s.Path) == "history.jsonl" {
			return
		}
	}
	t.Error("history.jsonl not among sources")
}

func TestBashCommandsAndTheirResults(t *testing.T) {
	p := newTranscriptParser()
	evs, err := p.Line([]byte(`{"type":"assistant","sessionId":"s","cwd":"/p","requestId":"r","timestamp":"2026-10-01T10:00:00Z","message":{"id":"m","model":"claude-opus-5-5","content":[{"type":"text","text":"x"},{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"kubectl get pods","description":"list"}},{"type":"tool_use","id":"t2","name":"Read","input":{"file_path":"/p/x"}}],"usage":{"input_tokens":1,"output_tokens":2}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var cmds []agent.Command
	usage := 0
	for _, e := range evs {
		switch e := e.(type) {
		case agent.Command:
			cmds = append(cmds, e)
		case agent.Usage:
			usage++
		}
	}
	if len(cmds) != 1 || cmds[0].Text != "kubectl get pods" || cmds[0].Key != "t1" || cmds[0].Dir != "/p" || usage != 1 {
		t.Fatalf("events = %+v", evs)
	}
	results := func(line string) []agent.CommandResult {
		evs, err := p.Line([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		var out []agent.CommandResult
		for _, e := range evs {
			if r, ok := e.(agent.CommandResult); ok {
				out = append(out, r)
			}
		}
		return out
	}
	// The exit is the result's first words; the rest is never read.
	if r := results(`{"type":"user","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 2\nError: forbidden TOKEN=abc"}]}}`); len(r) != 1 || r[0].Exit != 2 || !r[0].Failed || r[0].Blocked {
		t.Errorf("exit 2 = %+v", r)
	}
	// Refused, rejected or blocked: it never ran.
	if r := results(`{"type":"user","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","is_error":true,"content":"The user doesn't want to proceed with this tool use."}]}}`); len(r) != 1 || !r[0].Blocked || r[0].Failed {
		t.Errorf("rejected = %+v", r)
	}
	if r := results(`{"type":"user","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t3","content":[{"type":"text","text":"Command running in background with ID: b1"}]}]}}`); len(r) != 0 {
		t.Errorf("a background start is no end: %+v", r)
	}
	if r := results(`{"type":"user","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t4","content":"ok"}]}}`); len(r) != 1 || r[0].Exit != 0 || r[0].Failed {
		t.Errorf("success = %+v", r)
	}
}

func TestFileWrites(t *testing.T) {
	evs, _ := newTranscriptParser().Line([]byte(`{"type":"assistant","sessionId":"s","cwd":"/p","requestId":"r","timestamp":"2026-10-01T10:00:00Z","message":{"id":"m","model":"claude-opus-5-5","content":[{"type":"tool_use","id":"w1","name":"Write","input":{"file_path":"/home/u/.claude/projects/-p/memory/note.md","content":"x"}},{"type":"tool_use","id":"w2","name":"Edit","input":{"file_path":"rel.go"}},{"type":"tool_use","id":"r","name":"Read","input":{"file_path":"/p/x"}}],"usage":{"input_tokens":1,"output_tokens":1}}}`))
	var ws []agent.FileWrite
	for _, e := range evs {
		if w, ok := e.(agent.FileWrite); ok {
			ws = append(ws, w)
		}
	}
	if len(ws) != 2 || ws[0].Path != "/home/u/.claude/projects/-p/memory/note.md" || ws[1].Path != "/p/rel.go" || ws[0].Key != "w1" {
		t.Errorf("writes = %+v (a Read is no write)", ws)
	}
}

func TestMalformedLinesStillFailWithoutAWholeLineCheck(t *testing.T) {
	p := newTranscriptParser()
	for _, bad := range []string{
		`{"type":"assistant","message":{"id":"m"`, // cut off while being written
		`garbage`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t","content":"x"}]}`,
	} {
		if _, err := p.Line([]byte(bad)); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	// A line no event comes from is not decoded at all, whatever it holds.
	if evs, err := p.Line([]byte(`{"type":"progress","data":"` + strings.Repeat("x", 1<<16) + `"}`)); err != nil || evs != nil {
		t.Errorf("progress line: %v %v", evs, err)
	}
}

func BenchmarkUserLineWithAToolResult(b *testing.B) {
	line := []byte(`{"type":"user","sessionId":"s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":false,"content":"` +
		strings.Repeat(`line of output \"quoted\" `, 20000) + `"}]}}`)
	p := newTranscriptParser()
	b.SetBytes(int64(len(line)))
	for b.Loop() {
		p.Line(line)
	}
}

func TestResultHeadDecodesOnlyTheHead(t *testing.T) {
	for raw, want := range map[string]string{
		`"Exit code 2\nboom"`:                    "Exit code 2\nboom",
		`"say \"hi\" \\ / \/ done"`:              `say "hi" \ / / done`,
		`[{"type":"text","text":"Exit code 1"}]`: "Exit code 1",
		"\"stops at \\u00e9 here\"":              "stops at ",
		`"` + strings.Repeat("y", 500) + `"`:     strings.Repeat("y", headLen),
		`[]`:                                     "",
		`{"weird":true}`:                         "",
		`"unterminated`:                          "unterminated",
	} {
		if got := resultHead([]byte(raw)); got != want {
			t.Errorf("resultHead(%.30q) = %q, want %q", raw, got, want)
		}
	}
}

func TestToolResultsFromOneDecode(t *testing.T) {
	line := `{"type":"user","message":{"role":"user","content":[` +
		`{"type":"tool_result","tool_use_id":"a","content":"Exit code 3\nnope"},` +
		`{"type":"tool_result","tool_use_id":"b","is_error":true,"content":[{"type":"text","text":"The user doesn't want to proceed"}]},` +
		`{"type":"tool_result","tool_use_id":"c","content":"Command running in background with ID: x"},` +
		`{"type":"text","text":"tool_result"}]}}`
	evs, err := newTranscriptParser().Line([]byte(line))
	if err != nil || len(evs) != 2 {
		t.Fatalf("%v %v", evs, err)
	}
	a, b := evs[0].(agent.CommandResult), evs[1].(agent.CommandResult)
	if a.Key != "a" || a.Exit != 3 || !a.Failed || b.Key != "b" || !b.Blocked {
		t.Errorf("%+v %+v", a, b)
	}
	// A prompt whose text mentions a tool_result is a string, not parts.
	if evs, err := newTranscriptParser().Line([]byte(`{"type":"user","message":{"content":"what is a \"tool_result\"?"}}`)); err != nil || evs != nil {
		t.Errorf("plain prompt: %v %v", evs, err)
	}
}

func TestFinalAnswersExcludeToolsAndReasoning(t *testing.T) {
	p := newTranscriptParser()
	var answers []agent.Answer
	for _, line := range []string{
		`{"type":"assistant","sessionId":"s","cwd":"/repo","timestamp":"2026-10-01T10:00:00Z","message":{"id":"a","stop_reason":"end_turn","content":[{"type":"text","text":"final explanation"}]}}`,
		`{"type":"assistant","sessionId":"s","message":{"id":"b","stop_reason":"tool_use","content":[{"type":"text","text":"tool preamble"},{"type":"tool_use","name":"Read","input":{}}]}}`,
		`{"type":"assistant","sessionId":"s","message":{"id":"c","content":[{"type":"thinking","thinking":"private reasoning"}]}}`,
		`{"type":"user","sessionId":"s","message":{"content":[{"type":"tool_result","tool_use_id":"r","content":"tool output"}]}}`,
	} {
		evs, err := p.Line([]byte(line))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range evs {
			if a, ok := e.(agent.Answer); ok {
				answers = append(answers, a)
			}
		}
	}
	if len(answers) != 1 || answers[0].Text != "final explanation" || answers[0].Session != "s" || answers[0].Project != "/repo" {
		t.Fatalf("answers = %+v", answers)
	}
}
