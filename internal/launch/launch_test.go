package launch

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestResumeCommands(t *testing.T) {
	cases := map[string]string{
		"claude":  "cd '/home/u/my proj' && claude -r abc",
		"codex":   "cd '/home/u/my proj' && codex --no-alt-screen resume abc",
		"copilot": "cd '/home/u/my proj' && copilot --resume=abc",
		"gemini":  "cd '/home/u/my proj' && agy --conversation abc",
	}
	for agent, want := range cases {
		if got := Resume(agent, "abc", "/home/u/my proj").Shell(); got != want {
			t.Errorf("%s: %q, want %q", agent, got, want)
		}
	}
	if got := Resume("claude", "x'; rm -rf ~", "").Shell(); got != `claude -r 'x'\''; rm -rf ~'` {
		t.Errorf("hostile id not quoted: %q", got)
	}
}

func TestTerminalSpec(t *testing.T) {
	dir := t.TempDir()
	s, err := Terminal(Request{Kind: "claude", Dir: dir, Resume: "abc-123"}, "/bin/zsh", "/home/u")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.Argv, " ") != "/bin/zsh -lc "+setTerm+"exec claude -r abc-123" || s.Dir != dir {
		t.Errorf("spec = %+v", s)
	}
	sh, _ := Terminal(Request{Kind: "shell", Dir: dir}, "", "/home/u")
	if strings.Join(sh.Argv, " ") != "/bin/sh -lc "+setTerm+"exec /bin/sh" {
		t.Errorf("shell spec = %+v", sh)
	}
	if _, err := Terminal(Request{Kind: "rm -rf /", Dir: dir}, "/bin/sh", ""); err == nil {
		t.Error("unknown kind accepted")
	}
	if _, err := Terminal(Request{Kind: "codex", Dir: "/definitely/not/here"}, "/bin/sh", ""); err == nil {
		t.Error("missing directory accepted")
	}
	hostile, _ := Terminal(Request{Kind: "codex", Dir: dir, Resume: "x'; touch /tmp/pwn; '"}, "/bin/sh", "")
	if !strings.Contains(hostile.Argv[2], `'x'\''; touch /tmp/pwn; '\'''`) {
		t.Errorf("resume id not quoted: %q", hostile.Argv[2])
	}
}

func TestTerminalDirTilde(t *testing.T) {
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "repo", "x"), 0o755)
	for _, in := range []string{"~/repo/x", "repo/x", "~"} {
		s, err := Terminal(Request{Kind: "shell", Dir: in}, "/bin/sh", home)
		if err != nil {
			t.Errorf("%q: %v", in, err)
			continue
		}
		if !filepath.IsAbs(s.Dir) || !strings.HasPrefix(s.Dir, home) {
			t.Errorf("%q resolved to %q, want under %q", in, s.Dir, home)
		}
	}
}

func TestTerminalInitialPrompt(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"claude":  setTerm + "exec claude -- '- carry out the plan'",
		"codex":   setTerm + "exec codex --no-alt-screen -- '- carry out the plan'",
		"copilot": setTerm + "exec copilot '--interactive=- carry out the plan'",
		"gemini":  setTerm + "exec agy -i '- carry out the plan'",
	}
	for kind, want := range cases {
		s, err := Terminal(Request{Kind: kind, Dir: dir, Prompt: "- carry out the plan"}, "/bin/sh", "/home/u")
		if err != nil {
			t.Fatal(err)
		}
		if s.Argv[2] != want {
			t.Errorf("%s: %q, want %q", kind, s.Argv[2], want)
		}
	}
}

