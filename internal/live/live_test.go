package live

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
)

func TestClassify(t *testing.T) {
	cases := []struct{ comm, args, want string }{
		{"claude", "claude -r abc", "claude"},
		{"node", "node /home/u/.npm-global/lib/node_modules/@github/copilot/index.js", "copilot"},
		{"codex", "codex", "codex"},
		{"codex", "codex app-server --listen unix:// --managed-daemon", ""},
		{"codex", "codex app-server daemon", ""},
		{"codex", "codex explain app-server", "codex"},
		{"MainThread", "/home/u/.local/bin/claude", "claude"},
		{"bash", "bash -c echo claude", ""},
		{"vim", "vim codex.go", ""},
		{"agy", "agy -i Say ok", "gemini"},
		{"agy", "agy --conversation 1d2c3b4a-0000-4000-8000-00000000abcd", "gemini"},
		// agy runs each shell command through a copy of itself started as
		// /proc/self/exe: comm "exe", its command line the bare agy path.
		// It holds no conversation and is not a second agy.
		{"exe", "/home/u/.local/bin/agy", ""},
		{"vim", "vim agy.go", ""},
	}
	for _, c := range cases {
		if got := Classify(c.comm, c.args); got != c.want {
			t.Errorf("Classify(%q, %q) = %q, want %q", c.comm, c.args, got, c.want)
		}
	}
}

func TestParsePanes(t *testing.T) {
	p := ParsePanes("/dev/pts/3 main @1 %4\n/dev/pts/7 work @2 %9\n\n")
	if p["/dev/pts/7"] != (Pane{Session: "work", Window: "@2", ID: "%9"}) || len(p) != 2 {
		t.Errorf("panes = %+v", p)
	}
}

func TestMatch(t *testing.T) {
	t0 := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	panes := map[string]Pane{"/dev/pts/3": {Session: "main", Window: "@1", ID: "%4"}}
	procs := []Proc{
		{PID: 10, Agent: "claude", TTY: "/dev/pts/3", Session: "c1"},
		{PID: 20, Agent: "codex", Cwd: "/p", Start: t0},
		{PID: 30, Agent: "codex", Cwd: "/two", Start: t0},
	}
	cands := []Candidate{
		{Agent: "codex", ID: "x", Project: "/p", Last: t0.Add(time.Minute)},
		{Agent: "codex", ID: "old", Project: "/p", Last: t0.Add(-time.Hour)}, // before it started
		{Agent: "codex", ID: "a", Project: "/two", Last: t0.Add(time.Minute)},
		{Agent: "codex", ID: "b", Project: "/two", Last: t0.Add(time.Minute)}, // ambiguous
	}
	got := Match(procs, panes, cands)
	if l, ok := got["claude/c1"]; !ok || l.Pane == nil || l.Pane.ID != "%4" {
		t.Errorf("claude by env: %+v", got["claude/c1"])
	}
	if l, ok := got["codex/x"]; !ok || l.PID != 20 || l.Pane != nil {
		t.Errorf("codex by directory: %+v", got["codex/x"])
	}
	if _, ok := got["codex/a"]; ok {
		t.Error("ambiguous directory matched a session")
	}
	if len(got) != 2 {
		t.Errorf("matches = %+v", got)
	}
	if !got["codex/x"].Start.Equal(t0) {
		t.Errorf("the process's start is kept: %+v", got["codex/x"])
	}
}

func TestParseStat(t *testing.T) {
	// A comm with a space and a parenthesis, as a process may name itself.
	stat := []byte("1234 (my (odd) name) S 99 1234 1234 0 -1 4194560 100 0 0 0 1 2 0 0 20 0 1 0 5555 1000 100")
	ppid, start, ok := parseStat(stat)
	if !ok || ppid != 99 || start != 5555 {
		t.Errorf("parseStat = %d %d %v", ppid, start, ok)
	}
}

func TestScanSeesRealAgents(t *testing.T) {
	// Not an assertion about which agents run here: that Scan survives the
	// real /proc, including processes that exit mid-scan.
	for _, p := range Scan() {
		if p.Agent == "" || p.PID == 0 {
			t.Errorf("bad proc %+v", p)
		}
	}
}

