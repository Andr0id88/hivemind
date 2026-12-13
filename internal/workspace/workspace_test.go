package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// testWS is a workspace on a throwaway socket with no config, so the test
// neither touches the user's tmux server nor depends on their ~/.tmux.conf.
func testWS(t *testing.T) *Workspace {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	w := &Workspace{Socket: fmt.Sprintf("hivemind-test-%d-%d", os.Getpid(), time.Now().UnixNano()), Config: "/dev/null", Session: "hivemind"}
	t.Cleanup(func() {
		exec.Command("tmux", "-L", w.Socket, "kill-server").Run()
		// kill-server leaves the socket file behind.
		dir := os.Getenv("TMUX_TMPDIR")
		if dir == "" {
			dir = "/tmp"
		}
		os.Remove(filepath.Join(dir, fmt.Sprintf("tmux-%d", os.Getuid()), w.Socket))
	})
	return w
}

func TestAttachArgvUsesOwnSocket(t *testing.T) {
	w := &Workspace{Socket: "hivemind", Session: "hivemind"}
	got := strings.Join(w.AttachArgv("/p"), " ")
	if got != "tmux -L hivemind new-session -A -s hivemind -c /p" {
		t.Errorf("attach argv = %q", got)
	}
	w.Config = "/dev/null"
	if got := strings.Join(w.AttachArgv(""), " "); got != "tmux -L hivemind -f /dev/null new-session -A -s hivemind" {
		t.Errorf("attach argv with config = %q", got)
	}
}