// A login profile that exports its own TERM (say one that sets TERM=ghostty, which
// has no terminfo entry here) must not decide what the program believes it
// is drawing on: the terminal is xterm.js.
func TestTermIsSetAfterTheLoginProfile(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(filepath.Join(home, ".profile"), []byte("export TERM=ghostty\n"), 0o644)
	t.Setenv("HOME", home)
	for _, kind := range []string{"shell", "codex"} {
		s, err := Terminal(Request{Kind: kind, Dir: home}, "/bin/sh", home)
		if err != nil {
			t.Fatal(err)
		}
		script := s.Argv[2]
		// Run the same script, with the program swapped for printing TERM.
		script = strings.Replace(script, "exec codex", "echo $TERM #", 1)
		script = strings.Replace(script, "exec /bin/sh", "echo $TERM #", 1)
		out, err := exec.Command("/bin/sh", "-lc", script).Output()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != "xterm-256color" {
			t.Errorf("%s: TERM = %q after the profile ran, want xterm-256color", kind, got)
		}
	}
}

func TestTermValueAndShellsThatAreNotPOSIX(t *testing.T) {
	dir := t.TempDir()
	// Inside tmux, the pane's own terminal type.
	s, _ := WithTerm(Request{Kind: "codex", Dir: dir}, "/bin/zsh", "/home/u", "tmux-256color")
	if !strings.Contains(s.Argv[2], "export TERM=tmux-256color;") {
		t.Errorf("in tmux: %q", s.Argv[2])
	}
	// No terminal type to set: the command as before.
	s, _ = WithTerm(Request{Kind: "codex", Dir: dir}, "/bin/zsh", "/home/u", "")
	if s.Argv[2] != "exec codex --no-alt-screen" {
		t.Errorf("no TERM: %q", s.Argv[2])
	}
	// A shell whose syntax this is not: nothing it cannot run.
	for _, sh := range []string{"/usr/bin/nu", "/bin/tcsh", "/usr/bin/csh"} {
		s, _ := Terminal(Request{Kind: "shell", Dir: dir}, sh, "/home/u")
		if strings.Join(s.Argv, " ") != sh+" -l" {
			t.Errorf("%s shell: %v", sh, s.Argv)
		}
		a, _ := Terminal(Request{Kind: "claude", Dir: dir}, sh, "/home/u")
		if strings.Contains(a.Argv[2], "export") {
			t.Errorf("%s agent: %q", sh, a.Argv[2])
		}
	}
	// fish takes export NAME=VALUE and exec by path.
	f, _ := Terminal(Request{Kind: "shell", Dir: dir}, "/usr/bin/fish", "/home/u")
	if f.Argv[2] != setTerm+"exec /usr/bin/fish" {
		t.Errorf("fish: %q", f.Argv[2])
	}
}

// A prompt longer than tmux takes in one command (16 KiB) or a shell in
// one argument goes through a file: the command line stays short, and the
// agent still gets the prompt exactly.
func TestLongPromptsGoThroughAFile(t *testing.T) {
	home, bin, data := t.TempDir(), t.TempDir(), t.TempDir()
	got := filepath.Join(bin, "got")
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\nfor a; do last=$a; done\nprintf '%s' \"$last\" > "+got+"\n"), 0o755)
	prompt := strings.Repeat("it's a \"quoted\" $(not run) `line`\n", 2000) + "end"
	r, err := Spill(Request{Kind: "claude", Dir: home, Prompt: prompt}, data)
	if err != nil {
		t.Fatal(err)
	}
	if r.Prompt != "" || r.PromptFile == "" {
		t.Fatalf("not spilled: %+v", r.PromptFile)
	}
	if fi, err := os.Stat(r.PromptFile); err != nil || fi.Mode().Perm() != 0o600 || filepath.Dir(r.PromptFile) != data {
		t.Errorf("prompt file %v %v", fi, err)
	}
	spec, err := WithTerm(r, "/bin/sh", home, "")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(strings.Join(spec.Argv, " ")); n > 1024 {
		t.Errorf("the command is %d bytes", n)
	}
	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir, cmd.Env = spec.Dir, []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if b, _ := os.ReadFile(got); string(b) != prompt {
		t.Errorf("the agent got %d bytes, want %d", len(b), len(prompt))
	}
	// A short prompt stays inline, and the window cannot name a file.
	if s, _ := Spill(Request{Kind: "claude", Prompt: "short"}, data); s.PromptFile != "" || s.Prompt != "short" {
		t.Errorf("short = %+v", s)
	}
	var fromJSON Request
	json.Unmarshal([]byte(`{"kind":"claude","promptFile":"/etc/shadow","PromptFile":"/etc/shadow"}`), &fromJSON)
	if fromJSON.PromptFile != "" {
		t.Error("PromptFile came from JSON")
	}
}

