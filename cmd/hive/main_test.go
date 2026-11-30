package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/council"
)

// scratch points every path at a temp dir: data, config and the agents' own
// homes, so nothing reads or writes the real ones.
func scratch(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	for k, v := range map[string]string{
		"HOME": d, "XDG_DATA_HOME": filepath.Join(d, "data"), "XDG_CONFIG_HOME": filepath.Join(d, "cfg"),
		"CLAUDE_CONFIG_DIR": filepath.Join(d, "claude"), "CODEX_HOME": filepath.Join(d, "codex"), "COPILOT_HOME": filepath.Join(d, "copilot"),
		"PATH": filepath.Join(d, "nobin"), "NO_COLOR": "",
	} {
		t.Setenv(k, v)
	}
	return d
}

func hive(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return out.String(), errb.String(), code
}

func TestExitCodes(t *testing.T) {
	scratch(t)
	for _, c := range []struct {
		args []string
		want int
	}{
		{nil, exitUsage},
		{[]string{"nope"}, exitUsage},
		{[]string{"status", "--bogus"}, exitUsage},
		{[]string{"sessions", "nope"}, exitUsage},
		{[]string{"sessions", "search"}, exitUsage},
		{[]string{"sessions", "list", "--agent", "not-an-agent"}, exitUsage},
		{[]string{"help"}, exitOK},
		{[]string{"--help"}, exitOK},
		{[]string{"version"}, exitOK},
		{[]string{"route"}, exitNoAgent}, // nothing installed on this PATH
	} {
		if _, errOut, got := hive(t, c.args...); got != c.want {
			t.Errorf("hive %v = %d, want %d (stderr %q)", c.args, got, c.want, errOut)
		}
	}
}

func TestEveryCommandHasHelpWithExamples(t *testing.T) {
	scratch(t)
	for _, c := range visible(commands) {
		subs := c.Sub
		if len(subs) == 0 {
			subs = []*command{c}
		}
		for _, s := range subs {
			args := []string{c.Name, "--help"}
			if s != c {
				args = []string{c.Name, s.Name, "--help"}
			}
			out, _, code := hive(t, args...)
			if code != exitOK || !strings.Contains(out, "Examples:") || !strings.Contains(out, "Exit codes") {
				t.Errorf("hive %v: code %d, help without examples or exit codes:\n%s", args, code, out)
			}
		}
	}
}

func TestCLIReferenceIsGeneratedFromTheTable(t *testing.T) {
	b, err := os.ReadFile("../../docs/cli.md")
	if err != nil {
		t.Fatal(err)
	}
	const begin, end = "<!-- hive help --markdown: begin -->\n", "<!-- hive help --markdown: end -->"
	s := string(b)
	i, j := strings.Index(s, begin), strings.Index(s, end)
	if i < 0 || j < i {
		t.Fatal("docs/cli.md has no generated command section")
	}
	if got := s[i+len(begin) : j]; got != markdown() {
		t.Errorf("docs/cli.md is out of date: run make cli-docs")
	}
}

func TestCompletionKnowsCommandsVerbsAndSessions(t *testing.T) {
	recent := func(a string) []string { return []string{a + "-s1", a + "-s2"} }
	has := func(got []string, want ...string) bool {
		for _, w := range want {
			found := false
			for _, g := range got {
				found = found || g == w
			}
			if !found {
				return false
			}
		}
		return true
	}
	if c := candidates(nil, recent); !has(c, "status", "sessions", "s", "report", "route", "tap", "completion") || has(c, "__complete") {
		t.Errorf("commands: %v", c)
	}
	if c := candidates([]string{"sessions"}, recent); !has(c, "list", "search", "show", "resume", "ls") {
		t.Errorf("verbs: %v", c)
	}
	if c := candidates([]string{"s", "resume"}, recent); !has(c, "claude", "codex", "copilot") {
		t.Errorf("resume agent: %v", c)
	}
	if c := candidates([]string{"sessions", "show", "codex"}, recent); !has(c, "codex-s1", "--json") {
		t.Errorf("session ids: %v", c)
	}
	if c := candidates([]string{"sessions", "list", "--agent"}, recent); !has(c, "claude", "codex") {
		t.Errorf("--agent value: %v", c)
	}
	for _, sh := range []string{"bash", "zsh"} {
		out, _, code := hive(t, "completion", sh)
		if code != exitOK || !strings.Contains(out, "hive __complete") {
			t.Errorf("completion %s: %d %q", sh, code, out)
		}
	}
}

