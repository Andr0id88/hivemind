// Package workspace is the terminal view's tmux: a tmux server on its own
// socket (`tmux -L hivemind`), loaded with the user's own ~/.tmux.conf, so
// windows, split panes and every binding work exactly as in their tmux, the
// workspace outlives the app, and `tmux -L hivemind attach` reaches it from
// any terminal.
//
// Every command here names the socket. Nothing in this package can reach the
// user's default tmux server, where their own sessions live.
package workspace

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Workspace is one tmux server and the session the app attaches to.
type Workspace struct {
	Socket  string // -L name
	Config  string // -f file; empty means tmux's own default, ~/.tmux.conf
	Session string
}

// Default is the app's workspace. HIVEMIND_TMUX_SOCKET names another socket,
// for trying the app without touching the real workspace.
func Default() *Workspace {
	sock := os.Getenv("HIVEMIND_TMUX_SOCKET")
	if sock == "" {
		sock = "hivemind"
	}
	return &Workspace{Socket: sock, Session: "hivemind"}
}

func (w *Workspace) base() []string {
	a := []string{"-L", w.Socket}
	if w.Config != "" {
		a = append(a, "-f", w.Config)
	}
	return a
}

// AttachArgv is what the terminal view runs: attach to the session, creating
// it (in dir) the first time.
func (w *Workspace) AttachArgv(dir string) []string {
	a := append([]string{"tmux"}, w.base()...)
	a = append(a, "new-session", "-A", "-s", w.Session)
	if dir != "" {
		a = append(a, "-c", Literal(dir))
	}
	return a
}

func (w *Workspace) run(args ...string) error {
	_, err := w.output(args...)
	return err
}