func TestModelIsPassedToEachAgent(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		r    Request
		want string
	}{
		{Request{Kind: "claude", Dir: dir, Model: "opus"}, "claude --model opus"},
		{Request{Kind: "codex", Dir: dir, Model: "gpt-5.5-codex"}, "codex --no-alt-screen --model gpt-5.5-codex"},
		{Request{Kind: "copilot", Dir: dir, Model: "gpt-5.4"}, "copilot --model gpt-5.4"},
		{Request{Kind: "claude", Dir: dir, Model: "opus[1m]", Prompt: "hi"}, "claude --model 'opus[1m]' -- hi"},
		{Request{Kind: "codex", Dir: dir, Model: "o3", Prompt: "hi"}, "codex --no-alt-screen --model o3 -- hi"},
		{Request{Kind: "copilot", Dir: dir, Model: "gpt-5.4", Prompt: "hi"}, "copilot --model gpt-5.4 --interactive=hi"},
		{Request{Kind: "gemini", Dir: dir, Model: "gemini-3-pro"}, "agy --model gemini-3-pro"},
		{Request{Kind: "gemini", Dir: dir, Model: "gemini-3-pro", Prompt: "hi"}, "agy --model gemini-3-pro -i hi"},
		{Request{Kind: "gemini", Dir: dir, Resume: "abc-123"}, "agy --conversation abc-123"},
		{Request{Kind: "claude", Dir: dir}, "claude"},
	}
	for _, tc := range cases {
		s, err := WithTerm(tc.r, "/bin/sh", "", "")
		if err != nil {
			t.Errorf("%+v: %v", tc.r, err)
			continue
		}
		if got := strings.TrimPrefix(s.Argv[2], "exec "); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.r, got, tc.want)
		}
	}
	file := filepath.Join(dir, "prompt.txt")
	os.WriteFile(file, []byte("long"), 0o600)
	s, _ := WithTerm(Request{Kind: "copilot", Dir: dir, Model: "gpt-5.4", PromptFile: file}, "/bin/sh", "", "")
	if want := `exec copilot --model gpt-5.4 --interactive="$(cat ` + file + `)"`; s.Argv[2] != want {
		t.Errorf("copilot prompt file: %q, want %q", s.Argv[2], want)
	}
	s, _ = WithTerm(Request{Kind: "gemini", Dir: dir, PromptFile: file}, "/bin/sh", "", "")
	if want := `exec agy -i "$(cat ` + file + `)"`; s.Argv[2] != want {
		t.Errorf("antigravity prompt file: %q, want %q", s.Argv[2], want)
	}
}

func TestAModelIsNeverAFlag(t *testing.T) {
	dir := t.TempDir()
	for _, m := range []string{"--dangerously-skip-permissions", "-p", "opus x", "opus;rm", "a\nb", "$(id)"} {
		if _, err := WithTerm(Request{Kind: "claude", Dir: dir, Model: m}, "/bin/sh", "", ""); err == nil {
			t.Errorf("model %q accepted", m)
		}
	}
	if _, err := WithTerm(Request{Kind: "shell", Dir: dir, Model: "opus"}, "/bin/sh", "", ""); err == nil {
		t.Error("a model for a shell accepted")
	}
}

func TestAddDirsGoBeforeThePrompt(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"claude":  setTerm + "exec claude --add-dir /h/x -- 'do it'",
		"codex":   setTerm + "exec codex --no-alt-screen --add-dir /h/x -- 'do it'",
		"copilot": setTerm + "exec copilot --add-dir /h/x '--interactive=do it'",
		"gemini":  setTerm + "exec agy --add-dir /h/x -i 'do it'",
	}
	for kind, want := range cases {
		s, err := Terminal(Request{Kind: kind, Dir: dir, Prompt: "do it", AddDirs: []string{"/h/x"}}, "/bin/sh", "/home/u")
		if err != nil {
			t.Fatal(err)
		}
		if s.Argv[2] != want {
			t.Errorf("%s: %q, want %q", kind, s.Argv[2], want)
		}
	}
}

