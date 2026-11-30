package attention

import (
	"strings"
	"testing"
	"time"
)

func lines(s ...string) []string { return s }

var t0 = time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

func TestClaudeStates(t *testing.T) {
	ended := Classify("claude", lines(
		`{"type":"user","timestamp":"2026-10-01T10:00:00Z","message":{"role":"user","content":"hi"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
	))
	if ended.State != Idle || !ended.Since.Equal(t0.Add(6*time.Second)) {
		t.Errorf("finished turn = %+v", ended)
	}
	pending := Classify("claude", lines(
		`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Read"}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:06Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1"}]}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:07Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t2","name":"Bash"}]}}`,
	))
	if pending.State != Pending || pending.Tool != "Bash" || pending.Exact {
		t.Errorf("waiting on a tool = %+v", pending)
	}
	working := Classify("claude", lines(
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		`{"type":"user","timestamp":"2026-10-01T10:01:00Z","message":{"role":"user","content":"next"}}`,
	))
	if working.State != Working {
		t.Errorf("a new prompt after the turn = %+v", working)
	}
	// A subagent's lines are not the session's own turn.
	side := Classify("claude", lines(
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		`{"type":"assistant","isSidechain":true,"timestamp":"2026-10-01T10:00:09Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"s1","name":"Grep"}]}}`,
	))
	if side.State != Idle {
		t.Errorf("sidechain line changed the state: %+v", side)
	}
}

func TestCodexStates(t *testing.T) {
	done := Classify("codex", lines(
		`{"timestamp":"2026-10-01T10:00:00Z","type":"event_msg","payload":{"type":"task_started"}}`,
		`{"timestamp":"2026-10-01T10:00:09Z","type":"event_msg","payload":{"type":"task_complete"}}`,
	))
	if done.State != Idle {
		t.Errorf("task_complete = %+v", done)
	}
	call := Classify("codex", lines(
		`{"timestamp":"2026-10-01T10:00:00Z","type":"event_msg","payload":{"type":"task_started"}}`,
		`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c1"}}`,
	))
	if call.State != Pending || call.Tool != "shell" {
		t.Errorf("unanswered call = %+v", call)
	}
	answered := Classify("codex", lines(
		`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"custom_tool_call","name":"apply_patch","call_id":"c1"}}`,
		`{"timestamp":"2026-10-01T10:00:03Z","type":"response_item","payload":{"type":"custom_tool_call_output","call_id":"c1"}}`,
	))
	if answered.State != Working {
		t.Errorf("answered call = %+v", answered)
	}
}

func TestCopilotPermissionIsExact(t *testing.T) {
	asking := Classify("copilot", lines(
		`{"type":"assistant.turn_start","timestamp":"2026-10-01T10:00:00Z","data":{}}`,
		`{"type":"tool.execution_start","timestamp":"2026-10-01T10:00:01Z","data":{"toolCallId":"x1","toolName":"bash"}}`,
		`{"type":"permission.requested","timestamp":"2026-10-01T10:00:02Z","data":{"requestId":"r1","permissionRequest":{"kind":"shell","toolCallId":"x1","intention":"rm -rf /secret"}}}`,
	))
	if asking.State != Permission || !asking.Exact || asking.Tool != "shell" {
		t.Errorf("asking = %+v", asking)
	}
	if strings.Contains(asking.Tool+asking.Why, "secret") {
		t.Error("the request's own text (it can hold commands and paths) must not be shown")
	}
	granted := Classify("copilot", lines(
		`{"type":"permission.requested","timestamp":"2026-10-01T10:00:02Z","data":{"requestId":"r1","permissionRequest":{"kind":"shell"}}}`,
		`{"type":"permission.completed","timestamp":"2026-10-01T10:00:04Z","data":{"requestId":"r1"}}`,
		`{"type":"assistant.turn_end","timestamp":"2026-10-01T10:00:09Z","data":{}}`,
	))
	if granted.State != Idle {
		t.Errorf("granted, turn over = %+v", granted)
	}
}

func TestJunkIsWorkingNotACrash(t *testing.T) {
	if s := Classify("claude", lines("{not json", "")); s.State != Working {
		t.Errorf("junk = %+v", s)
	}
	if s := Classify("not-an-agent", lines(`{}`)); s.State != Working {
		t.Errorf("unknown agent = %+v", s)
	}
}

