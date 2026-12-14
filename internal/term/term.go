// Package term runs programs in pseudo-terminals for the app's terminal
// view: an agent CLI or a shell, with its output streamed to the window and
// the window's keystrokes and size sent back.
//
// It is k8sdockside's terminal service with a local PTY where that one has a
// pod exec: output gathered into chunks (a screenful, or a frame's worth of
// time, whichever comes first) so a program printing fast cannot flood the
// bridge to the window, and a final chunk that says the session ended and how.
package term

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

const (
	batchBytes = 8 << 10
	batchEvery = 16 * time.Millisecond
)

// Chunk is output for the window, or the news that a session ended.
type Chunk struct {
	SessionID string
	Data      []byte
	Done      bool
	Error     string
}

// Spec is what to run.
type Spec struct {
	Title string
	Dir   string
	Argv  []string
	Env   []string // added to this process's environment
	// Unset names inherited variables the program must not see: TMUX, for
	// a tmux that would otherwise refuse to start inside the user's own.
	Unset []string
}

// Session is an open terminal, as the window lists it.
type Session struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Dir     string    `json:"dir"`
	Argv    []string  `json:"argv"`
	Started time.Time `json:"started"`
	PID     int       `json:"pid"`
}

type running struct {
	Session
	pty    *os.File
	cmd    *exec.Cmd
	once   sync.Once
	exited chan struct{} // closed once the process has been waited for
}

// killAfter is how long a hung-up program gets to exit before SIGKILL.
const killAfter = 3 * time.Second

// Manager owns every open terminal.
type Manager struct {
	emit func(Chunk)
	mu   sync.Mutex
	open map[string]*running
	// closing are terminals Close has hung up on whose program has not yet
	// been waited for: no longer listed, but CloseAll still owes them a kill.
	closing    map[string]*running
	nextID     atomic.Int64
	restarting bool
}

func NewManager(emit func(Chunk)) *Manager {
	return &Manager{emit: emit, open: map[string]*running{}, closing: map[string]*running{}}
}

// Open starts spec in a new terminal of 80x24; the window resizes it as soon
// as it has measured itself.
func (m *Manager) Open(spec Spec) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.restarting {
		return Session{}, errors.New("cannot open a terminal while Hivemind is restarting")
	}
	if len(spec.Argv) == 0 {
		return Session{}, errors.New("nothing to run")
	}
	cmd := exec.Command(spec.Argv[0], spec.Argv[1:]...)
	cmd.Dir = spec.Dir
	cmd.Env = append(append(environ(spec.Unset), "TERM=xterm-256color", "COLORTERM=truecolor"), spec.Env...)
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 80, Rows: 24})
	if err != nil {
		return Session{}, fmt.Errorf("starting %s: %w", spec.Argv[0], err)
	}
	id := fmt.Sprintf("term-%d", m.nextID.Add(1))
	title := spec.Title
	if title == "" {
		title = spec.Argv[0]
	}
	r := &running{Session: Session{ID: id, Title: title, Dir: spec.Dir, Argv: spec.Argv, Started: time.Now(), PID: cmd.Process.Pid},
		pty: f, cmd: cmd, exited: make(chan struct{})}
	m.open[id] = r
	go m.pump(r)
	return r.Session, nil
}

func environ(unset []string) []string {
	var out []string
next:
	for _, kv := range os.Environ() {
		for _, u := range unset {
			if strings.HasPrefix(kv, u+"=") {
				continue next
			}
		}
		out = append(out, kv)
	}
	return out
}

// pump copies output to the window in batches until the program exits.
// Batches are taken and emitted under one lock, so two flushes (the ticker's
// and a full buffer's) cannot overtake each other, and the end comes last.
func (m *Manager) pump(r *running) {
	var mu sync.Mutex
	var emitting sync.Mutex
	var buf []byte
	flush := func() {
		emitting.Lock()
		defer emitting.Unlock()
		mu.Lock()
		data := buf
		buf = nil
		mu.Unlock()
		if len(data) > 0 {
			m.emit(Chunk{SessionID: r.ID, Data: data})
		}
	}
	stop := make(chan struct{})
	ticking := make(chan struct{})
	go func() {
		defer close(ticking)
		t := time.NewTicker(batchEvery)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				flush()
			}
		}
	}()
	b := make([]byte, 32<<10)
	for {
		n, err := r.pty.Read(b)
		if n > 0 {
			mu.Lock()
			buf = append(buf, b[:n]...)
			full := len(buf) >= batchBytes
			mu.Unlock()
			if full {
				flush()
			}
		}
		if err != nil {
			break // EIO once the program has exited and the PTY drained
		}
	}
	close(stop)
	<-ticking
	flush()
	werr := r.cmd.Wait()
	r.pty.Close()
	m.mu.Lock()
	delete(m.open, r.ID)
	delete(m.closing, r.ID)
	m.mu.Unlock()
	done := Chunk{SessionID: r.ID, Done: true}
	var exit *exec.ExitError
	switch {
	case werr == nil:
	case errors.As(werr, &exit) && exit.Exited():
		done.Error = fmt.Sprintf("exited with status %d", exit.ExitCode())
	case errors.As(werr, &exit):
		// Killed by a signal: Close, which is the user's own doing.
	default:
		done.Error = werr.Error()
	}
	m.emit(done)
	close(r.exited)
}

