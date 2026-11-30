package copilot

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

const fixture = "testdata/session-state/5e55a0b1-0000-4000-8000-000000000001/events.jsonl"

func parse(t *testing.T) ([]agent.Usage, []agent.Quota) {
	t.Helper()
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	p := newParser()
	var us []agent.Usage
	var qs []agent.Quota
	for _, l := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		evs, err := p.Line(l)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range evs {
			switch e := e.(type) {
			case agent.Usage:
				us = append(us, e)
			case agent.Quota:
				qs = append(qs, e)
			}
		}
	}
	return us, qs
}

func TestUsage(t *testing.T) {
	us, _ := parse(t)
	if len(us) != 2 {
		t.Fatalf("got %d usage events, want 2", len(us))
	}
	want := agent.Usage{Agent: "copilot", Key: "call-1", Session: "5e55a0b1-0000-4000-8000-000000000001",
		Project: "/home/u/dotfiles", Model: "gpt-6-astra", At: time.Date(2026, 9, 29, 16, 40, 0, 0, time.UTC),
		Input: 1000, Output: 120, CacheRead: 8000}
	if us[0] != want {
		t.Errorf("got %+v\nwant %+v", us[0], want)
	}
	if us[1].Input != 500 || us[1].CacheRead != 0 {
		t.Errorf("no cached details: input %d cache %d, want 500 0", us[1].Input, us[1].CacheRead)
	}
}

func TestQuotaLimitedAndUnlimited(t *testing.T) {
	_, qs := parse(t)
	byWin := map[string]agent.Quota{}
	for _, q := range qs {
		byWin[q.Window] = q
	}
	p, ok := byWin["premium"]
	if !ok {
		t.Fatalf("no premium window in %+v", qs)
	}
	if p.Unlimited || p.UsedPct != 71 || p.Used != 213 || p.Limit != 300 {
		t.Errorf("premium = %+v; want 71%% of 300, 213 used", p)
	}
	if !p.ResetsAt.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("reset %v", p.ResetsAt)
	}
	c := byWin["chat"]
	if !c.Unlimited || c.Used != 3 || c.UsedPct != 0 {
		t.Errorf("chat = %+v; want unlimited, 3 used, no percentage", c)
	}
}

func TestVersionFromSessionStart(t *testing.T) {
	a := &Adapter{Home: "testdata"}
	if v := a.versionFromSessions(); v != "1.0.88" {
		t.Errorf("version %q, want 1.0.88", v)
	}
}

func TestPrompts(t *testing.T) {
	data, _ := os.ReadFile(fixture)
	p := newParser()
	var prompts []agent.Prompt
	for _, l := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		evs, _ := p.Line(l)
		for _, e := range evs {
			if pr, ok := e.(agent.Prompt); ok {
				prompts = append(prompts, pr)
			}
		}
	}
	if len(prompts) != 2 || prompts[0].Text != "hello" || prompts[1].Text != "why is the prompt slow" ||
		prompts[1].Project != "/home/u/dotfiles" || prompts[1].Key != "e5" {
		t.Errorf("prompts = %+v", prompts)
	}
}

func TestShellCommands(t *testing.T) {
	p := newParser()
	lines := []string{
		`{"type":"session.start","data":{"sessionId":"S","context":{"cwd":"/repo"}},"timestamp":"2026-10-01T10:00:00Z"}`,
		`{"type":"tool.execution_start","data":{"toolCallId":"a","toolName":"bash","arguments":{"command":"sudo dnf install x"}},"timestamp":"2026-10-01T10:00:01Z"}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"a","success":true,"shellExecution":{"exitCode":1},"result":{"content":"no"}},"timestamp":"2026-10-01T10:00:02Z"}`,
		`{"type":"tool.execution_start","data":{"toolCallId":"v","toolName":"view","arguments":{"path":"/repo/x"}},"timestamp":"2026-10-01T10:00:03Z"}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"v","success":false},"timestamp":"2026-10-01T10:00:04Z"}`,
		`{"type":"tool.execution_start","data":{"toolCallId":"b","toolName":"bash","arguments":{"command":"npm run dev","mode":"async"}},"timestamp":"2026-10-01T10:00:05Z"}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"b","success":true},"timestamp":"2026-10-01T10:00:06Z"}`,
	}
	var evs []agent.Event
	for _, l := range lines {
		e, err := p.Line([]byte(l))
		if err != nil {
			t.Fatal(err)
		}
		evs = append(evs, e...)
	}
	if len(evs) != 3 {
		t.Fatalf("events = %+v (an async start has no exit)", evs)
	}
	c, _ := evs[0].(agent.Command)
	r, _ := evs[1].(agent.CommandResult)
	if c.Text != "sudo dnf install x" || c.Dir != "/repo" || c.Key != "S/a" || r.Exit != 1 || !r.Failed {
		t.Errorf("= %+v", evs)
	}
}