func TestDecide(t *testing.T) {
	now := t0.Add(time.Minute)
	p := Status{State: Pending, Tool: "Bash", Since: t0}
	if d := Decide(p, now, false); d.State != Permission || d.Exact {
		t.Errorf("a minute on a tool with no child process should be a guessed permission prompt: %+v", d)
	}
	if d := Decide(p, now, true); d.State != Working {
		t.Errorf("a tool with a child process is running: %+v", d)
	}
	if d := Decide(Status{State: Pending, Tool: "Read", Since: now.Add(-3 * time.Second)}, now, false); d.State != Working {
		t.Errorf("a few seconds is not waiting yet: %+v", d)
	}
}

func TestClaudeSlashCommandsInterruptsAndCompactionEndTheTurn(t *testing.T) {
	cmd := Classify("claude", lines(
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		`{"type":"user","timestamp":"2026-10-01T10:01:00Z","message":{"role":"user","content":"<command-name>/model</command-name>"}}`,
		`{"type":"user","timestamp":"2026-10-01T10:01:00Z","message":{"role":"user","content":"<local-command-stdout>Set model</local-command-stdout>"}}`,
		`{"type":"system","subtype":"local_command","timestamp":"2026-10-01T10:01:01Z"}`,
	))
	if cmd.State != Idle {
		t.Errorf("after a slash command = %+v, want idle", cmd)
	}
	esc := Classify("claude", lines(
		`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:09Z","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}`,
	))
	if esc.State != Idle {
		t.Errorf("after Esc = %+v, want idle", esc)
	}
	compact := Classify("claude", lines(
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		`{"type":"system","subtype":"compact_boundary","timestamp":"2026-10-01T10:02:00Z"}`,
		`{"type":"user","isCompactSummary":true,"timestamp":"2026-10-01T10:02:00Z","message":{"role":"user","content":"This session is being continued"}}`,
	))
	if compact.State != Idle {
		t.Errorf("after /compact = %+v, want idle", compact)
	}
	meta := Classify("claude", lines(
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		`{"type":"user","isMeta":true,"timestamp":"2026-10-01T10:00:07Z","message":{"role":"user","content":"caveat"}}`,
	))
	if meta.State != Idle {
		t.Errorf("a meta line = %+v, want still idle", meta)
	}
}

func TestOnlyQuickToolsAreGuessedAsPermission(t *testing.T) {
	now := t0.Add(5 * time.Minute)
	for _, tool := range []string{"mcp__github__search", "WebFetch", "WebSearch", "Task", "Agent", "some_mcp_tool"} {
		if d := Decide(Status{State: Pending, Tool: tool, Since: t0}, now, false); d.State != Working {
			t.Errorf("%s pending 5 min = %+v; a slow tool is not a permission prompt", tool, d)
		}
	}
	for _, tool := range []string{"Bash", "Edit", "Write", "apply_patch", "shell", "exec_command"} {
		if d := Decide(Status{State: Pending, Tool: tool, Since: t0}, now, false); d.State != Permission {
			t.Errorf("%s pending 5 min with nothing running = %+v", tool, d)
		}
	}
}

func TestCopilotAbortAndStaleRequests(t *testing.T) {
	aborted := Classify("copilot", lines(
		`{"type":"tool.execution_start","timestamp":"2026-10-01T10:00:01Z","data":{"toolCallId":"x1","toolName":"bash"}}`,
		`{"type":"permission.requested","timestamp":"2026-10-01T10:00:02Z","data":{"requestId":"r1","permissionRequest":{"kind":"shell"}}}`,
		`{"type":"abort","timestamp":"2026-10-01T10:00:05Z","data":{}}`,
	))
	if aborted.State != Idle {
		t.Errorf("after abort = %+v, want idle", aborted)
	}
	next := Classify("copilot", lines(
		`{"type":"permission.requested","timestamp":"2026-10-01T10:00:02Z","data":{"requestId":"r1","permissionRequest":{"kind":"shell"}}}`,
		`{"type":"user.message","timestamp":"2026-10-01T10:05:00Z","data":{}}`,
		`{"type":"assistant.turn_end","timestamp":"2026-10-01T10:05:09Z","data":{}}`,
	))
	if next.State != Idle {
		t.Errorf("an old unanswered request outlived the next prompt: %+v", next)
	}
}