func TestSessionsFromRealFiles(t *testing.T) {
	d := scratch(t)
	claude := filepath.Join(d, "claude")
	os.MkdirAll(claude, 0o755)
	os.WriteFile(filepath.Join(claude, "history.jsonl"), []byte(
		`{"display":"fix the flaky kubectl test","pastedContents":{},"timestamp":1790758800000,"project":"/home/u/proj","sessionId":"sess1"}`+"\n"+
			`{"display":"now run it again","pastedContents":{},"timestamp":1790758860000,"project":"/home/u/proj","sessionId":"sess1"}`+"\n"+
			`{"display":"and commit","pastedContents":{},"timestamp":1790758920000,"project":"/home/u/proj","sessionId":"sess1"}`+"\n"+
			`{"display":"what is this error","pastedContents":{},"timestamp":1790758980000,"project":"/home/u/proj","sessionId":"quick"}`+"\n"), 0o600)

	out, errOut, code := hive(t, "sessions", "list", "--json")
	var rows []sessionRow
	// A one-prompt session is short: left out unless --all.
	if code != exitOK || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0].Session != "sess1" || rows[0].Prompts != 3 {
		t.Fatalf("list: %d %q %q", code, out, errOut)
	}
	out, _, _ = hive(t, "sessions", "list", "--all", "--json")
	if json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 2 || rows[1].Session != "quick" || !rows[1].Short {
		t.Errorf("--all: %q", out)
	}
	if out, _, _ := hive(t, "sessions"); !strings.HasPrefix(out, "claude  sess1  ") {
		t.Errorf("text list should start with agent and id: %q", out)
	}
	out, _, code = hive(t, "s", "f", "kubectl")
	if code != exitOK || !strings.Contains(out, "sess1") || !strings.Contains(out, "kubectl") {
		t.Errorf("search: %d %q", code, out)
	}
	if _, _, code := hive(t, "s", "f", "nothing-like-this-anywhere"); code != exitError {
		t.Errorf("no match should be exit 1, got %d", code)
	}
	out, _, code = hive(t, "sessions", "resume", "claude", "sess1")
	if code != exitOK || strings.TrimSpace(out) != "cd /home/u/proj && claude -r sess1" {
		t.Errorf("resume: %d %q", code, out)
	}
	if _, errOut, code := hive(t, "sessions", "show", "claude", "nope"); code != exitError || !strings.Contains(errOut, "no claude session") {
		t.Errorf("unknown session: %d %q", code, errOut)
	}
}

func TestNoColourIntoAPipe(t *testing.T) {
	scratch(t)
	out, _, _ := hive(t, "status", "--no-probe")
	if strings.Contains(out, "\x1b[") {
		t.Errorf("escape codes in piped output: %q", out)
	}
}

func TestFlagsMayFollowArguments(t *testing.T) {
	d := scratch(t)
	claude := filepath.Join(d, "claude")
	os.MkdirAll(claude, 0o755)
	os.WriteFile(filepath.Join(claude, "history.jsonl"), []byte(`{"display":"tap the statusline","pastedContents":{},"timestamp":1790758800000,"project":"/p","sessionId":"s1"}`+"\n"), 0o600)
	out, errOut, code := hive(t, "s", "f", "tap", "--json", "--limit", "5")
	var hits []hitRow
	if code != exitOK || json.Unmarshal([]byte(out), &hits) != nil || len(hits) != 1 {
		t.Errorf("flags after the query: %d %q %q", code, out, errOut)
	}
	// After --, everything is the query.
	out, _, _ = hive(t, "s", "f", "--json", "--", "--json")
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("-- should end the flags: %q", out)
	}
}

