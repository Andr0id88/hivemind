package codex

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

const fixture = "testdata/sessions/2026/09/30/rollout-2026-09-30T10-00-00-0199aaaa-0000-7000-8000-000000000001.jsonl"

func parse(t *testing.T) ([]agent.Usage, []agent.Quota) {
	t.Helper()
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	p := newParser(fixture)
	var us []agent.Usage
	var qs []agent.Quota
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		evs, err := p.Line(line)
		if err != nil {
			t.Fatalf("line %s: %v", line, err)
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

func TestUsageIsDeltaOfCumulativeTotals(t *testing.T) {
	us, _ := parse(t)
	// Line 4 starts from zero, line 5 repeats line 4 (no event), line 6 adds
	// to it, and line 7's total is lower -- a new baseline, counted whole.
	if len(us) != 3 {
		t.Fatalf("got %d usage events, want 3: %+v", len(us), us)
	}
	type tok struct{ in, out, cr, rs int64 }
	want := []tok{{400, 100, 600, 40}, {600, 200, 1400, 10}, {500, 20, 0, 0}}
	for i, u := range us {
		got := tok{u.Input, u.Output, u.CacheRead, u.Reasoning}
		if got != want[i] {
			t.Errorf("event %d: got %+v, want %+v", i, got, want[i])
		}
		if u.Session != "0199aaaa-0000-7000-8000-000000000001" || u.Project != "/home/u/proj" || u.Model != "gpt-5.5-codex" {
			t.Errorf("event %d: session/project/model = %q %q %q", i, u.Session, u.Project, u.Model)
		}
	}
	if us[0].Key == us[1].Key {
		t.Errorf("distinct turns share key %q", us[0].Key)
	}
}

func TestRereadGivesSameKeys(t *testing.T) {
	a, _ := parse(t)
	b, _ := parse(t)
	for i := range a {
		if a[i].Key != b[i].Key {
			t.Errorf("key %d changed between reads: %q vs %q", i, a[i].Key, b[i].Key)
		}
	}
}

func TestQuotaWindowsNamedByLength(t *testing.T) {
	_, qs := parse(t)
	type q struct {
		w   string
		pct float64
	}
	var got []q
	for _, x := range qs {
		got = append(got, q{x.Window, x.UsedPct})
		if x.Plan != "plus" && x.Window != "base_model_inference · 7d" {
			t.Errorf("plan %q, want plus", x.Plan)
		}
	}
	// The 300-minute primary is 5h and the 10080-minute one is 7d whichever
	// slot it came in; another limit is named by the model it limits; a
	// limit with no windows adds nothing.
	want := []q{{"7d", 10}, {"7d", 11}, {"5h", 20}, {"7d", 12}, {"base_model_inference · 7d", 99}}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("quota %d: got %+v, want %+v", i, got[i], want[i])
		}
	}
	if !qs[2].ResetsAt.Equal(time.Unix(1790780400, 0)) {
		t.Errorf("resets_at %v", qs[2].ResetsAt)
	}
}

func TestSourcesFindRollouts(t *testing.T) {
	srcs, err := (&Adapter{Home: "testdata"}).Sources()
	if err != nil {
		t.Fatal(err)
	}
	if len(srcs) != 2 || filepath.Base(srcs[0].Path) != filepath.Base(fixture) {
		t.Errorf("sources %+v", srcs)
	}
}

func TestPromptsSkipInjectedMessages(t *testing.T) {
	data, _ := os.ReadFile(fixture)
	p := newParser(fixture)
	var prompts []agent.Prompt
	for _, l := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		evs, err := p.Line(l)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range evs {
			if pr, ok := e.(agent.Prompt); ok {
				prompts = append(prompts, pr)
			}
		}
	}
	// AGENTS.md and <environment_context> are codex's own; only one prompt
	// was typed, in two parts.
	if len(prompts) != 1 || prompts[0].Text != "review the parser\nand the tests" || prompts[0].Project != "/home/u/proj" {
		t.Errorf("prompts = %+v", prompts)
	}
}

func TestThreadNameTitles(t *testing.T) {
	srcs, _ := (&Adapter{Home: "testdata"}).Sources()
	var idx *agent.Source
	for i := range srcs {
		if filepath.Base(srcs[i].Path) == "session_index.jsonl" {
			idx = &srcs[i]
		}
	}
	if idx == nil {
		t.Fatal("session_index.jsonl not a source")
	}
	data, _ := os.ReadFile(idx.Path)
	evs, err := idx.NewParser().Line(bytes.TrimSpace(data))
	if err != nil || len(evs) != 1 {
		t.Fatalf("events %+v, %v", evs, err)
	}
	tt := evs[0].(agent.Title)
	if tt.Title != "Parser review" || tt.Rank != agent.RankUser || tt.Session != "0199aaaa-0000-7000-8000-000000000001" {
		t.Errorf("title = %+v", tt)
	}
}