func TestActivitySaysWhatButNotTheArguments(t *testing.T) {
	for _, c := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"Edit", map[string]any{"file_path": "/home/u/repo/internal/store/store.go", "old_string": "secret"}, "editing store.go"},
		{"Write", map[string]any{"file_path": "/x/README.md"}, "writing README.md"},
		{"Read", map[string]any{"file_path": "/x/a.go"}, "reading a.go"},
		{"Bash", map[string]any{"command": "go test ./internal/... -run TestX"}, "running go test"},
		{"Bash", map[string]any{"command": "API_TOKEN=abc123 curl https://internal.example/x"}, "running curl"},
		{"shell", map[string]any{"command": []any{"bash", "-lc", "kubectl get pods -A"}}, "running kubectl get"},
		{"Bash", map[string]any{"command": "cd ~/repo/hivemind && FOO=1 make test 2>&1 | tail -3"}, "running make test"},
		{"Bash", map[string]any{"command": "export X=1; source env.sh; go vet ./..."}, "running go vet"},
		{"Bash", map[string]any{"command": "for i in $(seq 1 3); do echo $i; done"}, "running a shell script"},
		{"Bash", map[string]any{"command": "ssh prod-db-01 uptime"}, "running ssh"},
		{"Bash", map[string]any{"command": "ping build-host01"}, "running ping"},
		{"Bash", map[string]any{"command": "psql novacenter -c 'select 1'"}, "running psql"},
		{"Bash", map[string]any{"command": "git push origin main"}, "running git push"},
		{"Bash", map[string]any{"command": "kubectl GetPods"}, "running kubectl"},
		{"Grep", map[string]any{"pattern": "password", "path": "/home/u/secrets"}, "searching"},
		{"Bash", map[string]any{"command": `API_KEY="Bearer eyJhbGciOi" curl x`}, "running curl"},
		{"Bash", map[string]any{"command": `TOKEN="abc def" curl x`}, "running curl"},
		{"Bash", map[string]any{"command": `FOO='x|s3cret' make build`}, "running make build"},
		{"Bash", map[string]any{"command": `export PGPASSWORD='ab;cd'; psql`}, "running psql"},
		{"Bash", map[string]any{"command": `PASS=$(cat f) mysql`}, "running mysql"},
		{"Bash", map[string]any{"command": `nmap jumphost`}, "running nmap"},
		{"Bash", map[string]any{"command": `echo hunterpass`}, "running echo"},
		{"Bash", map[string]any{"command": `bash -lc 'go test ./...'`}, "running go test"},
		{"Bash", map[string]any{"command": `"$(printf secret)" --x`}, "running a shell command"},
		{"WebFetch", map[string]any{"url": "https://cluster-a.example.internal:6443/api"}, "fetching a page"},
		{"Task", map[string]any{"prompt": "do things"}, "running a subagent"},
		{"mcp__github__search_issues", nil, "using github"},
		{"Frobnicate", nil, "using Frobnicate"},
	} {
		if got := describe(c.tool, c.args); got != c.want {
			t.Errorf("describe(%s) = %q, want %q", c.tool, got, c.want)
		}
		if strings.Contains(describe(c.tool, c.args), "secret") || strings.Contains(describe(c.tool, c.args), "abc123") || strings.Contains(describe(c.tool, c.args), "token") {
			t.Errorf("describe(%s) leaked an argument", c.tool)
		}
	}
}

func TestActivityFromEachAgentsLines(t *testing.T) {
	cl := Classify("claude", lines(`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Edit","input":{"file_path":"/r/main.go"}}]}}`))
	if cl.Activity != "editing main.go" {
		t.Errorf("claude = %+v", cl)
	}
	think := Classify("claude", lines(`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"content":[{"type":"thinking","thinking":"hm"}]}}`))
	if think.Activity != "thinking" {
		t.Errorf("claude thinking = %+v", think)
	}
	cx := Classify("codex", lines(`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c1","arguments":"{\"command\":[\"bash\",\"-lc\",\"make test\"]}"}}`))
	if cx.Activity != "running make test" {
		t.Errorf("codex = %+v", cx)
	}
	patch := Classify("codex", lines(`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"custom_tool_call","name":"apply_patch","call_id":"c1","input":"*** Begin Patch\n*** Update File: internal/x/y.go\n@@"}}`))
	if patch.Activity != "editing y.go" {
		t.Errorf("codex patch = %+v", patch)
	}
	cp := Classify("copilot", lines(`{"type":"tool.execution_start","timestamp":"2026-10-01T10:00:01Z","data":{"toolCallId":"x1","toolName":"bash","arguments":{"command":"npm run build"}}}`))
	if cp.Activity != "running npm run" {
		t.Errorf("copilot = %+v", cp)
	}
}