func TestValueFlagWithoutValueIsAUsageError(t *testing.T) {
	d := scratch(t)
	t.Chdir(d)
	if _, errOut, code := hive(t, "report", "--out"); code != exitUsage || !strings.Contains(errOut, "needs an argument") {
		t.Errorf("report --out: %d %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(d, "--")); err == nil {
		t.Error(`report --out wrote a file named "--"`)
	}
}

func TestAgentFilterIsAppliedBeforeTheLimit(t *testing.T) {
	d := scratch(t)
	claude, codex := filepath.Join(d, "claude"), filepath.Join(d, "codex", "sessions", "2026", "09", "30")
	os.MkdirAll(claude, 0o755)
	var lines []string
	for i := 0; i < 200; i++ { // far more claude matches than limit*4
		lines = append(lines, fmt.Sprintf(`{"display":"kubectl get pods %d","pastedContents":{},"timestamp":%d,"project":"/p","sessionId":"c%d"}`, i, 1790758800000+int64(i)*1000, i))
	}
	os.WriteFile(filepath.Join(claude, "history.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
	os.MkdirAll(codex, 0o755)
	os.WriteFile(filepath.Join(codex, "rollout-2026-09-30T10-00-00-0199aaaa-0000-7000-8000-000000000009.jsonl"), []byte(
		`{"timestamp":"2026-09-01T10:00:00Z","type":"session_meta","payload":{"id":"0199aaaa-0000-7000-8000-000000000009","cwd":"/p"}}`+"\n"+
			`{"timestamp":"2026-09-01T10:00:01Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"after a long day of reading build output in several terminals I would like to see what the kubectl logs said"}]}}`+"\n"), 0o600)
	out, errOut, code := hive(t, "s", "f", "kubectl", "--agent", "codex", "--json")
	var hits []hitRow
	if code != exitOK || json.Unmarshal([]byte(out), &hits) != nil || len(hits) == 0 || hits[0].Agent != "codex" {
		t.Errorf("codex's match lost behind claude's: %d %q %q", code, out, errOut)
	}
}

func TestPasteSavesTheClipboardImage(t *testing.T) {
	d := scratch(t)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\x0f\x00\x00\x01\x01\x00\x05\x18\xd8N\x00\x00\x00\x00IEND\xaeB`\x82")
	bin := filepath.Join(d, "nobin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "img"), png, 0o600)
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\ncase \"$*\" in *TARGETS*) printf 'image/png\\n';; *image/png*) /bin/cat "+filepath.Join(bin, "img")+";; esac\n"), 0o755)
	t.Setenv("WAYLAND_DISPLAY", "")
	out, errOut, code := hive(t, "paste")
	p := strings.TrimSpace(out)
	if code != exitOK || !strings.HasPrefix(p, filepath.Join(d, "data", "hivemind", "pasted")) || !strings.HasSuffix(p, ".png") {
		t.Fatalf("paste: %d %q %q", code, out, errOut)
	}
	if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("pasted file: %v %v", err, st)
	}
	if out, _, _ := hive(t, "paste", "--clear"); !strings.Contains(out, "removed 1 pasted image") {
		t.Errorf("clear: %q", out)
	}
}

func TestTaskFlowInAThrowawayRepo(t *testing.T) {
	d := scratch(t)
	t.Setenv("PATH", "/usr/bin:/bin")
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.org", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.org", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"} {
		t.Setenv(k, v)
	}
	r := filepath.Join(d, "repo")
	os.MkdirAll(r, 0o755)
	for _, argv := range [][]string{{"git", "init", "-q", "-b", "main"}, {"sh", "-c", "echo a > a.txt"}, {"git", "add", "."}, {"git", "commit", "-qm", "first"}} {
		c := exec.Command(argv[0], argv[1:]...)
		c.Dir = r
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", argv, out)
		}
	}
	out, errOut, code := hive(t, "task", "start", "--agent", "codex", "--repo", r, "add", "a", "readme")
	if code != exitOK || !strings.Contains(out, "codex --no-alt-screen -- 'add a readme'") || !strings.Contains(errOut, "hive/add-a-readme") {
		t.Fatalf("start: %d %q %q", code, out, errOut)
	}
	out, _, _ = hive(t, "task", "list", "--json")
	var ts []struct{ ID, Branch string }
	json.Unmarshal([]byte(out), &ts)
	if len(ts) != 1 {
		t.Fatalf("list: %q", out)
	}
	out, _, code = hive(t, "task", "discard", ts[0].ID)
	if code != exitError || !strings.Contains(out, "nothing that is not in its base branch") {
		t.Errorf("discard without --yes: %d %q", code, out)
	}
	fp := out[strings.LastIndex(out, "--yes ")+len("--yes "):]
	if _, _, code := hive(t, "task", "discard", ts[0].ID, "--yes", "0000"); code != exitError {
		t.Errorf("discard with a wrong fingerprint: %d", code)
	}
	if _, errOut, code := hive(t, "task", "discard", ts[0].ID, "--yes", strings.TrimSpace(fp)); code != exitOK {
		t.Errorf("discard: %d %q", code, errOut)
	}
	// --repo defaults to the directory hive runs in
	t.Chdir(r)
	if _, errOut, code := hive(t, "task", "start", "from", "here"); code != exitOK || !strings.Contains(errOut, "hive/from-here") {
		t.Errorf("start without --repo inside the repo: %d %q", code, errOut)
	}
	// Antigravity takes its first prompt with -i.
	if out, errOut, code := hive(t, "task", "start", "--agent", "gemini", "try", "it"); code != exitOK || !strings.Contains(out, "&& agy -i 'try it'") {
		t.Errorf("antigravity start: %d %q %q", code, out, errOut)
	}

}

func TestReviewADirectoryWithAFakeReviewer(t *testing.T) {
	d := scratch(t)
	bin := filepath.Join(d, "nobin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '{\"type\":\"result\",\"result\":\"a.txt:1 looks fine\",\"session_id\":\"s\"}'\n"), 0o755)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.org", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.org", "GIT_CONFIG_GLOBAL": "/dev/null", "GIT_CONFIG_NOSYSTEM": "1"} {
		t.Setenv(k, v)
	}
	r := filepath.Join(d, "repo")
	os.MkdirAll(r, 0o755)
	for _, argv := range [][]string{{"git", "init", "-q", "-b", "main"}, {"sh", "-c", "echo a > a.txt"}, {"git", "add", "."}, {"git", "commit", "-qm", "first"}, {"sh", "-c", "echo b >> a.txt; echo n > new.txt"}} {
		c := exec.Command(argv[0], argv[1:]...)
		c.Dir = r
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", argv, out)
		}
	}
	if _, errOut, code := hive(t, "review", r); code != exitUsage || !strings.Contains(errOut, "--author") {
		t.Errorf("directory review without --author: %d %q", code, errOut)
	}
	out, errOut, code := hive(t, "review", r, "--author", "codex", "--agent", "claude")
	if code != exitOK || !strings.Contains(out, "a.txt:1 looks fine") || !strings.Contains(errOut, "findings saved in") {
		t.Fatalf("review: %d %q %q", code, out, errOut)
	}
	hs, _ := filepath.Glob(filepath.Join(d, "data", "hivemind", "handoffs", "review-*.md"))
	if len(hs) != 1 {
		t.Errorf("handoffs: %v", hs)
	}
	if _, _, code := hive(t, "review", r, "--author", "claude", "--agent", "claude"); code != exitError {
		t.Errorf("the author as its own reviewer: %d", code)
	}
}

func TestCouncilNeedsAQuestionAndADirectory(t *testing.T) {
	scratch(t)
	if _, errOut, code := hive(t, "council"); code != exitUsage || !strings.Contains(errOut, "ask what?") {
		t.Errorf("no question: %d %q", code, errOut)
	}
	if _, errOut, code := hive(t, "council", "--dir", "/no/such/dir", "why?"); code != exitUsage || !strings.Contains(errOut, "not a directory") {
		t.Errorf("bad dir: %d %q", code, errOut)
	}
	if _, errOut, code := hive(t, "council", "--synth", "not-an-agent", "why?"); code != exitUsage {
		t.Errorf("unknown synthesizer: %d %q", code, errOut)
	}
	// Registered, but with no headless run: refused before any seat starts.
	if _, errOut, code := hive(t, "council", "--synth", "gemini", "why?"); code != exitUsage || !strings.Contains(errOut, "cannot write the synthesis") {
		t.Errorf("synthesizer without a headless run: %d %q", code, errOut)
	}
}

func TestCouncilOutputFailsWithoutASynthesis(t *testing.T) {
	var out, errOut strings.Builder
	c := &call{out: &out, err: &errOut}
	bad := council.View{Status: "failed", Council: council.Council{Note: "cancelled"}, Seats: []council.SeatView{{Seat: council.Seat{Agent: "claude"}, Status: "done", Output: "a"}}}
	if err := printCouncil(c, bad, true); err == nil || !strings.Contains(out.String(), `"status": "failed"`) {
		t.Errorf("--json on a failed council: %v %q", err, out.String())
	}
	out.Reset()
	if err := printCouncil(c, bad, false); err == nil || !strings.Contains(errOut.String(), "cancelled") || !strings.Contains(out.String(), "## Claude Code (done)") {
		t.Errorf("text: %v %q %q", err, out.String(), errOut.String())
	}
	good := council.View{Status: "done", Synthesis: council.SeatView{Seat: council.Seat{Agent: "codex", RunID: "r"}, Status: "done", Output: "they agree"}}
	out.Reset()
	if err := printCouncil(c, good, true); err != nil {
		t.Errorf("--json on a finished council: %v", err)
	}
}

func TestCommandsFindsAndMasks(t *testing.T) {
	d := scratch(t)
	claude := filepath.Join(d, "claude", "projects", "-p")
	os.MkdirAll(claude, 0o755)
	os.WriteFile(filepath.Join(claude, "s1.jsonl"), []byte(
		`{"type":"assistant","sessionId":"s1","cwd":"/p","requestId":"r","timestamp":"2026-10-01T10:00:00Z","message":{"id":"m","model":"claude-opus-5-5","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"kubectl delete pod web --token=abcdef0123456789ABCDEF"}}],"usage":{"input_tokens":1,"output_tokens":1}}}`+"\n"+
			`{"type":"user","sessionId":"s1","timestamp":"2026-10-01T10:00:01Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"Exit code 1\\nforbidden"}]}}`+"\n"), 0o600)
	out, errOut, code := hive(t, "commands", "kubectl", "--risky", "--json")
	var rows []struct {
		Text   string `json:"text"`
		Risky  string `json:"risky"`
		Failed *bool  `json:"failed"`
	}
	if code != exitOK || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	if strings.Contains(rows[0].Text, "abcdef0123456789ABCDEF") || rows[0].Risky == "" || rows[0].Failed == nil || !*rows[0].Failed {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestPrintableAndShortDir(t *testing.T) {
	if got := printable("cat <<EOF\nx\x1b]0;pwned\x07\tEOF"); got != "cat <<EOF⏎x]0;pwned EOF" {
		t.Errorf("= %q", got)
	}
	if got := shortDir("/srv/prosjekter/blåbærsyltetøy", 10); len([]rune(got)) != 10 || !strings.HasSuffix(got, "syltetøy") {
		t.Errorf("= %q", got)
	}
}

func TestNoColorAfterDoubleDashIsText(t *testing.T) {
	no, rest := stripNoColor([]string{"--no-color", "sessions", "search", "--", "--no-color"})
	if !no || strings.Join(rest, " ") != "sessions search -- --no-color" {
		t.Errorf("stripNoColor = %v %q", no, rest)
	}
}
