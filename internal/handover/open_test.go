package handover

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/pairs"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

const argSep = "\n--ARG--\n"

type openFixture struct {
	ws     *workspace.Workspace
	origin string
	data   string
	shell  string // fake login shell: runs the command with only the stub agents on PATH
	argv   string // where a stub agent records its arguments
}

func openEnv(t *testing.T) openFixture {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	data := t.TempDir()
	ws := &workspace.Workspace{Socket: fmt.Sprintf("hivemind-test-%d-%d", os.Getpid(), time.Now().UnixNano()), Config: "/dev/null", Session: "hivemind"}
	t.Cleanup(func() { exec.Command("tmux", "-L", ws.Socket, "kill-server").Run() })
	if out, err := exec.Command("tmux", "-L", ws.Socket, "-f", "/dev/null", "new-session", "-d", "-s", "hivemind", "-c", data, "sleep 600").CombinedOutput(); err != nil {
		t.Fatalf("tmux: %v %s", err, out)
	}
	origin, _ := exec.Command("tmux", "-L", ws.Socket, "display-message", "-p", "-t", "=hivemind:", "#{pane_id}").Output()
	argv := filepath.Join(data, "argv")
	stubs := filepath.Join(data, "stubs")
	if err := os.MkdirAll(stubs, 0o755); err != nil {
		t.Fatal(err)
	}
	stub := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n--ARG--\\n' \"$a\"; done > " + argv + ".tmp\nmv " + argv + ".tmp " + argv + "\nexec sleep 600\n"
	for _, n := range []string{"claude", "codex", "copilot", "agy"} {
		if err := os.WriteFile(filepath.Join(stubs, n), []byte(stub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sh := filepath.Join(data, "sh")
	script := "#!/bin/sh\n[ \"$1\" = -lc ] && shift\nPATH=" + stubs + ":/usr/bin:/bin exec /bin/sh -c \"$1\"\n"
	if err := os.WriteFile(sh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return openFixture{ws: ws, origin: strings.TrimSpace(string(origin)), data: data, shell: sh, argv: argv}
}

func (f openFixture) place(opens string) Place {
	return Place{WS: f.ws, Pane: f.origin, Opens: opens, LoginShell: f.shell, Prompts: filepath.Join(f.data, "prompts"), PairsBook: filepath.Join(f.data, "pairs.json")}
}

// args waits for a stub agent to record what it was started with.
func (f openFixture) args(t *testing.T) []string {
	t.Helper()
	for i := 0; i < 60; i++ {
		if b, err := os.ReadFile(f.argv); err == nil && len(b) > 0 {
			return strings.Split(strings.TrimSuffix(string(b), argSep), argSep)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("no stub agent recorded its arguments")
	return nil
}

func hasAddDir(args []string, dir string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--add-dir" && args[i+1] == dir {
			return true
		}
	}
	return false
}

func TestOpenSplitsBesideTheCallerAndBooksAPartner(t *testing.T) {
	f := openEnv(t)
	h, _ := Start(filepath.Join(f.data, "handovers"), Request{From: "claude", To: "codex", Dir: f.data, Task: "make a picture"}, time.Now())
	pane, err := Open(f.place("down"), Request{From: "claude", To: "codex", Dir: f.data, Task: "make a picture"}, h)
	if err != nil {
		t.Fatal(err)
	}
	win := func(p string) string {
		out, _ := exec.Command("tmux", "-L", f.ws.Socket, "display-message", "-p", "-t", p, "#{window_id}").Output()
		return string(out)
	}
	if win(pane) != win(f.origin) {
		t.Errorf("partner %s is not in the caller's window", pane)
	}
	p, ok := pairs.Open(filepath.Join(f.data, "pairs.json")).ByPartner(pane)
	if !ok || p.Action != Action || p.Partner != "codex" || p.Origin.ID != f.origin {
		t.Errorf("booked %+v, %v", p, ok)
	}
	if args := f.args(t); !hasAddDir(args, h.Dir) {
		t.Errorf("partner command lacks --add-dir %s: %q", h.Dir, args)
	}
}

func TestOpenPassesAHostileTaskVerbatim(t *testing.T) {
	for _, to := range []string{"codex", "claude", "copilot", "gemini"} {
		t.Run(to, func(t *testing.T) {
			f := openEnv(t)
			task := "--help \"quoted\" 'single' `touch " + filepath.Join(f.data, "pwned") + "` $(touch " + filepath.Join(f.data, "pwned") + ")\nsecond line"
			r := Request{To: to, Dir: f.data, Task: task}
			h, _ := Start(filepath.Join(f.data, "handovers"), r, time.Now())
			if _, err := Open(f.place(""), r, h); err != nil {
				t.Fatal(err)
			}
			args := f.args(t)
			if _, err := os.Stat(filepath.Join(f.data, "pwned")); err == nil {
				t.Fatal("the task was run by a shell")
			}
			if !hasAddDir(args, h.Dir) {
				t.Errorf("no --add-dir %s in %q", h.Dir, args)
			}
			brief, _ := os.ReadFile(filepath.Join(h.Dir, "brief.md"))
			if !strings.Contains(string(brief), task) {
				t.Error("the brief does not hold the task verbatim")
			}
			want := string(brief)
			if to == "copilot" {
				want = "--interactive=" + want // copilot takes its prompt as one flag argument
			}
			if last := args[len(args)-1]; last != want {
				t.Errorf("the partner got %q, not the brief %q", last, brief)
			}
			if to == "gemini" && args[len(args)-2] != "-i" { // agy's first prompt is -i's value
				t.Errorf("agy got %q", args)
			}
		})
	}
}

func TestOpenSpillsALongBriefAndStillPassesItWhole(t *testing.T) {
	f := openEnv(t)
	task := strings.Repeat("a long task line with $(touch "+filepath.Join(f.data, "pwned")+")\n", launch.SpillAt/20)
	r := Request{To: "codex", Dir: f.data, Task: task}
	h, _ := Start(filepath.Join(f.data, "handovers"), r, time.Now())
	if _, err := Open(f.place(""), r, h); err != nil {
		t.Fatal(err)
	}
	args := f.args(t)
	brief, _ := os.ReadFile(filepath.Join(h.Dir, "brief.md"))
	if len(brief) <= launch.SpillAt {
		t.Fatal("the brief is too short to spill")
	}
	// $(cat file) drops trailing newlines, as it does for every spilled prompt.
	if last := args[len(args)-1]; last != strings.TrimRight(string(brief), "\n") {
		t.Errorf("the spilled brief arrived changed (%d bytes, want %d)", len(last), len(brief))
	}
	if _, err := os.Stat(filepath.Join(f.data, "pwned")); err == nil {
		t.Fatal("the task was run by a shell")
	}
}

func TestPaneAliveIsUnknownWhenTmuxFails(t *testing.T) {
	ws := &workspace.Workspace{Socket: fmt.Sprintf("hivemind-test-none-%d", time.Now().UnixNano()), Config: "/dev/null", Session: "hivemind"}
	if _, err := PaneAlive(ws, "%1")(); err == nil {
		t.Error("no tmux server, yet the pane was reported as known")
	}
}