func TestPerModelLimitKeyedByID(t *testing.T) {
	// The same limit once without its display name, once with: one window.
	p := newParser(fixture)
	a, _ := p.Line([]byte(`{"timestamp":"2026-09-30T10:00:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"limit_id":"base_model_inference","limit_name":null,"primary":{"used_percent":1,"window_minutes":10080}}}}`))
	b, _ := p.Line([]byte(`{"timestamp":"2026-09-30T10:01:00Z","type":"event_msg","payload":{"type":"token_count","rate_limits":{"limit_id":"base_model_inference","limit_name":"gpt-reserve","primary":{"used_percent":2,"window_minutes":10080}}}}`))
	qa, qb := a[0].(agent.Quota), b[0].(agent.Quota)
	if qa.Window != qb.Window || qa.Window != "base_model_inference · 7d" {
		t.Errorf("windows %q and %q; want one key by limit id", qa.Window, qb.Window)
	}
	if qb.Label != "gpt-reserve · 7d" {
		t.Errorf("label = %q, want the model's name", qb.Label)
	}
}

func TestShellCommands(t *testing.T) {
	p := newParser("/x/rollout-2026-10-01T10-00-00-0199cccc-0000-7000-8000-000000000001.jsonl")
	script := `const a = text(await tools.exec_command({cmd:"rm -rf build", workdir:"/repo/b"})); const c = await tools.exec_command({cmd:"go test ./..."});`
	sj, _ := json.Marshal(script)
	lines := []string{
		`{"timestamp":"2026-10-01T10:00:00Z","type":"session_meta","payload":{"id":"S","cwd":"/repo"}}`,
		`{"timestamp":"2026-10-01T10:00:01Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"a","arguments":"{\"cmd\":\"git push --force\",\"workdir\":\"/repo/sub\"}"}}`,
		`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"function_call_output","call_id":"a","output":"Chunk ID: 1\nProcess exited with code 1\nOutput:\nrejected"}}`,
		`{"timestamp":"2026-10-01T10:00:03Z","type":"response_item","payload":{"type":"local_shell_call","call_id":"b","action":{"type":"exec","command":["bash","-lc","ls -la"]}}}`,
		`{"timestamp":"2026-10-01T10:00:04Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c","input":` + string(sj) + `}}`,
		`{"timestamp":"2026-10-01T10:00:05Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c","output":[{"type":"input_text","text":"Script running with cell ID 7\nWall time 10.0 seconds"}]}}`,
		`{"timestamp":"2026-10-01T10:00:06Z","type":"response_item","payload":{"type":"function_call","name":"wait","call_id":"w","arguments":"{\"cell_id\":7,\"yield_time_ms\":1000}"}}`,
		`{"timestamp":"2026-10-01T10:00:07Z","type":"response_item","payload":{"type":"function_call_output","call_id":"w","output":"Script completed\n{\"exit_code\":0}\n{\"exit_code\":2}"}}`,
		`{"timestamp":"2026-10-01T10:00:08Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"d","input":"console.log(1+2)"}}`,
		`{"timestamp":"2026-10-01T10:00:09Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"e","arguments":"{\"cmd\":\"make serve\"}"}}`,
		`{"timestamp":"2026-10-01T10:00:10Z","type":"response_item","payload":{"type":"function_call_output","call_id":"e","output":"Process running with session ID 3\nOutput:\n{\"exit_code\":9}"}}`,
		`{"timestamp":"2026-10-01T10:00:11Z","type":"response_item","payload":{"type":"function_call","name":"write_stdin","call_id":"f","arguments":"{\"session_id\":3,\"chars\":\"\"}"}}`,
		`{"timestamp":"2026-10-01T10:00:12Z","type":"response_item","payload":{"type":"function_call_output","call_id":"f","output":"Process exited with code 130\nOutput:\n"}}`,
		`{"timestamp":"2026-10-01T10:00:13Z","type":"response_item","payload":{"type":"function_call","name":"update_plan","call_id":"g","arguments":"{}"}}`,
		`{"timestamp":"2026-10-01T10:00:14Z","type":"response_item","payload":{"type":"function_call_output","call_id":"g","output":"Process exited with code 9"}}`,
	}
	var cmds []agent.Command
	res := map[string]agent.CommandResult{}
	for _, l := range lines {
		evs, err := p.Line([]byte(l))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range evs {
			switch e := e.(type) {
			case agent.Command:
				cmds = append(cmds, e)
			case agent.CommandResult:
				res[e.Key] = e
			}
		}
	}
	if len(cmds) != 5 || cmds[0].Text != "git push --force" || cmds[0].Dir != "/repo/sub" || cmds[0].Key != "S/a" ||
		cmds[1].Text != "ls -la" || cmds[1].Dir != "/repo" || cmds[2].Text != "rm -rf build" || cmds[2].Dir != "/repo/b" || cmds[2].Key != "S/c#0" ||
		cmds[3].Text != "go test ./..." || cmds[4].Text != "make serve" {
		t.Fatalf("commands = %+v (a script with no exec_command is no command)", cmds)
	}
	if r := res["S/a"]; r.Exit != 1 || !r.Failed {
		t.Errorf("a = %+v", r)
	}
	if res["S/c#0"].Exit != 0 || res["S/c#0"].Failed || res["S/c#1"].Exit != 2 || !res["S/c#1"].Failed {
		t.Errorf("a script's commands each end their own way, after its wait: %+v", res)
	}
	if r, ok := res["S/e"]; !ok || r.Exit != 130 {
		t.Errorf("a running command ends in its write_stdin: %+v (not the 9 in its output)", r)
	}
	if len(res) != 4 {
		t.Errorf("results = %+v (a plan update is no command)", res)
	}
}

