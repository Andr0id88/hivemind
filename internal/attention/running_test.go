package attention

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func session(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	f := filepath.Join(dir, "s1.jsonl")
	if err := os.WriteFile(f, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "s1", "subagents")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	return f, sub
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

const subLines = `{"type":"user","isSidechain":true,"timestamp":"2026-10-01T10:00:02Z","message":{"content":"Implement it"}}
{"type":"assistant","isSidechain":true,"timestamp":"2026-10-01T10:00:03Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"x1","name":"Read","input":{"file_path":"/r/novabot.go"}}]}}
{"type":"user","isSidechain":true,"timestamp":"2026-10-01T10:00:04Z","message":{"content":[{"type":"tool_result","tool_use_id":"x1"}]}}
{"type":"assistant","isSidechain":true,"timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"x2","name":"Bash","input":{"command":"make check"}}]}}
`

func TestRunningSubagent(t *testing.T) {
	f, sub := session(t)
	write(t, filepath.Join(sub, "agent-ag1.meta.json"), `{"agentType":"general-purpose","description":"Implement Task 8: options","toolUseId":"a1"}`)
	write(t, filepath.Join(sub, "agent-ag1.jsonl"), subLines)
	got := Running(f, []Launch{{Call: "a1", Tool: "Agent", ID: "ag1", What: "running a subagent", At: t0}})
	want := Task{Kind: "agent", Label: "Implement Task 8: options", Since: t0, Activity: "running make check", Calls: 2}
	if len(got) != 1 || got[0] != want {
		t.Errorf("Running = %+v, want %+v", got, want)
	}
}

func TestRunningSubagentResumedBySendMessage(t *testing.T) {
	f, sub := session(t)
	write(t, filepath.Join(sub, "agent-ag1.meta.json"), `{"description":"Review Task 7","toolUseId":"first"}`)
	write(t, filepath.Join(sub, "agent-ag1.jsonl"), subLines)
	got := Running(f, []Launch{{Call: "s9", Tool: "SendMessage", ID: "ag1", What: "using SendMessage", At: t0}})
	if len(got) != 1 || got[0].Kind != "agent" || got[0].Label != "Review Task 7" {
		t.Errorf("Running = %+v", got)
	}
}

func TestRunningShellsMonitorsWorkflows(t *testing.T) {
	f, sub := session(t)
	os.RemoveAll(filepath.Dir(sub)) // shells only: no subagents directory
	got := Running(f, []Launch{
		{Tool: "Bash", ID: "b1", What: "running make", At: t0},
		{Tool: "Monitor", ID: "m1", What: "using Monitor", At: t0},
		{Tool: "Workflow", ID: "w1", What: "using Workflow", At: t0},
		{Tool: "Skill", What: "using Skill", At: t0},
	})
	kinds := []string{"shell", "monitor", "workflow", "skill"}
	labels := []string{"background shell", "monitor", "workflow", "forked skill"}
	if len(got) != 4 {
		t.Fatalf("Running = %+v", got)
	}
	for i := range got {
		if got[i].Kind != kinds[i] || got[i].Label != labels[i] || got[i].Calls != 0 {
			t.Errorf("row %d = %+v", i, got[i])
		}
	}
	if got[0].Activity != "running make" {
		t.Errorf("shell activity = %q", got[0].Activity)
	}
}

func TestRunningSubagentWithoutFiles(t *testing.T) {
	f, _ := session(t)
	got := Running(f, []Launch{{Tool: "Agent", ID: "nofile", What: "running a subagent", At: t0}})
	if len(got) != 1 || got[0].Label != "subagent" || got[0].Activity != "running a subagent" {
		t.Errorf("Running = %+v", got)
	}
}

func TestRunningNeverFollowsAnIdOutOfTheDirectory(t *testing.T) {
	f, sub := session(t)
	// subagents/agent-/../../agent-x is the session directory's agent-x.
	write(t, filepath.Join(filepath.Dir(sub), "agent-x.meta.json"), `{"description":"outside"}`)
	got := Running(f, []Launch{{Tool: "Agent", ID: "/../../agent-x", What: "running a subagent", At: t0}})
	if len(got) != 1 || got[0].Label != "subagent" {
		t.Errorf("an id with a path in it named a file: %+v", got)
	}
}

func TestCallsCountsWhatIsAppendedAndOnlyWholeLines(t *testing.T) {
	_, sub := session(t)
	p := filepath.Join(sub, "agent-c.jsonl")
	call := `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"tool_use","id":"%d","name":"Read"}]}}` + "\n"
	write(t, p, sprintf(call, 1)+sprintf(call, 2)+`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"tool_u`)
	if n := calls(p); n != 2 {
		t.Errorf("a half-written line counted: %d", n)
	}
	f, _ := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`se","id":"3","name":"Read"}]}}` + "\n" + sprintf(call, 4))
	f.Close()
	if n := calls(p); n != 4 {
		t.Errorf("after appending = %d", n)
	}
	write(t, p, sprintf(call, 1))
	if n := calls(p); n != 1 {
		t.Errorf("a rewritten, shorter file = %d", n)
	}
	_ = time.Second
}

func sprintf(f string, a ...any) string { return fmt.Sprintf(f, a...) }

func TestDetailOnlyForClaude(t *testing.T) {
	f, _ := session(t)
	s := Status{launches: []Launch{{Tool: "Bash", ID: "b1", What: "running make", At: t0}}}
	if _, r := detail("claude", f, nil, s, t.TempDir(), t0); len(r) != 1 || r[0].Kind != "shell" {
		t.Errorf("claude rows = %+v", r)
	}
	if p, r := detail("codex", f, nil, s, t.TempDir(), t0); p != nil || r != nil {
		t.Errorf("codex = %+v %+v", p, r)
	}
}