func TestAPromptAboutTheMarkerIsStillAPrompt(t *testing.T) {
	p := newParser()
	evs, err := p.Line([]byte(`{"type":"user.message","data":{"content":"why is \"tool.execution_start\" skipped?"},"timestamp":"2026-10-01T10:00:00Z"}`))
	if err != nil || len(evs) != 1 {
		t.Fatalf("%+v %v", evs, err)
	}
	if _, ok := evs[0].(agent.Prompt); !ok {
		t.Errorf("= %+v", evs[0])
	}
}

func TestFileWrites(t *testing.T) {
	p := newParser()
	p.Line([]byte(`{"type":"session.start","data":{"sessionId":"S","context":{"cwd":"/repo"}},"timestamp":"2026-10-01T10:00:00Z"}`))
	a, _ := p.Line([]byte(`{"type":"tool.execution_start","data":{"toolCallId":"e","toolName":"edit","arguments":{"path":"/repo/a.go"}},"timestamp":"2026-10-01T10:00:01Z"}`))
	v, _ := p.Line([]byte(`{"type":"tool.execution_start","data":{"toolCallId":"v","toolName":"str_replace_editor","arguments":{"command":"view","path":"/repo/b.go"}},"timestamp":"2026-10-01T10:00:02Z"}`))
	if len(a) != 1 || a[0].(agent.FileWrite).Path != "/repo/a.go" || len(v) != 0 {
		t.Errorf("edit %+v, view %+v", a, v)
	}
}

// The file index may have persisted the start before its result arrives. A
// failed write must disappear both within one scan and across separate scans.
func TestFailedWritesDoNotRemainAttributed(t *testing.T) {
	for _, tool := range []struct {
		name, args string
		count      int
	}{
		{"edit", `{"path":"/repo/a.go"}`, 1},
		{"create", `{"path":"/repo/b.go"}`, 1},
		{"apply_patch", `{"input":"*** Begin Patch\n*** Update File: a.go\n@@\n-x\n+y\n*** Add File: b.go\n+new\n*** End Patch"}`, 2},
	} {
		for _, outcome := range []struct {
			name, result string
			keep         bool
		}{
			{"failed", `,"success":false,"result":{"content":"edit failed"}`, false},
			{"refused", `,"success":false,"error":{"message":"Permission denied"}`, false},
			{"succeeded", `,"success":true`, true},
			{"unknown", ``, true},
		} {
			for _, split := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%s/split=%t", tool.name, outcome.name, split), func(t *testing.T) {
					p := newParser()
					p.Line([]byte(`{"type":"session.start","data":{"sessionId":"S","context":{"cwd":"/repo"}}}`))
					start, err := p.Line([]byte(`{"type":"tool.execution_start","data":{"toolCallId":"w","toolName":"` + tool.name + `","arguments":` + tool.args + `},"timestamp":"2026-10-01T10:00:00Z"}`))
					if err != nil || len(start) != tool.count {
						t.Fatalf("start: %v %v", start, err)
					}
					end, err := p.Line([]byte(`{"type":"tool.execution_complete","data":{"toolCallId":"w"` + outcome.result + `}}`))
					if err != nil {
						t.Fatal(err)
					}
					s, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
					if err != nil {
						t.Fatal(err)
					}
					defer s.Close()
					if split {
						if err = s.Apply("fixture", store.FileState{}, start); err != nil {
							t.Fatal(err)
						}
						start = nil
					}
					if err = s.Apply("fixture", store.FileState{}, append(start, end...)); err != nil {
						t.Fatal(err)
					}
					writes, err := s.SessionWrites("copilot", "S")
					if err != nil {
						t.Fatal(err)
					}
					want := 0
					if outcome.keep {
						want = tool.count
					}
					if len(writes) != want {
						t.Fatalf("attributed writes = %+v; want %d", writes, want)
					}
				})
			}
		}
	}
}

func TestFinalAnswersExcludeToolsAndReasoning(t *testing.T) {
	p := newParser()
	var answers []agent.Answer
	for _, line := range []string{
		`{"type":"session.start","data":{"sessionId":"s","context":{"cwd":"/repo"}}}`,
		`{"type":"assistant.message","id":"a","timestamp":"2026-10-01T10:00:00Z","data":{"content":"final explanation"}}`,
		`{"type":"assistant.message","id":"b","data":{"content":"tool preamble","toolRequests":[{"name":"view"}]}}`,
		`{"type":"assistant.message_delta","id":"a","data":{"content":"partial"}}`,
		`{"type":"tool.execution_complete","data":{"toolCallId":"r","success":true,"result":{"content":"tool output"}}}`,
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
