package term

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestInheritedNvimSocketBelongsToOpenTab(t *testing.T) {
	t.Setenv("NVIM", "/fixture/parent")
	m := NewManager(func(Chunk) {})
	t.Cleanup(m.CloseAll)
	for _, tc := range []struct {
		env, unset []string
		want       string
		present    bool
	}{
		{nil, nil, "/fixture/parent", true},
		{[]string{"NVIM=/fixture/tab"}, nil, "/fixture/tab", true},
		{[]string{"NVIM="}, nil, "", true},
		{nil, []string{"NVIM"}, "", false},
	} {
		tab, err := m.Open(Spec{Argv: []string{"/bin/sleep", "60"}, Env: tc.env, Unset: tc.unset})
		if err != nil {
			t.Fatal(err)
		}
		if value, ok := m.InheritedNvimSocket(tab.ID); value != tc.want || ok != tc.present {
			t.Errorf("got %q, %t, want %q, %t", value, ok, tc.want, tc.present)
		}
		m.Close(tab.ID)
		if _, ok := m.InheritedNvimSocket(tab.ID); ok {
			t.Fatal("closed terminal still supplied an editor socket")
		}
	}
}

// collector gathers what a manager emits, per session.
type collector struct {
	mu   sync.Mutex
	out  map[string]*bytes.Buffer
	done map[string]string // session → error text ("" for a clean end)
}

func newCollector() *collector {
	return &collector{out: map[string]*bytes.Buffer{}, done: map[string]string{}}
}

func (c *collector) emit(ch Chunk) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.out[ch.SessionID] == nil {
		c.out[ch.SessionID] = &bytes.Buffer{}
	}
	c.out[ch.SessionID].Write(ch.Data)
	if ch.Done {
		c.done[ch.SessionID] = ch.Error
	}
}

func (c *collector) text(id string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if b := c.out[id]; b != nil {
		return b.String()
	}
	return ""
}