func TestDescribeNeverShowsAnArgumentFragment(t *testing.T) {
	secrets := []string{"eyJhbG", "abc", "def", "s3cret", "hunter", "jumphost", "prod-db", "192.0.2", "example.internal", "cd'", "secret"}
	cmds := []string{`API_KEY="Bearer eyJhbGciOi" curl x`, `TOKEN="abc def" curl x`, `FOO='x|s3cret' make`, `echo hunterpass`,
		`nmap jumphost`, `ssh prod-db-01`, `ping 192.0.2.40`, `dig db.prod.example.internal`, `export PGPASSWORD='ab;cd'; psql`, "`printf secret`"}
	for _, c := range cmds {
		got := describe("Bash", map[string]any{"command": c})
		for _, s := range secrets {
			if strings.Contains(got, s) {
				t.Errorf("%q -> %q shows %q", c, got, s)
			}
		}
	}
}

func TestCopilotStringArgumentsDoNotDropTheEvent(t *testing.T) {
	cp := Classify("copilot", lines(`{"type":"tool.execution_start","timestamp":"2026-10-01T10:00:01Z","data":{"toolCallId":"x1","toolName":"apply_patch","arguments":"*** Begin Patch\n*** Update File: src/a.ts\n@@"}}`))
	if cp.State != Pending || cp.Activity != "editing a.ts" {
		t.Errorf("copilot apply_patch with string arguments = %+v", cp)
	}
}

func TestCodexExecAndLocalShell(t *testing.T) {
	ex := Classify("codex", lines(`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"custom_tool_call","name":"exec","call_id":"c1","input":"const r = await tools.read()"}}`))
	if ex.Activity != "running code" {
		t.Errorf("codex exec = %+v", ex)
	}
	ls := Classify("codex", lines(`{"timestamp":"2026-10-01T10:00:02Z","type":"response_item","payload":{"type":"local_shell_call","call_id":"c2","action":{"command":["make","test"]}}}`))
	if ls.Tool != "shell" || ls.Activity != "running make test" {
		t.Errorf("codex local shell = %+v", ls)
	}
}

// A turn that ends while work it started runs in the background (an async
// subagent, a background shell, a monitor, a workflow) is not waiting for
// the user: the agent takes the next turn itself when the work reports.
func TestClaudeBackgroundWorkIsNotIdle(t *testing.T) {
	launch := []string{
		`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"a1","name":"Agent"}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"a1","content":[{"type":"text","text":"Async agent launched successfully."}]}]},"toolUseResult":{"isAsync":true,"status":"async_launched","agentId":"x"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:03Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"b1","name":"Bash"}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:04Z","message":{"content":[{"type":"tool_result","tool_use_id":"b1","content":"Command running in background with ID: bx1."}]},"toolUseResult":{"backgroundTaskId":"bx1"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"Both are running."}]}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
	}
	s := Background(Classify("claude", launch), t0)
	if s.State != Working || s.Background != 2 || s.NeedsYou() {
		t.Errorf("turn over, two background tasks running = %+v", s)
	}
	// One reports (as a queued notification), then the other (as the next
	// prompt), and the agent's turn on it ends: now it waits for the user.
	done := Background(Classify("claude", append(launch,
		`{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-01T10:01:00Z","content":"<task-notification>\n<task-id>x</task-id>\n<tool-use-id>a1</tool-use-id>\n<status>completed</status>\n</task-notification>"}`,
		`{"type":"user","timestamp":"2026-10-01T10:02:00Z","message":{"role":"user","content":"<task-notification>\n<task-id>bx1</task-id>\n<tool-use-id>b1</tool-use-id>\n</task-notification>"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:02:05Z","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"Done."}]}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:02:06Z"}`,
	)), t0)
	if done.State != Idle || done.Background != 0 {
		t.Errorf("all reported, turn over = %+v", done)
	}
	// Started before this process did (claude -r after a restart): that
	// work died with the old process and will never report.
	if s := Background(Classify("claude", launch), t0.Add(time.Hour)); s.State != Idle || s.Background != 0 {
		t.Errorf("work from before the process started = %+v", s)
	}
}