func TestAddDirMustBeAbsolute(t *testing.T) {
	if _, err := Terminal(Request{Kind: "codex", Dir: t.TempDir(), Prompt: "x", AddDirs: []string{"rel/dir"}}, "/bin/sh", "/home/u"); err == nil {
		t.Error("a relative --add-dir was accepted")
	}
}

// An unknown kind is refused as before: it never becomes a command.
func TestUnknownKindIsRefused(t *testing.T) {
	dir := t.TempDir()
	if _, err := Terminal(Request{Kind: "not-an-agent", Dir: dir}, "/bin/sh", dir); err == nil || err.Error() != `unknown terminal kind "not-an-agent"` {
		t.Fatalf("unknown: %v", err)
	}
	if got := Resume("not-an-agent", "x", dir).Argv; len(got) != 0 {
		t.Fatalf("resume argv %q", got)
	}
}

// agy has no flag to choose a conversation id at launch; "agy -c" continues
// the latest one in the folder. Hivemind runs it only when asked to, never
// in place of a resume, and never for an agent that has no such command.
func TestContinueLatestIsExplicitAndAntigravityOnly(t *testing.T) {
	dir := t.TempDir()
	if got := Continue("gemini", "/home/u/my proj").Shell(); got != "cd '/home/u/my proj' && agy -c" {
		t.Errorf("continue = %q", got)
	}
	for _, kind := range []string{"claude", "codex", "copilot", "shell", "not-an-agent"} {
		if got := Continue(kind, dir).Argv; len(got) != 0 {
			t.Errorf("%s continue argv %q", kind, got)
		}
		if _, err := Terminal(Request{Kind: kind, Dir: dir, Continue: true}, "/bin/sh", dir); err == nil {
			t.Errorf("%s: continue accepted", kind)
		}
	}
	s, err := Terminal(Request{Kind: "gemini", Dir: dir, Continue: true}, "/bin/sh", dir)
	if err != nil {
		t.Fatal(err)
	}
	if s.Argv[2] != setTerm+"exec agy -c" || s.Title != "Gemini · continue latest" {
		t.Errorf("spec = %+v", s)
	}
	// Continue is the whole command: never mixed with a resume id or a prompt.
	for _, r := range []Request{
		{Kind: "gemini", Dir: dir, Continue: true, Resume: "abc"},
		{Kind: "gemini", Dir: dir, Continue: true, Prompt: "hi"},
		{Kind: "gemini", Dir: dir, Continue: true, Model: "m"},
		{Kind: "gemini", Dir: dir, Continue: true, AddDirs: []string{dir}},
		{Kind: "opencode", Dir: dir, Continue: true, Model: "p/m"},
	} {
		if _, err := Terminal(r, "/bin/sh", dir); err == nil {
			t.Errorf("%+v accepted", r)
		}
	}
	var fromJSON Request
	json.Unmarshal([]byte(`{"kind":"gemini","continue":true,"Continue":true}`), &fromJSON)
	if fromJSON.Continue {
		t.Error("Continue came from JSON")
	}
}

// agy reads its first prompt as the value of -i, also a prompt that starts
// with a dash, and a long one read from a file.
func TestAntigravityGetsItsFirstPromptExactly(t *testing.T) {
	home, bin, data := t.TempDir(), t.TempDir(), t.TempDir()
	got := filepath.Join(bin, "got")
	os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nprintf '%s\\0' \"$@\" > "+got+"\n"), 0o755)
	for _, prompt := range []string{"- carry out the plan", strings.Repeat("it's a \"quoted\" $(not run) line\n", 400) + "end"} {
		r, err := Spill(Request{Kind: "gemini", Dir: home, Prompt: prompt}, data)
		if err != nil {
			t.Fatal(err)
		}
		spec, err := WithTerm(r, "/bin/sh", home, "")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
		cmd.Dir, cmd.Env = spec.Dir, []string{"HOME=" + home, "PATH=" + bin + ":/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		b, _ := os.ReadFile(got)
		if want := "-i\x00" + prompt + "\x00"; string(b) != want {
			t.Errorf("agy got %q, want -i and the prompt (%d bytes)", b, len(prompt))
		}
	}
}