func TestAPromptAboutTheMarkersIsStillAPrompt(t *testing.T) {
	p := newParser("/x/rollout-2026-10-01T10-00-00-0199cccc-0000-7000-8000-000000000002.jsonl")
	evs, err := p.Line([]byte(`{"timestamp":"2026-10-01T10:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"why does \"function_call\" not match?"}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 1 {
		t.Fatalf("events = %+v", evs)
	}
	if _, ok := evs[0].(agent.Prompt); !ok {
		t.Errorf("= %+v", evs[0])
	}
}

func TestFileWrites(t *testing.T) {
	p := newParser("/x/rollout-2026-10-01T10-00-00-0199cccc-0000-7000-8000-000000000003.jsonl")
	p.Line([]byte(`{"timestamp":"2026-10-01T10:00:00Z","type":"session_meta","payload":{"id":"S","cwd":"/repo"}}`))
	evs, _ := p.Line([]byte(`{"timestamp":"2026-10-01T10:00:01Z","type":"response_item","payload":{"type":"custom_tool_call","name":"apply_patch","call_id":"a","input":"*** Begin Patch\n*** Update File: internal/x.go\n*** Add File: /abs/y.md\n*** End Patch"}}`))
	if len(evs) != 2 || evs[0].(agent.FileWrite).Path != "/repo/internal/x.go" || evs[1].(agent.FileWrite).Path != "/abs/y.md" {
		t.Errorf("writes = %+v", evs)
	}
}

// Codex writes in session_meta whether a session is its own (a Guardian
// review, a sub-agent, codex exec): its prompts are not the user's work.
func TestAutomatedSessionsAreMarked(t *testing.T) {
	for name, c := range map[string]struct {
		meta string
		want bool
	}{
		"guardian":    {`{"timestamp":"2026-10-06T07:11:21.240Z","type":"session_meta","payload":{"id":"g1","cwd":"/r","originator":"codex-tui","source":{"subagent":{"other":"guardian"}},"thread_source":"guardian_review","parent_thread_id":"p1"}}`, true},
		"child":       {`{"timestamp":"2026-10-06T07:11:21.240Z","type":"session_meta","payload":{"id":"g2","cwd":"/r","originator":"codex-tui","source":"vscode","parent_thread_id":"p1"}}`, true},
		"exec":        {`{"timestamp":"2026-10-06T07:11:21.240Z","type":"session_meta","payload":{"id":"g3","cwd":"/r","originator":"codex_exec","source":"exec"}}`, true},
		"interactive": {`{"timestamp":"2026-10-06T07:11:21.240Z","type":"session_meta","payload":{"id":"u1","cwd":"/r","originator":"codex-tui","source":"vscode","thread_source":"user"}}`, false},
	} {
		p := newParser("/x/rollout-2026-10-06T09-11-21-" + name + ".jsonl")
		if _, err := p.Line([]byte(c.meta)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		evs, err := p.Line([]byte(`{"timestamp":"2026-10-06T07:12:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"do the thing"}]}}`))
		if err != nil || len(evs) != 1 {
			t.Fatalf("%s: %v %+v", name, err, evs)
		}
		if got := evs[0].(agent.Prompt).Automated; got != c.want {
			t.Errorf("%s: automated = %v", name, got)
		}
	}
}

func TestFinalAnswersExcludeToolsAndReasoning(t *testing.T) {
	p := newParser("session.jsonl")
	var answers []agent.Answer
	for _, line := range []string{
		`{"type":"session_meta","payload":{"id":"s","cwd":"/repo"}}`,
		`{"type":"response_item","timestamp":"2026-10-01T10:00:00Z","payload":{"type":"message","role":"assistant","channel":"final","content":[{"type":"output_text","text":"final explanation"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"assistant","channel":"analysis","content":[{"type":"output_text","text":"private reasoning"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"assistant","channel":"commentary","content":[{"type":"output_text","text":"tool preamble"}]}}`,
		`{"type":"response_item","payload":{"type":"function_call_output","call_id":"r","output":"tool output"}}`,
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