func TestJumpCommandNamesTheSocket(t *testing.T) {
	own := JumpCommand(Pane{Session: "main", Window: "@1", ID: "%4"})
	if own[0][1] != "switch-client" {
		t.Errorf("own server jump = %q", own)
	}
	ws := JumpCommand(Pane{Session: "hivemind", Window: "@2", ID: "%9", Socket: "hivemind"})
	for _, c := range ws {
		if c[1] != "-L" || c[2] != "hivemind" {
			t.Errorf("workspace jump without its socket: %q", c)
		}
	}
}

func TestSpawnedAfter(t *testing.T) {
	before := time.Now().Add(-2 * time.Second)
	cmd := exec.Command("sleep", "5")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	defer cmd.Process.Kill()
	time.Sleep(100 * time.Millisecond)
	if !SpawnedAfter(os.Getpid(), before) {
		t.Error("a child started just now was not seen")
	}
	if SpawnedAfter(os.Getpid(), time.Now().Add(time.Hour)) {
		t.Error("a child seen as started in the future")
	}
}

func TestSpawnedAfterIgnoresChildrenOfOlderProcesses(t *testing.T) {
	// root(1) started long ago; a background shell (2) started before the
	// call keeps starting jobs (3); only a direct new child (4) counts.
	old, call := time.Unix(1000, 0), time.Unix(2000, 0)
	tree := Tree{Children: map[int][]int{1: {2}, 2: {3}}, Started: map[int]time.Time{1: old, 2: old, 3: call.Add(time.Minute)}}
	if tree.SpawnedAfter(1, call) {
		t.Error("a background job's new child counted as the tool running")
	}
	tree.Children[1] = append(tree.Children[1], 4)
	tree.Started[4] = call.Add(time.Second)
	if !tree.SpawnedAfter(1, call) {
		t.Error("the tool's own new process was missed")
	}
}

// Claude exports its session id only to what it starts, and codex not at
// all: a resumed one names its session on its own command line.
func TestSessionFromArgs(t *testing.T) {
	const id = "af4824d1-9e45-4b09-9877-be3ed4e65739"
	cases := []struct{ agent, args, want string }{
		{"claude", "claude -r " + id, id},
		{"claude", "/home/u/.local/bin/claude --resume " + id + " --model opus", id},
		{"claude", "claude --resume=" + id, id},
		{"codex", "codex resume " + id, id},
		{"codex", "/usr/bin/codex --full-auto resume " + id, id},
		{"claude", "claude -r", ""},                  // the picker: no id yet
		{"claude", "claude --continue", ""},          // the newest one, not named
		{"claude", "claude -r not-a-session-id", ""}, // a search term, not an id
		{"claude", "claude -p resume " + id, ""},     // a prompt mentioning one
		{"copilot", "node copilot --resume " + id, ""},
	}
	for _, c := range cases {
		if got := sessionFromArgs(c.agent, c.args); got != c.want {
			t.Errorf("sessionFromArgs(%q, %q) = %q, want %q", c.agent, c.args, got, c.want)
		}
	}
}

func TestClaudeSessionFileNamesTheSessionOfThatProcess(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const id = "48a28a9f-f1cb-4067-9dd2-848eaeb5f1d2"
	write("745287.json", `{"pid":745287,"sessionId":"`+id+`","cwd":"/home/u/repo/novabot","procStart":1103109,"status":"idle"}`)
	if got := claudeSessionFile(dir, 745287, 1103109); got != id {
		t.Errorf("own file: %q, want %q", got, id)
	}
	if got := claudeSessionFile(dir, 745287, 999); got != "" {
		t.Errorf("a file left by an earlier process with the same pid: %q", got)
	}
	if got := claudeSessionFile(dir, 1, 5); got != "" {
		t.Errorf("no file: %q", got)
	}
	write("2.json", `{"pid":3,"sessionId":"`+id+`","procStart":5}`)
	if got := claudeSessionFile(dir, 2, 5); got != "" {
		t.Errorf("a file naming another pid: %q", got)
	}
	write("4.json", `not json`)
	if got := claudeSessionFile(dir, 4, 5); got != "" {
		t.Errorf("a broken file: %q", got)
	}
	// As Claude Code 2.1 writes it: procStart is a string.
	write("8.json", `{"pid":8,"sessionId":"`+id+`","procStart":"1103109","status":"idle"}`)
	if got := claudeSessionFile(dir, 8, 1103109); got != id {
		t.Errorf("procStart as a string: %q, want %q", got, id)
	}
	write("6.json", `{"pid":6,"sessionId":"../../etc/passwd","procStart":7}`)
	if got := claudeSessionFile(dir, 6, 7); got != "" {
		t.Errorf("not a session id: %q", got)
	}
}