// Each tool says it went to the background in its own way.
func TestClaudeBackgroundLaunchKinds(t *testing.T) {
	ended := func(tool, result string) Status {
		return Background(Classify("claude", lines(
			`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"`+tool+`"}]}}`,
			`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]},"toolUseResult":`+result+`}`,
			`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		)), t0)
	}
	for _, c := range [][2]string{
		{"Agent", `{"isAsync":true,"status":"async_launched","agentId":"a1"}`},
		{"Bash", `{"backgroundTaskId":"b1","stdout":""}`}, // run_in_background, or backgrounded at its timeout
		{"Workflow", `{"status":"async_launched","taskId":"w1"}`},
		{"Monitor", `{"taskId":"m1","timeoutMs":60000,"persistent":false}`},
		{"Skill", `{"status":"forked"}`},
		{"SendMessage", `{"success":true,"resumedAgentId":"a1"}`},
	} {
		// A shell or monitor may never end: counted, but the turn waits for the user.
		want := Working
		if c[0] == "Bash" || c[0] == "Monitor" {
			want = Idle
		}
		if s := ended(c[0], c[1]); s.State != want || s.Background != 1 {
			t.Errorf("%s %s = %+v", c[0], c[1], s)
		}
	}
	for _, c := range [][2]string{
		{"Bash", `{"stdout":"hi","stderr":""}`},
		{"SendMessage", `{"success":true,"message":"queued"}`},
		{"TaskUpdate", `{"success":true,"taskId":"3","statusChange":{"from":"pending","to":"completed"}}`}, // the to-do list, not a background task
		{"Agent", `{"isAsync":false,"status":"completed"}`},
		{"Read", `"plain"`},
	} {
		if s := ended(c[0], c[1]); s.State != Idle || s.Background != 0 {
			t.Errorf("a plain result %s %s = %+v", c[0], c[1], s)
		}
	}
}

// A task stopped with TaskStop never reports, so the stop itself ends it.
func TestClaudeStoppedBackgroundTaskEnds(t *testing.T) {
	s := Background(Classify("claude", lines(
		`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]},"toolUseResult":{"backgroundTaskId":"bq7"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:03Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t2","name":"Agent"}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:04Z","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"ok"}]},"toolUseResult":{"isAsync":true,"agentId":"ag9"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t3","name":"TaskStop","input":{"task_id":"bq7"}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:06Z","message":{"content":[{"type":"tool_result","tool_use_id":"t3","content":"stopped"}]}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:07Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"t4","name":"TaskStop","input":{"task_id":"ag9"}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:08Z","message":{"content":[{"type":"tool_result","tool_use_id":"t4","content":"stopped"}]}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:09Z"}`,
	)), t0)
	if s.State != Idle || s.Background != 0 {
		t.Errorf("both stopped = %+v", s)
	}
}

func TestBackgroundKeepsWhatEachLaunchIs(t *testing.T) {
	s := Background(Classify("claude", lines(
		`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"a1","name":"Agent","input":{"description":"Implement Task 8"}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"a1","content":"ok"}]},"toolUseResult":{"isAsync":true,"agentId":"ag1"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:03Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"b1","name":"Bash","input":{"command":"TOKEN=s3cret make check"}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:04Z","message":{"content":[{"type":"tool_result","tool_use_id":"b1","content":"ok"}]},"toolUseResult":{"backgroundTaskId":"bg1"}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
	)), t0)
	got := s.Launches()
	if len(got) != 2 {
		t.Fatalf("launches = %+v", got)
	}
	if got[0].Tool != "Agent" || got[0].ID != "ag1" || got[0].Call != "a1" || !got[0].At.Equal(t0.Add(2*time.Second)) {
		t.Errorf("agent launch = %+v", got[0])
	}
	if got[1].Tool != "Bash" || got[1].ID != "bg1" || got[1].What != "running make check" {
		t.Errorf("shell launch = %+v", got[1])
	}
	if strings.Contains(got[1].What, "s3cret") {
		t.Error("a launch's What must never quote its arguments")
	}
}