func TestRunWindowsAndSplits(t *testing.T) {
	w := testWS(t)
	dir := t.TempDir()
	// The server must exist first, as it does once the terminal attached.
	if err := w.run("new-session", "-d", "-s", w.Session, "-c", dir, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if err := w.Run(Place{Where: Window, Dir: dir, Name: "claude", Command: "sleep 61"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Run(Place{Where: Right, Dir: dir, Command: "sleep 62"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Run(Place{Where: Down, Dir: dir, Command: "sleep 63"}); err != nil {
		t.Fatal(err)
	}
	panes, err := w.Panes()
	if err != nil {
		t.Fatal(err)
	}
	if len(panes) != 4 {
		t.Fatalf("got %d panes, want 4: %+v", len(panes), panes)
	}
	byWindow := map[string]int{}
	for _, p := range panes {
		byWindow[p.WindowName]++
		if p.Dir != dir {
			t.Errorf("pane %s in %q, want %q", p.ID, p.Dir, dir)
		}
	}
	if byWindow["claude"] != 3 {
		t.Errorf("windows = %v; want the two splits in the new claude window", byWindow)
	}
}

func TestSelectAndRunning(t *testing.T) {
	w := testWS(t)
	if w.Running() {
		t.Fatal("running before anything started")
	}
	if err := w.run("new-session", "-d", "-s", w.Session, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if !w.Running() {
		t.Error("not running after start")
	}
	w.Run(Place{Where: Window, Name: "second", Command: "sleep 61"})
	panes, _ := w.Panes()
	var first Pane
	for _, p := range panes {
		if p.WindowName != "second" {
			first = p
		}
	}
	if err := w.Select(first.ID); err != nil {
		t.Fatal(err)
	}
	panes, _ = w.Panes()
	for _, p := range panes {
		if p.ID == first.ID && !(p.Active && p.WindowActive) {
			t.Errorf("pane %s not active after select: %+v", p.ID, p)
		}
	}
}

func TestPlaceWithoutServerFails(t *testing.T) {
	w := testWS(t)
	if err := w.Run(Place{Where: Right, Command: "true"}); err == nil {
		t.Error("split with no server succeeded")
	}
}

func TestReplaceUsesTheInitialPane(t *testing.T) {
	w := testWS(t)
	if err := w.run("new-session", "-d", "-s", w.Session, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if err := w.Run(Place{Where: Replace, Name: "claude", Command: "sleep 61"}); err != nil {
		t.Fatal(err)
	}
	panes, _ := w.Panes()
	if len(panes) != 1 || panes[0].WindowName != "claude" || panes[0].Index == 0 && panes[0].ID == "" {
		t.Errorf("panes = %+v; want the one initial pane, renamed", panes)
	}
}

func TestPristine(t *testing.T) {
	w := testWS(t)
	if err := w.run("new-session", "-d", "-s", w.Session, "sh"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if !w.Pristine() {
		t.Error("a new session with one shell pane is not pristine")
	}
	// Once the user has a second window, the initial pane is theirs.
	w.Run(Place{Where: Window, Command: "sleep 60"})
	if w.Pristine() {
		t.Error("a session with two windows counts as pristine")
	}
}

func TestPristineIsFalseWhileAProgramRuns(t *testing.T) {
	w := testWS(t)
	// The initial pane runs something other than a shell: vim, an agent.
	if err := w.run("new-session", "-d", "-s", w.Session, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if w.Pristine() {
		t.Error("a pane running a program counts as pristine")
	}
}

func TestDefaultTerminalIsTheServers(t *testing.T) {
	w := testWS(t)
	if got := w.DefaultTerminal(); got != "tmux-256color" {
		t.Errorf("no server yet: %q, want the tmux default", got)
	}
	if err := w.run("new-session", "-d", "-s", w.Session); err != nil {
		t.Fatal(err)
	}
	if err := w.run("set-option", "-g", "default-terminal", "screen-256color"); err != nil {
		t.Fatal(err)
	}
	if got := w.DefaultTerminal(); got != "screen-256color" {
		t.Errorf("default-terminal = %q, want the server's screen-256color", got)
	}
}

func TestEnsureStartsTheSessionDetached(t *testing.T) {
	w := testWS(t)
	if w.Running() {
		t.Fatal("running before Ensure")
	}
	if err := w.Ensure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if !w.Running() {
		t.Error("not running after Ensure")
	}
	if err := w.Ensure(t.TempDir()); err != nil {
		t.Errorf("a second Ensure: %v", err)
	}
}

func TestRunIDSplitsTheTargetPaneAndSaysWhichPaneItMade(t *testing.T) {
	w := testWS(t)
	dir := t.TempDir()
	if err := w.run("new-session", "-d", "-s", w.Session, "-c", dir, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	first, err := w.output("display-message", "-p", "-t", "="+w.Session+":", "#{pane_id}")
	if err != nil {
		t.Fatal(err)
	}
	first = strings.TrimSpace(first)
	// A second window becomes the current one: the split must still go beside the first pane.
	if err := w.Run(Place{Where: Window, Dir: dir, Name: "other", Command: "sleep 61"}); err != nil {
		t.Fatal(err)
	}
	id, err := w.RunID(Place{Where: Right, Target: first, Dir: dir, Command: "sleep 62"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id, "%") {
		t.Fatalf("pane id = %q", id)
	}
	panes, _ := w.Panes()
	var made, orig *Pane
	for i := range panes {
		switch panes[i].ID {
		case id:
			made = &panes[i]
		case first:
			orig = &panes[i]
		}
	}
	if made == nil || orig == nil || made.Window != orig.Window {
		t.Errorf("the new pane %q is not beside %q: %+v", id, first, panes)
	}
}

func TestPasteTypesTextIntoAPaneWithoutEnter(t *testing.T) {
	w := testWS(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "got")
	// cat writes what it reads; it only flushes a line on Enter, so close
	// the pane's input with C-d after the paste to see what arrived.
	if err := w.run("new-session", "-d", "-s", w.Session, "-c", dir, "cat > "+out); err != nil {
		t.Fatal(err)
	}
	pane, _ := w.output("display-message", "-p", "-t", "="+w.Session+":", "#{pane_id}")
	pane = strings.TrimSpace(pane)
	if err := w.Paste(pane, "it locks per key; 'quotes' and $vars stay"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	w.run("send-keys", "-t", pane, "C-d")
	time.Sleep(300 * time.Millisecond)
	b, _ := os.ReadFile(out)
	if got := string(b); got != "it locks per key; 'quotes' and $vars stay" {
		t.Errorf("pasted %q (no Enter expected, so no newline)", got)
	}
	if err := w.Paste("%9999", "x"); err == nil {
		t.Error("a paste into a pane that is not there succeeded")
	}
}

// tmux expands a window name and a start directory as formats, where
// #(...) runs a shell command. A name from a file (a saved prompt's) or a
// directory must reach tmux as plain text.
func TestNamesAndDirsAreNotFormats(t *testing.T) {
	w := testWS(t)
	if err := w.run("new-session", "-d", "-s", w.Session, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	marker := filepath.Join(base, "ran")
	dir := filepath.Join(base, "d #(touch "+marker+"-dir)")
	os.MkdirAll(dir, 0o755)
	name := "prompt #(touch " + marker + ")"
	if _, err := w.RunID(Place{Where: Window, Name: name, Dir: dir, Command: "sleep 60"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	for _, m := range []string{marker, marker + "-dir"} {
		if _, err := os.Stat(m); err == nil {
			t.Errorf("tmux ran a command from a name or directory: %s exists", m)
		}
	}
	out, _ := w.output("list-windows", "-t", "="+w.Session+":", "-F", "#{window_name}|#{pane_current_path}")
	if !strings.Contains(out, name) || !strings.Contains(out, dir) {
		t.Errorf("window = %q; want the name and directory as written", out)
	}
}

// Hold both callers after load-buffer so neither gets to paste first.
func TestConcurrentPastesKeepTheirOwnText(t *testing.T) {
	w := testWS(t)
	dir := t.TempDir()
	real, err := exec.LookPath("tmux")
	if err != nil {
		t.Fatal(err)
	}
	first, err := w.RunID(Place{Where: "session", Command: "cat"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := w.RunID(Place{Where: Window, Command: "cat"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REAL_TMUX", real)
	t.Setenv("BARRIER", dir)
	const wrapper = `#!/bin/sh
set -eu
if [ "$5" = load-buffer ]; then
    "$REAL_TMUX" "$@"
    touch "$BARRIER/ready-$$"
    while [ "$(ls "$BARRIER"/ready-* | wc -l)" -lt 2 ]; do sleep 0.01; done
else
    exec "$REAL_TMUX" "$@"
fi
`
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(wrapper), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	pastes := map[string]string{first: "first text", second: "second text"}
	errs := make(chan error, len(pastes))
	for pane, text := range pastes {
		go func() { errs <- w.Paste(pane, text) }()
	}
	for range pastes {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	for pane, text := range pastes {
		got, err := w.output("capture-pane", "-p", "-t", pane)
		if err != nil || strings.TrimSpace(got) != text {
			t.Errorf("pane %s got %q, want %q: %v", pane, strings.TrimSpace(got), text, err)
		}
	}
}

func TestFailedPasteLeavesNoHandbackBuffer(t *testing.T) {
	w := testWS(t)
	if err := w.run("new-session", "-d", "-s", w.Session, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if err := w.Paste("%9999", "undelivered"); err == nil {
		t.Fatal("missing pane accepted")
	}
	got, err := w.output("list-buffers")
	if err != nil || got != "" {
		t.Fatalf("buffers %q, err %v", got, err)
	}
}

func TestPanesCheckedPreservesSeparatorsAndLiteralEscapes(t *testing.T) {
	w := testWS(t)
	dir := filepath.Join(t.TempDir(), "a\tb\tc\n%09%0A%25 ø")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const name = "review %09 %0A %25"
	if err := w.run("new-session", "-d", "-s", w.Session, "-n", name, "-c", dir, "sleep 60"); err != nil {
		t.Fatal(err)
	}
	if err := w.Run(Place{Where: Window, Name: "other", Command: "sleep 60"}); err != nil {
		t.Fatal(err)
	}
	panes, err := w.PanesChecked()
	if err != nil || len(panes) != 2 || panes[0].Dir != dir || panes[0].WindowName != name || panes[1].WindowName != "other" {
		t.Fatalf("panes %+v, err %v", panes, err)
	}
}
