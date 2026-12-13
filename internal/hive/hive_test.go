package hive

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// fakes writes fake agent CLIs into a temp dir. Each records its argv and
// working directory, then answers the way the real one does in the mode the
// runner uses. No test may reach a real agent: every run spends quota.
func fakes(t *testing.T) (*Runner, string) {
	t.Helper()
	bin := t.TempDir()
	rec := filepath.Join(bin, "argv")
	script := map[string]string{
		"claude": `printf '%s\n' "$@" > ` + rec + `; pwd >> ` + rec + `
echo '{"type":"result","subtype":"success","result":"claude says hi","session_id":"sess-123"}'`,
		"codex": `printf '%s\n' "$@" > ` + rec + `; pwd >> ` + rec + `
out=""; while [ $# -gt 0 ]; do [ "$1" = "-o" ] && out="$2"; shift; done
echo "progress noise"; printf 'codex final answer\n' > "$out"`,
		"copilot": `printf '%s\n' "$@" > ` + rec + `; pwd >> ` + rec + `
echo "copilot answer"`,
		"failing": `echo "boom" >&2; exit 3`,
		"slow":    `sleep 30`,
	}
	paths := map[string]string{}
	for name, body := range script {
		p := filepath.Join(bin, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		paths[name] = p
	}
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"claude": paths["claude"], "codex": paths["codex"], "copilot": paths["copilot"]}}
	t.Cleanup(func() {
		for a, p := range r.Bin {
			if !strings.HasPrefix(p, bin) {
				t.Fatalf("%s resolved outside the fakes: %s", a, p)
			}
		}
	})
	return r, rec
}

func wait(t *testing.T, r *Runner, id string) Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if run, ok := r.Get(id); ok && run.Status != Running && !run.Ended.IsZero() {
			return run
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("run did not finish")
	return Run{}
}