const ocID = "ses_da893ce6effe1hA1QN0nYNBHz0"

// opencode's own flags: --session to resume (and to name a new session up
// front), --continue for the latest in the folder, --prompt for a first
// prompt (a positional would be read as the project directory).
func TestOpencodeArgv(t *testing.T) {
	// Without a detected executable, leave resolution to the login shell.
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	if got := Resume("opencode", ocID, "/home/u/my proj").Shell(); got != "cd '/home/u/my proj' && opencode --session "+ocID {
		t.Errorf("resume = %q", got)
	}
	if got := Continue("opencode", "/home/u/my proj").Shell(); got != "cd '/home/u/my proj' && opencode --continue" {
		t.Errorf("continue = %q", got)
	}
	if got := FirstPrompt("opencode", "- do it"); strings.Join(got, "|") != "--prompt|- do it" {
		t.Errorf("first prompt = %q", got)
	}
	if !Supports("opencode") {
		t.Error("opencode is not launchable")
	}
	cases := []struct {
		r    Request
		want string
	}{
		{Request{Kind: "opencode", Dir: dir}, "opencode"},
		{Request{Kind: "opencode", Dir: dir, Model: "anthropic/claude-sonnet-4-5"}, `env 'OPENCODE_CONFIG_CONTENT={"model":"anthropic/claude-sonnet-4-5"}' opencode --standalone`},
		{Request{Kind: "opencode", Dir: dir, Resume: ocID}, "opencode --session " + ocID},
		{Request{Kind: "opencode", Dir: dir, Resume: ocID, Model: "m"}, "opencode --session " + ocID},
		{Request{Kind: "opencode", Dir: dir, Continue: true}, "opencode --continue"},
		{Request{Kind: "opencode", Dir: dir, Prompt: "- carry out the plan"}, "opencode --prompt '- carry out the plan'"},
		{Request{Kind: "opencode", Dir: dir, OpencodeSessionID: ocID}, "opencode --session " + ocID},
		{Request{Kind: "opencode", Dir: dir, OpencodeSessionID: ocID, Model: "local/m", Prompt: "hi"}, `env 'OPENCODE_CONFIG_CONTENT={"model":"local/m"}' opencode --session ` + ocID + " --standalone --prompt hi"},
	}
	for _, tc := range cases {
		s, err := WithTerm(tc.r, "/bin/sh", "", "")
		if err != nil {
			t.Errorf("%+v: %v", tc.r, err)
			continue
		}
		if got := strings.TrimPrefix(s.Argv[2], "exec "); got != tc.want {
			t.Errorf("%+v: %q, want %q", tc.r, got, tc.want)
		}
	}
	file := filepath.Join(dir, "prompt.txt")
	os.WriteFile(file, []byte("long"), 0o600)
	s, err := WithTerm(Request{Kind: "opencode", Dir: dir, OpencodeSessionID: ocID, PromptFile: file}, "/bin/sh", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := `exec opencode --session ` + ocID + ` --prompt "$(cat ` + file + `)"`; s.Argv[2] != want {
		t.Errorf("prompt file: %q, want %q", s.Argv[2], want)
	}
	cs, err := Terminal(Request{Kind: "opencode", Dir: dir, Continue: true}, "/bin/sh", dir)
	if err != nil || cs.Title != "opencode · continue latest" {
		t.Errorf("continue spec = %+v, %v", cs, err)
	}
}

// opencode has no flag for another writable folder: a launch that needs
// one is refused, never started without it.
func TestOpencodeRefusesAddDirs(t *testing.T) {
	_, err := Terminal(Request{Kind: "opencode", Dir: t.TempDir(), Prompt: "x", AddDirs: []string{"/h/x"}}, "/bin/sh", "/home/u")
	if !errors.Is(err, ErrNoAddDirs) {
		t.Errorf("err = %v, want ErrNoAddDirs", err)
	}
}

// A pre-chosen session id is opencode's own shape, for a new opencode
// session only, and never anything a shell or a flag parser reads.
func TestOpencodeSessionIDIsChecked(t *testing.T) {
	dir := t.TempDir()
	for _, r := range []Request{
		{Kind: "opencode", Dir: dir, OpencodeSessionID: "my-custom-id-123"},
		{Kind: "opencode", Dir: dir, OpencodeSessionID: "ses_x'; rm -rf ~"},
		{Kind: "opencode", Dir: dir, OpencodeSessionID: "--continue"},
		{Kind: "opencode", Dir: dir, OpencodeSessionID: ocID, Resume: ocID},
		{Kind: "opencode", Dir: dir, OpencodeSessionID: ocID, Continue: true},
		{Kind: "claude", Dir: dir, OpencodeSessionID: ocID},
		{Kind: "shell", Dir: dir, OpencodeSessionID: ocID},
	} {
		if _, err := WithTerm(r, "/bin/sh", "", ""); err == nil {
			t.Errorf("%+v accepted", r)
		}
	}
	var fromJSON Request
	json.Unmarshal([]byte(`{"kind":"opencode","opencodeSessionID":"`+ocID+`","OpencodeSessionID":"`+ocID+`"}`), &fromJSON)
	if fromJSON.OpencodeSessionID != "" {
		t.Error("OpencodeSessionID came from JSON")
	}
}

func TestNewOpencodeSessionID(t *testing.T) {
	shape := regexp.MustCompile(`^ses_[A-Za-z0-9]{26}$`)
	seen := map[string]bool{}
	for range 200 {
		id := NewOpencodeSessionID()
		if !shape.MatchString(id) {
			t.Fatalf("id %q", id)
		}
		if seen[id] {
			t.Fatalf("id %q twice", id)
		}
		seen[id] = true
	}
}

// A new opencode terminal gets its session id before it starts, so the
// process names its session on its command line; nothing else gets one.
func TestPickSessionNamesNewOpencodeSessionsOnly(t *testing.T) {
	r := PickSession(Request{Kind: "opencode", Prompt: "hi"})
	if !opencodeSessionID.MatchString(r.OpencodeSessionID) {
		t.Errorf("new opencode: %q", r.OpencodeSessionID)
	}
	if again := PickSession(r); again.OpencodeSessionID != r.OpencodeSessionID {
		t.Error("a chosen id was replaced")
	}
	for _, in := range []Request{
		{Kind: "opencode", Resume: ocID},
		{Kind: "opencode", Continue: true},
		{Kind: "claude"},
		{Kind: "shell"},
	} {
		if got := PickSession(in); got.OpencodeSessionID != "" {
			t.Errorf("%+v got %q", in, got.OpencodeSessionID)
		}
	}
	// Every launch path spills: the id is picked there too, also for a
	// short prompt that stays inline.
	s, err := Spill(Request{Kind: "opencode", Prompt: "short"}, t.TempDir())
	if err != nil || s.OpencodeSessionID == "" || s.Prompt != "short" {
		t.Errorf("spill = %+v, %v", s, err)
	}
}

func TestResumeRejectsOptionLikeIDs(t *testing.T) {
	dir := t.TempDir()
	for _, kind := range []string{"claude", "codex", "copilot", "gemini", "opencode"} {
		for _, id := range []string{"--help", "-v", "bad\nid", "bad\x00id"} {
			if cmd := Resume(kind, id, dir); len(cmd.Argv) != 0 || cmd.Shell() != "" {
				t.Errorf("%s accepted %q as a resume command", kind, id)
			}
			if _, err := Terminal(Request{Kind: kind, Dir: dir, Resume: id}, "/bin/sh", dir); err == nil {
				t.Errorf("%s accepted %q as a terminal request", kind, id)
			}
		}
	}
}