func (c *collector) ended(id string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.done[id]
	return e, ok
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestRoundTrip(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	defer m.CloseAll()
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", `printf 'ready\n'; read line; printf 'got %s\n' "$line"`}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "prompt", func() bool { return strings.Contains(c.text(s.ID), "ready") })
	if err := m.Send(s.ID, []byte("hello\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "echo", func() bool { return strings.Contains(c.text(s.ID), "got hello") })
	waitFor(t, "end", func() bool { _, ok := c.ended(s.ID); return ok })
	if e, _ := c.ended(s.ID); e != "" {
		t.Errorf("clean exit reported error %q", e)
	}
}

func TestRunsInDirectoryWithTerm(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	defer m.CloseAll()
	dir := t.TempDir()
	s, err := m.Open(Spec{Dir: dir, Argv: []string{"/bin/sh", "-c", `pwd; echo "term=$TERM"; stty size`}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "end", func() bool { _, ok := c.ended(s.ID); return ok })
	out := c.text(s.ID)
	if !strings.Contains(out, dir) || !strings.Contains(out, "term=xterm-256color") {
		t.Errorf("output %q; want the directory and TERM=xterm-256color", out)
	}
}

func TestResize(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	defer m.CloseAll()
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", `read x; stty size`}})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Resize(s.ID, 132, 43); err != nil {
		t.Fatal(err)
	}
	m.Send(s.ID, []byte("\r"))
	waitFor(t, "size", func() bool { return strings.Contains(c.text(s.ID), "43 132") })
}

func TestCloseKillsTheProcess(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	m.Close(s.ID)
	waitFor(t, "end after close", func() bool { _, ok := c.ended(s.ID); return ok })
	if err := m.Send(s.ID, []byte("x")); err == nil {
		t.Error("send to a closed session succeeded")
	}
	if n := len(m.List()); n != 0 {
		t.Errorf("%d sessions listed after close", n)
	}
}

func TestMissingProgramFailsToOpen(t *testing.T) {
	m := NewManager(func(Chunk) {})
	if _, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/nonexistent/agent"}}); err == nil {
		t.Error("opening a missing program succeeded")
	}
}

func TestCloseKillsWhatIgnoresHangup(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	// Ignores SIGHUP, as a program that traps it would; only SIGKILL ends it.
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "trap '' HUP; printf up; sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "start", func() bool { return strings.Contains(c.text(s.ID), "up") })
	m.Close(s.ID)
	deadline := time.Now().Add(killAfter + 3*time.Second)
	for time.Now().Before(deadline) {
		if _, ok := c.ended(s.ID); ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("a program that ignores SIGHUP survived Close")
}

func TestCloseAllWaitsAndKills(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "trap '' HUP; printf up; sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "start", func() bool { return strings.Contains(c.text(s.ID), "up") })
	start := time.Now()
	m.CloseAll()
	if el := time.Since(start); el > killAfter+time.Second {
		t.Errorf("CloseAll took %v", el)
	}
	waitFor(t, "end", func() bool { _, ok := c.ended(s.ID); return ok })
}

func TestUnsetRemovesInheritedVariables(t *testing.T) {
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	c := newCollector()
	m := NewManager(c.emit)
	defer m.CloseAll()
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", `echo "tmux=[${TMUX-unset}]"`}, Unset: []string{"TMUX"}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "end", func() bool { _, ok := c.ended(s.ID); return ok })
	if out := c.text(s.ID); !strings.Contains(out, "tmux=[unset]") {
		t.Errorf("output %q; TMUX should not reach the program", out)
	}
}

func TestBusy(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	defer m.CloseAll()

	sh, err := m.Open(Spec{Title: "sh", Dir: t.TempDir(), Argv: []string{"/bin/bash", "--norc", "--noprofile", "-i"}})
	if err != nil {
		t.Fatal(err)
	}
	m.Send(sh.ID, []byte("echo ready\n"))
	waitFor(t, "the shell", func() bool { return strings.Contains(c.text(sh.ID), "ready") })
	if b, err := m.Busy(sh.ID); err != nil || b != "" {
		t.Errorf("idle shell: busy %q, err %v", b, err)
	}
	m.Send(sh.ID, []byte("sleep 30\n"))
	waitFor(t, "sleep in the foreground", func() bool { b, _ := m.Busy(sh.ID); return b == "sleep" })
	m.Send(sh.ID, []byte{3}) // Ctrl C
	waitFor(t, "the shell again", func() bool { b, _ := m.Busy(sh.ID); return b == "" })

	// A program that is not a shell runs as the terminal itself.
	p, err := m.Open(Spec{Title: "sleep", Dir: t.TempDir(), Argv: []string{"sleep", "30"}})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := m.Busy(p.ID); b != "sleep" {
		t.Errorf("program tab: busy %q", b)
	}

	// An agent tab: a login shell that execs the agent (launch.Terminal).
	ag, err := m.Open(Spec{Title: "agent", Dir: t.TempDir(), Argv: []string{"/bin/bash", "-lc", "exec sleep 30"}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the exec", func() bool { b, _ := m.Busy(ag.ID); return b == "sleep" })

	q, _ := m.Open(Spec{Title: "true", Dir: t.TempDir(), Argv: []string{"true"}})
	waitFor(t, "true to end", func() bool { _, ok := c.ended(q.ID); return ok })
	if b, _ := m.Busy(q.ID); b != "" {
		t.Errorf("ended: busy %q", b)
	}
}

// One shared deadline must cover every terminal: a timer that fires once
// released only the first, and shutdown hung on the second.
func TestCloseAllKillsEveryStubbornTerminal(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	var ids []string
	for range 2 {
		s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "trap '' HUP; printf up; exec sleep 60"}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
		waitFor(t, "start", func() bool { return strings.Contains(c.text(s.ID), "up") })
	}
	done := make(chan struct{})
	go func() { m.CloseAll(); close(done) }()
	select {
	case <-done:
	case <-time.After(killAfter + 2*time.Second):
		t.Fatal("CloseAll still waiting after the kill deadline")
	}
	for _, id := range ids {
		waitFor(t, "end of "+id, func() bool { _, ok := c.ended(id); return ok })
	}
}

// A terminal closed just before quitting is no longer listed, but its
// program may still be running: shutdown waits for it too.
func TestCloseAllWaitsForATerminalBeingClosed(t *testing.T) {
	c := newCollector()
	m := NewManager(c.emit)
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "trap '' HUP; printf up; exec sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "start", func() bool { return strings.Contains(c.text(s.ID), "up") })
	m.Close(s.ID)
	m.CloseAll()
	if _, ok := c.ended(s.ID); !ok {
		t.Fatal("CloseAll returned while a closed terminal's program still ran")
	}
}

// Output reaches the window in the order the program wrote it, and the end
// comes after all of it, however slow the window is to take a chunk.
func TestOutputStaysInOrderBeforeTheEnd(t *testing.T) {
	var mu sync.Mutex
	var got []string
	stalled := make(chan struct{})
	var once sync.Once
	m := NewManager(func(ch Chunk) {
		if strings.Contains(string(ch.Data), "FIRST") {
			once.Do(func() { close(stalled) })
			time.Sleep(150 * time.Millisecond) // a window busy with the first chunk
		}
		mu.Lock()
		defer mu.Unlock()
		if ch.Done {
			got = append(got, "DONE")
		} else {
			got = append(got, string(ch.Data))
		}
	})
	defer m.CloseAll()
	s, err := m.Open(Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "printf FIRST; read line; printf SECOND"}})
	if err != nil {
		t.Fatal(err)
	}
	<-stalled
	if err := m.Send(s.ID, []byte("\n")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "end", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(got) > 0 && got[len(got)-1] == "DONE"
	})
	mu.Lock()
	defer mu.Unlock()
	all := strings.Join(got[:len(got)-1], "")
	if !strings.HasPrefix(all, "FIRST") || !strings.HasSuffix(all, "SECOND") || strings.Count(strings.Join(got, "|"), "DONE") != 1 {
		t.Errorf("chunks out of order: %q", got)
	}
}

// Failed foreground detection cannot be interpreted as a shell waiting at
// a prompt. The frontend must ask before hanging up on an unknown process.
func TestBusyCannotInspectForeground(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	m := NewManager(func(Chunk) {})
	m.open["tab"] = &running{
		Session: Session{Argv: []string{"bash"}},
		cmd:     &exec.Cmd{Process: &os.Process{Pid: 2147483647}},
		pty:     read, exited: make(chan struct{}),
	}
	if what, err := m.Busy("tab"); err == nil && what == "" {
		t.Fatal("failed foreground read reported as idle")
	}
}