func recorded(t *testing.T, rec string) []string {
	t.Helper()
	b, _ := os.ReadFile(rec)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestClaudeRunsReadOnly(t *testing.T) {
	r, rec := fakes(t)
	dir := t.TempDir()
	run, err := r.Start(Spec{Agent: "claude", Dir: dir, Prompt: "explain main.go"})
	if err != nil {
		t.Fatal(err)
	}
	done := wait(t, r, run.ID)
	if done.Status != Done || done.Output != "claude says hi" || done.Session != "sess-123" {
		t.Errorf("run = %+v", done)
	}
	a := strings.Join(recorded(t, rec), " ")
	for _, want := range []string{"-p", "explain main.go", "--permission-mode plan", "--output-format json"} {
		if !strings.Contains(a, want) {
			t.Errorf("claude argv %q lacks %q", a, want)
		}
	}
	if strings.Contains(a, "dangerously") || strings.Contains(a, "bypassPermissions") {
		t.Errorf("claude argv bypasses permissions: %q", a)
	}
	if got := recorded(t, rec); got[len(got)-1] != dir {
		t.Errorf("ran in %q, want %q", got[len(got)-1], dir)
	}
}

func TestCodexRunsInReadOnlySandbox(t *testing.T) {
	r, rec := fakes(t)
	dir := t.TempDir()
	run, _ := r.Start(Spec{Agent: "codex", Dir: dir, Prompt: "review the diff"})
	done := wait(t, r, run.ID)
	if done.Status != Done || done.Output != "codex final answer" {
		t.Errorf("run = %+v; want the -o file's contents, not the progress noise", done)
	}
	a := strings.Join(recorded(t, rec), " ")
	if !strings.Contains(a, "exec") || !strings.Contains(a, "--sandbox read-only") || !strings.Contains(a, "-C "+dir) {
		t.Errorf("codex argv %q", a)
	}
	if strings.Contains(a, "dangerously") || strings.Contains(a, "full-auto") || strings.Contains(a, "workspace-write") {
		t.Errorf("codex argv can write: %q", a)
	}
}

func TestCopilotAllowsNoTools(t *testing.T) {
	r, rec := fakes(t)
	run, _ := r.Start(Spec{Agent: "copilot", Dir: t.TempDir(), Prompt: "summarise"})
	done := wait(t, r, run.ID)
	if done.Status != Done || done.Output != "copilot answer" {
		t.Errorf("run = %+v", done)
	}
	a := strings.Join(recorded(t, rec), " ")
	if !strings.Contains(a, "--no-ask-user") || strings.Contains(a, "--allow") || strings.Contains(a, "--autopilot") {
		t.Errorf("copilot argv %q; must grant no tool permissions", a)
	}
}

func TestFailureIsRecorded(t *testing.T) {
	r, _ := fakes(t)
	r.Bin["claude"] = filepath.Join(filepath.Dir(r.Bin["claude"]), "failing")
	run, _ := r.Start(Spec{Agent: "claude", Dir: t.TempDir(), Prompt: "x"})
	done := wait(t, r, run.ID)
	if done.Status != Failed || done.ExitCode != 3 || !strings.Contains(done.Error, "boom") {
		t.Errorf("run = %+v", done)
	}
}

func TestCancel(t *testing.T) {
	r, _ := fakes(t)
	r.Bin["copilot"] = filepath.Join(filepath.Dir(r.Bin["copilot"]), "slow")
	run, _ := r.Start(Spec{Agent: "copilot", Dir: t.TempDir(), Prompt: "x"})
	time.Sleep(100 * time.Millisecond)
	if err := r.Cancel(run.ID); err != nil {
		t.Fatal(err)
	}
	if done := wait(t, r, run.ID); done.Status != Cancelled {
		t.Errorf("status %s, want cancelled", done.Status)
	}
}

func TestRunsArePersisted(t *testing.T) {
	r, _ := fakes(t)
	run, _ := r.Start(Spec{Agent: "copilot", Dir: t.TempDir(), Prompt: "persist me"})
	wait(t, r, run.ID)
	again := &Runner{Store: r.Store, Bin: r.Bin}
	list := again.List(10)
	if len(list) != 1 || list[0].Prompt != "persist me" || list[0].Status != Done {
		t.Errorf("reloaded = %+v", list)
	}
}

func TestSpecValidation(t *testing.T) {
	r, _ := fakes(t)
	for _, s := range []Spec{
		{Agent: "gpt", Dir: t.TempDir(), Prompt: "x"},
		{Agent: "claude", Dir: "/definitely/missing", Prompt: "x"},
		{Agent: "claude", Dir: t.TempDir(), Prompt: "   "},
	} {
		if _, err := r.Start(s); err == nil {
			t.Errorf("accepted %+v", s)
		}
	}
}

func TestHardenedArgv(t *testing.T) {
	r, rec := fakes(t)
	r.CopilotServers = func() []string { return []string{"docs-server"} }
	cases := map[string][]string{
		"claude":  {"--restricted", "--strict-mcp-config", "--permission-mode plan", "-- - check the TODOs"},
		"codex":   {"-c mcp_servers={}", "--sandbox read-only", "-- - check the TODOs"},
		"copilot": {"--prompt=- check the TODOs", "--disable-builtin-mcps", "--disable-mcp-server docs-server"},
	}
	for agent, wants := range cases {
		run, err := r.Start(Spec{Agent: agent, Dir: t.TempDir(), Prompt: "- check the TODOs"})
		if err != nil {
			t.Fatal(err)
		}
		wait(t, r, run.ID)
		a := strings.Join(recorded(t, rec), " ")
		for _, w := range wants {
			if !strings.Contains(a, w) {
				t.Errorf("%s argv %q lacks %q", agent, a, w)
			}
		}
	}
}

func TestRepoHookOptInIsNotInherited(t *testing.T) {
	r, _ := fakes(t)
	envFile := filepath.Join(t.TempDir(), "env")
	p := filepath.Join(filepath.Dir(r.Bin["copilot"]), "envdump")
	os.WriteFile(p, []byte("#!/bin/sh\nenv > "+envFile+"\n"), 0o755)
	r.Bin["copilot"] = p
	t.Setenv("GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS", "true")
	run, _ := r.Start(Spec{Agent: "copilot", Dir: t.TempDir(), Prompt: "x"})
	wait(t, r, run.ID)
	b, _ := os.ReadFile(envFile)
	if strings.Contains(string(b), "GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS") {
		t.Error("the repo-hooks opt-in reached copilot")
	}
}

func TestChildrenDoNotOutliveTheRun(t *testing.T) {
	r, _ := fakes(t)
	pidFile := filepath.Join(t.TempDir(), "child")
	p := filepath.Join(filepath.Dir(r.Bin["copilot"]), "forker")
	// A child that ignores TERM (like an MCP server) and outlives its parent.
	os.WriteFile(p, []byte("#!/bin/sh\n(trap '' TERM; sleep 60) &\necho $! > "+pidFile+"\necho done\n"), 0o755)
	r.Bin["copilot"] = p
	run, _ := r.Start(Spec{Agent: "copilot", Dir: t.TempDir(), Prompt: "x"})
	wait(t, r, run.ID)
	b, _ := os.ReadFile(pidFile)
	pid := strings.TrimSpace(string(b))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat("/proc/" + pid); err != nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("child %s still running after the run ended", pid)
}

func TestMissingAgentIsNotLookedUpEveryTime(t *testing.T) {
	r, _ := fakes(t)
	delete(r.Bin, "copilot")
	t.Setenv("PATH", t.TempDir())
	calls := 0
	r.lookup = func(string) (string, error) { calls++; return "", os.ErrNotExist }
	for range 5 {
		r.Available("copilot")
	}
	if calls != 1 {
		t.Errorf("looked up a missing agent %d times; the miss should be remembered", calls)
	}
}

func TestArgvClaudeModelExtraStdin(t *testing.T) {
	s := Spec{Agent: "claude", Model: "claude-sonnet-5-5", Extra: []string{"--no-session-persistence"}, Stdin: true}
	got := argv("claude", "/bin/claude", "/d", "PROMPT", "/o", nil, s)
	want := []string{"/bin/claude", "-p", "--permission-mode", "plan", "--restricted", "--strict-mcp-config", "--output-format", "json",
		"--model", "claude-sonnet-5-5", "--no-session-persistence"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %q\nwant %q", got, want)
	}
}

func TestArgvClaudePromptStaysLastWithoutStdin(t *testing.T) {
	got := argv("claude", "/bin/claude", "/d", "-x", "/o", nil, Spec{Agent: "claude"})
	if got[len(got)-2] != "--" || got[len(got)-1] != "-x" {
		t.Fatalf("argv = %q", got)
	}
}

func TestResultClaudeCostAndStructured(t *testing.T) {
	out := []byte(`{"result":"ok","session_id":"s1","total_cost_usd":0.0123,"structured_output":{"candidates":[]}}`)
	r := parseClaude(out)
	if r.out != "ok" || r.session != "s1" || r.cost != 0.0123 || string(r.structured) != `{"candidates":[]}` || r.isError {
		t.Fatalf("%+v", r)
	}
	// What the CLI really prints when the budget runs out (spike, 2026-10-07).
	r = parseClaude([]byte(`{"type":"result","subtype":"error_max_budget_usd","is_error":true,"terminal_reason":"budget_exhausted","errors":["Reached maximum budget ($0.05)"],"total_cost_usd":0.064}`))
	if !r.isError || r.cost != 0.064 || r.errText != "error_max_budget_usd: Reached maximum budget ($0.05)" {
		t.Fatalf("%+v", r)
	}
}

func TestRunClaudeErrorIsFailedWithCost(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	script := "#!/bin/sh\ncat >/dev/null\nprintf '%s' '{\"subtype\":\"error_max_budget_usd\",\"is_error\":true,\"errors\":[\"Reached maximum budget\"],\"total_cost_usd\":0.07}'\nexit 1\n"
	os.WriteFile(bin, []byte(script), 0o755)
	r := &Runner{Store: filepath.Join(dir, "runs"), Bin: map[string]string{"claude": bin}}
	run, _ := r.Start(Spec{Agent: "claude", Dir: dir, Prompt: "p", Stdin: true})
	got, _ := r.Wait(context.Background(), run.ID)
	if got.Status != Failed || got.CostUSD != 0.07 || !strings.Contains(got.Error, "error_max_budget_usd") {
		t.Fatalf("%+v", got)
	}
}

func TestRunStdinAndWait(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	// A fake claude that echoes stdin back as its JSON result.
	os.WriteFile(bin, []byte("#!/bin/sh\nprintf '{\"result\":\"%s\",\"total_cost_usd\":0.5}' \"$(cat)\"\n"), 0o755)
	r := &Runner{Store: filepath.Join(dir, "runs"), Bin: map[string]string{"claude": bin}}
	run, err := r.Start(Spec{Agent: "claude", Dir: dir, Prompt: "hello", Stdin: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.Wait(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != Done || got.Output != "hello" || got.CostUSD != 0.5 {
		t.Fatalf("%+v", got)
	}
}

// An ephemeral run (the brain sweep's) leaves nothing behind: no record on
// disk, no entry in List (which the Hive view and the notifier read), no
// prompt in memory, and once waited for, no run at all.
func TestEphemeralRunLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "claude")
	os.WriteFile(bin, []byte("#!/bin/sh\ncat >/dev/null\nsleep 0.3\nprintf '{\"result\":\"ok\",\"structured_output\":{\"a\":1}}'\n"), 0o755)
	store := filepath.Join(dir, "runs")
	r := &Runner{Store: store, Bin: map[string]string{"claude": bin}}
	run, err := r.Start(Spec{Agent: "claude", Dir: dir, Prompt: "a long secret prompt", Stdin: true, Ephemeral: true})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := r.List(50); len(got) != 0 {
		t.Fatalf("listed while running: %+v", got)
	}
	if mid, ok := r.Get(run.ID); !ok || mid.Prompt != "" {
		t.Fatalf("the prompt is kept in memory: %+v %v", mid, ok)
	}
	got, err := r.Wait(context.Background(), run.ID)
	if err != nil || got.Status != Done || string(got.Structured) != `{"a":1}` {
		t.Fatalf("%+v %v", got, err)
	}
	if got := r.List(50); len(got) != 0 {
		t.Fatalf("listed: %+v", got)
	}
	if _, ok := r.Get(run.ID); ok {
		t.Fatal("the run is remembered after Wait")
	}
	files, _ := filepath.Glob(filepath.Join(store, "*"))
	hidden, _ := filepath.Glob(filepath.Join(store, ".*"))
	if len(files)+len(hidden) != 0 {
		t.Fatalf("left on disk: %v %v", files, hidden)
	}
}

func TestExplicitModelForEveryAgent(t *testing.T) {
	for _, agent := range []string{"claude", "codex", "copilot", "opencode"} {
		args := argv(agent, "/bin/fake", "/tmp", "prompt", "/tmp/out", nil, Spec{Model: "chosen-model"})
		found := false
		for i, a := range args {
			if a == "--model" && i+1 < len(args) && args[i+1] == "chosen-model" {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s did not pass explicit model: %v", agent, args)
		}
	}
}

// An agent's binary is the registry's, which is not always its id; an agent
// the registry does not know is never looked up at all.
func TestBinaryLookupUsesRegistryName(t *testing.T) {
	r := &Runner{Store: t.TempDir()}
	var asked []string
	r.lookup = func(name string) (string, error) { asked = append(asked, name); return "/bin/" + name, nil }
	for _, id := range []string{"claude", "gemini", "not-an-agent"} {
		r.Available(id)
	}
	if !reflect.DeepEqual(asked, []string{"claude", "agy"}) {
		t.Fatalf("looked up %q", asked)
	}
}

// A registered agent without a read-only headless run is refused like an
// unknown one, before anything is resolved or started.
func TestStartRefusesAgentWithoutHeadlessRun(t *testing.T) {
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"gemini": "/bin/true"}}
	for _, id := range []string{"gemini", "not-an-agent"} {
		if Supports(id) {
			t.Fatalf("%s supports headless runs", id)
		}
		if _, err := r.Start(Spec{Agent: id, Dir: t.TempDir(), Prompt: "hi"}); err == nil || !strings.Contains(err.Error(), "unknown agent") {
			t.Fatalf("%s: %v", id, err)
		}
	}
	for _, id := range []string{"claude", "codex", "copilot", "opencode"} {
		if !Supports(id) {
			t.Fatalf("%s lost its headless run", id)
		}
	}
}

// Runnable is installed and with a read-only headless run: what routing
// asks, so it never picks an agent whose run Start refuses.
func TestRunnableNeedsAHeadlessRun(t *testing.T) {
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"claude": "/bin/true", "not-an-agent": "/bin/true"}}
	if !r.Available("not-an-agent") || r.Runnable("not-an-agent") {
		t.Error("an installed agent without a headless run is runnable")
	}
	if !r.Runnable("claude") {
		t.Error("claude is not runnable")
	}
}