func (w *Workspace) output(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "tmux", append(w.base(), args...)...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("tmux %s: %v: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// DefaultTerminal is the TERM tmux gives a pane in the workspace (the
// user's ~/.tmux.conf may set it); tmux-256color when there is no server yet.
func (w *Workspace) DefaultTerminal() string {
	out, err := w.output("show-options", "-gv", "default-terminal")
	if v := strings.TrimSpace(out); err == nil && v != "" {
		return v
	}
	return "tmux-256color"
}

// Ensure starts the session, detached, in dir when it is not running, so
// windows can be placed in it before the app's terminal attaches.
func (w *Workspace) Ensure(dir string) error {
	if w.Running() {
		return nil
	}
	args := []string{"new-session", "-d", "-s", w.Session}
	if dir != "" {
		args = append(args, "-c", Literal(dir))
	}
	return w.run(args...)
}

// Running reports whether the workspace's session exists.
func (w *Workspace) Running() bool {
	return w.run("has-session", "-t", "="+w.Session) == nil
}

// Where a program opens.
type Where string

const (
	Window Where = "window" // a new window
	Right  Where = "right"  // split the current pane side by side
	Down   Where = "down"   // split the current pane, stacked
	// Replace runs the program in the current pane instead of the one there,
	// for the first program of a workspace that has only its initial shell.
	Replace Where = "replace"
)

// Place is a program to open in the workspace.
type Place struct {
	Where   Where
	Dir     string
	Name    string // window name, for Window
	Command string // shell command line; empty is the default shell
	// Target is the pane a split goes beside ("%N"); empty for the current one.
	Target string
	// Recovery is a durable identity set in the same tmux command queue as
	// creation, so an app crash cannot turn a retry into a second agent.
	Recovery string
}

// Run opens a program in a new window or a split of the session's current
// pane (or of Target). The session must exist: the terminal view creates it
// by attaching.
func (w *Workspace) Run(p Place) error {
	_, err := w.RunID(p)
	return err
}

// RunID is Run, and says which pane it made ("%N"; "" for Replace, which
// reuses one).
func (w *Workspace) RunID(p Place) (string, error) {
	target := "=" + w.Session + ":"
	if p.Target != "" {
		target = p.Target
	}
	print := []string{"-P", "-F", "#{pane_id}"}
	var args []string
	switch p.Where {
	case Where("session"):
		args = append([]string{"new-session", "-d", "-s", w.Session}, print...)
		if p.Name != "" {
			args = append(args, "-n", Literal(p.Name))
		}
	case Window, "":
		args = append([]string{"new-window", "-t", "=" + w.Session + ":"}, print...)
		if p.Name != "" {
			args = append(args, "-n", Literal(p.Name))
		}
	case Right:
		args = append([]string{"split-window", "-h", "-t", target}, print...)
	case Down:
		args = append([]string{"split-window", "-v", "-t", target}, print...)
	case Replace:
		if p.Name != "" {
			if err := w.run("rename-window", "-t", "="+w.Session+":", Literal(p.Name)); err != nil {
				return "", err
			}
		}
		if p.Command == "" {
			return "", nil // the initial shell is already that, with its chosen name
		}
		args = []string{"respawn-pane", "-k", "-t", "=" + w.Session + ":"}
	default:
		return "", fmt.Errorf("unknown place %q", p.Where)
	}
	if p.Dir != "" {
		args = append(args, "-c", Literal(p.Dir))
	}
	if p.Recovery != "" {
		args = append(args, "sleep 86400", ";", "set-option", "-p", "@hivemind_recovery", p.Recovery,
			";", "set-option", "-p", "remain-on-exit", "on", ";", "respawn-pane", "-k")
		if p.Command != "" {
			args = append(args, p.Command)
		}
	} else if p.Command != "" {
		args = append(args, p.Command)
	}
	out, err := w.output(args...)
	return strings.TrimSpace(out), err
}

// Literal is s as tmux reads it back as plain text where it expands
// formats (a window name, a start directory): # is doubled, so #(...),
// which would run a shell command, and #{...} stay as written.
func Literal(s string) string { return strings.ReplaceAll(s, "#", "##") }

// ServerID names the running tmux server ("pid:start time"): pane ids are
// unique only within one server. "" when none runs.
func (w *Workspace) ServerID() string {
	out, err := w.output("display-message", "-p", "#{pid}:#{start_time}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// Paste types text into a pane as one bracketed paste (a program that asks
// for bracketed paste sees it as pasted, not typed), without Enter: what to
// do with it is the user's.
func (w *Workspace) Paste(paneID, text string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	buf := "hivemind-handback-" + rand.Text()
	load := exec.CommandContext(ctx, "tmux", append(w.base(), "load-buffer", "-b", buf, "-")...)
	load.Stdin = strings.NewReader(text)
	if out, err := load.CombinedOutput(); err != nil {
		return fmt.Errorf("tmux load-buffer: %v: %s", err, strings.TrimSpace(string(out)))
	}
	if err := w.run("paste-buffer", "-p", "-d", "-b", buf, "-t", paneID); err != nil {
		// -d only consumes the buffer on success (the pane may be gone).
		_ = w.run("delete-buffer", "-b", buf)
		return err
	}
	return nil
}

// Pane is one pane of the workspace.
type Pane struct {
	ID           string `json:"id"`
	TTY          string `json:"tty"`
	PID          int    `json:"pid"`
	Dir          string `json:"dir"`
	Window       int    `json:"window"`
	Index        int    `json:"index"`
	WindowName   string `json:"windowName"`
	Active       bool   `json:"active"`
	WindowActive bool   `json:"windowActive"`
	Command      string `json:"command"`
	Layout       string `json:"layout"`
	Recovery     string `json:"recovery"`
	Dead         bool   `json:"dead"`
}

// Quote the field and row separators inside tmux before joining the
// columns. Escape percent first so a literal "%09" round-trips too.
const paneEscape = "s/%/%25/g;s/\t/%09/g;s/\n/%0A/g:"
const paneFormat = "#{pane_id}\t#{pane_tty}\t#{pane_pid}\t" +
	"#{?pane_current_path,#{" + paneEscape + "pane_current_path},#{" + paneEscape + "pane_start_path}}\t" +
	"#{window_index}\t#{" + paneEscape + "window_name}\t#{pane_active}\t#{window_active}\t" +
	"#{" + paneEscape + "pane_current_command}\t#{pane_index}\t#{window_layout}\t#{" + paneEscape + "@hivemind_recovery}\t#{pane_dead}\t#{pid}:#{start_time}"

// Panes lists every pane of the session, or none if it is not running.
func (w *Workspace) Panes() ([]Pane, error) {
	if !w.Running() {
		return nil, nil
	}
	return w.PanesChecked()
}

// PanesChecked refuses read failures instead of treating an unreachable server as idle.
func (w *Workspace) PanesChecked() ([]Pane, error) {
	panes, _, err := w.paneListing()
	return panes, err
}

// The server identity and its pane numbers must come from the same tmux
// response. A server restart can reuse those numbers between two queries.
func (w *Workspace) paneListing() ([]Pane, string, error) {
	out, err := w.output("list-panes", "-s", "-t", "="+w.Session, "-F", paneFormat)
	if err != nil {
		// Do not confuse an unreadable server with an absent one. Only accept
		// tmux's absent-server diagnostics with a missing or stale socket,
		// or a successful session listing proving this dedicated session absent.
		base := os.Getenv("TMUX_TMPDIR")
		if base == "" {
			base = "/tmp"
		}
		if filepath.Base(w.Socket) == w.Socket && w.Socket != "" {
			socket := filepath.Join(base, fmt.Sprintf("tmux-%d", os.Getuid()), w.Socket)
			if absentSocket(socket, err) {
				return nil, "", nil
			}
		}
		sessions, readErr := w.output("list-sessions", "-F", "#{session_name}")
		if readErr == nil && strings.TrimSpace(sessions) != "" {
			present := false
			for _, name := range strings.Split(strings.TrimSpace(sessions), "\n") {
				if name == w.Session {
					present = true
				}
			}
			if !present {
				return nil, "", nil
			}
		}
		return nil, "", err
	}

	var panes []Pane
	var server string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 14 || (server != "" && server != f[13]) {
			return nil, "", fmt.Errorf("invalid tmux pane status")
		}
		server = f[13]
		for _, i := range []int{3, 5, 8, 11} {
			f[i], err = url.PathUnescape(f[i])
			if err != nil {
				return nil, "", fmt.Errorf("invalid tmux pane field: %w", err)
			}
		}
		idx, _ := strconv.Atoi(f[9])
		pid, _ := strconv.Atoi(f[2])
		win, _ := strconv.Atoi(f[4])
		panes = append(panes, Pane{ID: f[0], TTY: f[1], PID: pid, Dir: f[3], Window: win, Index: idx, WindowName: f[5],
			Active: f[6] == "1", WindowActive: f[7] == "1", Command: f[8], Layout: f[10], Recovery: f[11], Dead: f[12] == "1"})
	}
	return panes, server, nil
}

// tmux can leave its socket behind when the last session exits. Require
// both its diagnostic and a refused connection before treating it as gone.
func absentSocket(socket string, readErr error) bool {
	noServer := strings.HasSuffix(readErr.Error(), "no server running on "+socket)
	info, err := os.Lstat(socket)
	if os.IsNotExist(err) {
		return noServer || strings.HasSuffix(readErr.Error(), "error connecting to "+socket+" (No such file or directory)")
	}
	if !noServer || err != nil || info.Mode()&os.ModeSocket == 0 {
		return false
	}
	conn, err := net.DialTimeout("unix", socket, 250*time.Millisecond)
	if err == nil {
		conn.Close()
		return false
	}
	return errors.Is(err, syscall.ECONNREFUSED)
}

// KillPane closes pane id, but only while it still runs wantCommand: a pane
// number reused by another program, or a pane already gone, is refused.
func (w *Workspace) KillPane(id, wantCommand string) error {
	panes, err := w.PanesChecked()
	if err != nil {
		return err
	}
	for _, p := range panes {
		if p.ID != id {
			continue
		}
		if p.Command != wantCommand {
			return fmt.Errorf("pane %s runs %q, not %q; left open", id, p.Command, wantCommand)
		}
		return w.run("kill-pane", "-t", id)
	}
	return fmt.Errorf("pane %s is not in the workspace", id)
}

// shells are what a pane runs when nobody has started anything in it.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "fish": true, "dash": true, "ksh": true}

// Pristine reports whether the session is still as the attach created it:
// one window, one pane, sitting at a shell. Only then may the first program
// replace that pane; anything else the user already made is theirs.
func (w *Workspace) Pristine() bool {
	panes, err := w.Panes()
	if err != nil || len(panes) != 1 {
		return false
	}
	return shells[panes[0].Command]
}

// Select makes a pane the one the attached terminal shows.
func (w *Workspace) Select(paneID string) error {
	if !strings.HasPrefix(paneID, "%") {
		return fmt.Errorf("not a pane id: %q", paneID)
	}
	if err := w.run("select-window", "-t", paneID); err != nil {
		return err
	}
	return w.run("select-pane", "-t", paneID)
}