func (m *Manager) get(id string) (*running, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.open[id]
	if !ok {
		return nil, errors.New("this terminal has closed")
	}
	return r, nil
}

// InheritedNvimSocket returns only the NVIM setting passed to this terminal
// at launch. Keep the rest of the environment out of session data.
func (m *Manager) InheritedNvimSocket(id string) (string, bool) {
	r, err := m.get(id)
	if err != nil {
		return "", false
	}
	// os/exec uses the last value when Spec.Env overrides an inherited key.
	for i := len(r.cmd.Env) - 1; i >= 0; i-- {
		if socket, ok := strings.CutPrefix(r.cmd.Env[i], "NVIM="); ok {
			return socket, true
		}
	}
	return "", false
}

// Send types into a terminal.
func (m *Manager) Send(id string, data []byte) error {
	r, err := m.get(id)
	if err != nil {
		return err
	}
	_, err = r.pty.Write(data)
	return err
}

// Resize tells the program its window's size in cells.
func (m *Manager) Resize(id string, cols, rows int) error {
	if cols <= 0 || rows <= 0 || cols > 1000 || rows > 1000 {
		return nil // not a size any window measured
	}
	r, err := m.get(id)
	if err != nil {
		return err
	}
	return pty.Setsize(r.pty, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// Close hangs up on a terminal: SIGHUP to its process group, as closing a
// terminal window does, then SIGKILL if it has not exited within killAfter.
// Whether it exited is asked of the process, not of the listing, which drops
// the terminal at once.
func (m *Manager) Close(id string) {
	r, err := m.get(id)
	if err != nil {
		return
	}
	m.mu.Lock()
	if m.open[id] == r {
		delete(m.open, id)
		m.closing[id] = r
	}
	m.mu.Unlock()
	r.once.Do(func() {
		hangUp(r)
		go func() {
			select {
			case <-r.exited:
			case <-time.After(killAfter):
				kill(r)
			}
		}()
	})
}

func hangUp(r *running) {
	pid := r.cmd.Process.Pid
	syscall.Kill(-pid, syscall.SIGHUP)
	r.cmd.Process.Signal(syscall.SIGHUP)
}

func kill(r *running) {
	syscall.Kill(-r.cmd.Process.Pid, syscall.SIGKILL)
	r.cmd.Process.Kill()
}

// List is the open terminals, oldest first.
func (m *Manager) List() []Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Session, 0, len(m.open))
	for _, r := range m.open {
		out = append(out, r.Session)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out
}

// CloseAll hangs up on everything when the app quits, and waits for it: the
// process is about to exit, so a timer left to fire later never would.
//
// The deadline is shared and, once passed, stays passed: every program still
// running then is killed, not only the first one waited on.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*running, 0, len(m.open)+len(m.closing))
	for id, r := range m.open {
		all = append(all, r)
		delete(m.open, id)
	}
	for id, r := range m.closing {
		all = append(all, r)
		delete(m.closing, id)
	}
	m.mu.Unlock()
	for _, r := range all {
		r.once.Do(func() { hangUp(r) })
	}
	expired := make(chan struct{})
	timer := time.AfterFunc(killAfter, func() { close(expired) })
	defer timer.Stop()
	for _, r := range all {
		select {
		case <-r.exited:
			continue
		case <-expired:
		}
		kill(r)
		select { // SIGKILL cannot be ignored; bounded only for a process stuck in the kernel
		case <-r.exited:
		case <-time.After(time.Second):
		}
	}
}

// shells are the programs a terminal is idle in when nothing else runs.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true, "nu": true}

// Busy is the name of what runs in a terminal, "" when it only waits for
// input (a shell at its prompt) or has ended: the program in the PTY's
// foreground process group, or the terminal's own program when it is not a
// shell (an agent).
func (m *Manager) Busy(id string) (string, error) {
	r, err := m.get(id)
	if err != nil {
		return "", nil
	}
	select {
	case <-r.exited:
		return "", nil
	default:
	}
	pgrp := 0
	var ierr error
	// Through Control, not Fd: Fd would put the PTY in blocking mode under
	// the goroutine that reads it.
	conn, err := r.pty.SyscallConn()
	if err != nil {
		return "", err
	}
	if err = conn.Control(func(fd uintptr) { pgrp, ierr = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) }); err != nil {
		return "", err
	}
	if ierr != nil {
		return "", ierr
	}
	if pgrp <= 0 {
		return "", errors.New("foreground process is unknown")
	}
	// An agent tab starts as a shell and then execs the agent. Argv[0]
	// cannot tell us that the shell is idle if the process lookup fails.
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pgrp))
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(b))
	if name == "" {
		return "", errors.New("foreground process has no name")
	}
	if pgrp == r.cmd.Process.Pid && shells[strings.TrimPrefix(name, "-")] {
		return "", nil
	}
	return name, nil
}