func TestClaudesOwnFileWinsOverAnInheritedEnvironment(t *testing.T) {
	// A claude started inside another Claude's shell inherits that one's
	// CLAUDE_CODE_SESSION_ID; its own per-process file names its own session.
	if got := pickSession("claude", "parent-env", "", "own-file"); got != "own-file" {
		t.Errorf("claude: %q, want its own file", got)
	}
	if got := pickSession("claude", "from-env", "from-args", ""); got != "from-env" {
		t.Errorf("claude without a file: %q", got)
	}
	if got := pickSession("claude", "", "from-args", ""); got != "from-args" {
		t.Errorf("claude resumed: %q", got)
	}
	if got := pickSession("copilot", "from-env", "", "ignored"); got != "from-env" {
		t.Errorf("copilot: %q", got)
	}
	if got := pickSession("codex", "", "from-args", ""); got != "from-args" {
		t.Errorf("codex: %q", got)
	}
}

// opencode's background service runs as the same binary; it holds no
// session and is never one. The TUI is.
func TestClassifyOpencodeIgnoresService(t *testing.T) {
	cases := []struct{ comm, args, want string }{
		{"opencode", "opencode serve --service", ""},
		{"opencode", "/home/u/.opencode/bin/opencode serve --service", ""},
		// Hivemind's headless runs (and any opencode run) answer once and
		// exit: no terminal session to jump to.
		{"opencode", "/home/u/.opencode/bin/opencode run --standalone --agent hivemind-readonly --format json --archived --title Hivemind run -- review", ""},
		{"opencode", "opencode run hi", ""},
		{"opencode", "opencode --print-logs --log-level info serve --service", ""},
		{"opencode", "opencode --log-level=error run hello", ""},
		{"opencode", "opencode --prompt run hi", "opencode"},
		{"opencode", "opencode --standalone --session ses_12345678", "opencode"},
		{"opencode", "opencode /work", "opencode"},
		{"opencode", "opencode", "opencode"},
		{"opencode", "opencode --session ses_da893ce6effe1hA1QN0nYNBHz0", "opencode"},
		{"opencode", "opencode --prompt serve", "opencode"},
		{"vim", "vim opencode.go", ""},
	}
	for _, c := range cases {
		if got := Classify(c.comm, c.args); got != c.want {
			t.Errorf("Classify(%q, %q) = %q, want %q", c.comm, c.args, got, c.want)
		}
	}
	if !Supports("opencode") {
		t.Error("opencode is not recognised")
	}
}

func TestSessionFromArgsOpencode(t *testing.T) {
	const id = "ses_da893ce6effe1hA1QN0nYNBHz0"
	cases := []struct{ args, want string }{
		{"opencode -s " + id, id},
		{"opencode --session " + id, id},
		{"/home/u/.opencode/bin/opencode --session " + id + " --standalone --prompt hi", id},
		{"opencode -p prompt --session " + id, ""},
		{"opencode --session=" + id, id},
		{"opencode -s=" + id, id},
		{"opencode", ""},
		{"opencode --continue", ""},
		{"opencode --session", ""},
		{"opencode --session my-custom-id-123", ""},
		{"opencode --session ses_short", ""},
		{"opencode --session af4824d1-9e45-4b09-9877-be3ed4e65739", ""},
		{"opencode --prompt --session " + id, ""}, // a prompt, not the flag
	}
	for _, c := range cases {
		if got := sessionFromArgs("opencode", c.args); got != c.want {
			t.Errorf("sessionFromArgs(opencode, %q) = %q, want %q", c.args, got, c.want)
		}
	}
	if got := sessionFromArgs("claude", "claude -r "+id); got != "" {
		t.Errorf("claude took an opencode id: %q", got)
	}
}

// The id Hivemind picks for a new opencode session is one live reads back
// from the command line, and one opencode takes ("ses" first).
func TestPickedOpencodeIDIsRecognised(t *testing.T) {
	for range 100 {
		id := launch.NewOpencodeSessionID()
		if !strings.HasPrefix(id, "ses") || !opencodeSessionID.MatchString(id) {
			t.Fatalf("picked %q is not read back", id)
		}
		if got := sessionFromArgs("opencode", "opencode --session "+id); got != id {
			t.Fatalf("read %q from a launch with %q", got, id)
		}
	}
}
