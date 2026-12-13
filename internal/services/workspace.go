package services

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/term"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// workspaceTab remembers which terminal is attached to the workspace, so
// opening it twice shows the same one.
type workspaceTab struct {
	mu sync.Mutex
	id string
	// fresh is when the attach created the session. For a short while after,
	// the first program may take its initial pane -- if that pane is still
	// pristine -- instead of opening beside it.
	fresh time.Time
}

const freshFor = time.Minute

// OpenWorkspace attaches a terminal to the app's tmux workspace, starting it
// in dir the first time. It never runs inside the user's own tmux: TMUX is
// dropped, or tmux would refuse to nest.
func (s *TerminalService) OpenWorkspace(dir string) (term.Session, error) {
	s.wsTab.mu.Lock()
	defer s.wsTab.mu.Unlock()
	for _, t := range s.mgr.List() {
		if t.ID == s.wsTab.id {
			return t, nil
		}
	}
	home, _ := os.UserHomeDir()
	d, err := launch.ResolveDir(dir, home)
	if err != nil {
		return term.Session{}, err
	}
	fresh := !s.ws.Running()
	t, err := s.mgr.Open(term.Spec{Title: "Workspace", Dir: d, Argv: s.ws.AttachArgv(d), Unset: []string{"TMUX", "TMUX_PANE"}})
	if err == nil {
		s.wsTab.id = t.ID
		if s.recovery != nil {
			s.recovery.wake()
		}
		if fresh {
			s.wsTab.fresh = time.Now()
		}
	}
	return t, err
}

// Place opens an agent or a shell in the workspace: a new window, or a split
// of the current pane ("right", "down").
func (s *TerminalService) Place(r OpenRequest, where string) error {
	_, err := s.placeIDShell(r, where, "", "")
	return err
}

// placeIDShell is Place beside a given pane (target, "%N"), saying which
// pane it made; loginShell "" is $SHELL.
func (s *TerminalService) placeIDShell(r OpenRequest, where, target, loginShell string) (string, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	return s.placeIDShellUnlocked(r, where, target, loginShell)
}

// placeIDShellUnlocked requires taskWorktreeMu. Task-ID launch resolution and
// actual pane creation must share the same critical section.
func (s *TerminalService) placeIDShellUnlocked(r OpenRequest, where, target, loginShell string) (string, error) {
	if r.Name != "" {
		name, err := workspace.WindowName(r.Name)
		if err != nil {
			return "", err
		}
		r.Name = name
	}
	if !s.ws.Running() {
		return "", errors.New("the workspace is not open")
	}
	if loginShell == "" {
		loginShell = os.Getenv("SHELL")
	}
	home, _ := os.UserHomeDir()
	// tmux takes one command of 16 KiB at most: a long first prompt (a
	// handoff, review findings) goes through a file.
	r, err := s.spill(r)
	if err != nil {
		return "", err
	}
	// Inside tmux a program must believe it draws on tmux, not on xterm.js:
	// the pane's own default-terminal, set after the login profile.
	spec, err := launch.WithTerm(r, loginShell, home, s.ws.DefaultTerminal())
	if err != nil {
		return "", err
	}
	p := workspace.Place{Where: workspace.Where(where), Dir: spec.Dir, Name: r.Kind, Target: target}
	// The first program in a workspace the attach just created goes in its
	// initial window rather than beside it.
	s.wsTab.mu.Lock()
	recent := !s.wsTab.fresh.IsZero() && time.Since(s.wsTab.fresh) < freshFor
	s.wsTab.fresh = time.Time{}
	s.wsTab.mu.Unlock()
	if recent && p.Where == workspace.Window && s.ws.Pristine() {
		p.Where = workspace.Replace
	}
	// An agent's login-shell command, as one line for tmux. A shell is left to
	// tmux: its own default-command (often a plain shell such as /bin/zsh,
	// which never reads the profile, so TERM stays tmux's) is what its panes run anyway.
	if r.Kind != "shell" {
		p.Command = shell.Join(spec.Argv)
	}
	if r.Resume != "" {
		p.Name = r.Kind + "·" + launch.Short(r.Resume)
	}
	if r.Name != "" {
		p.Name = r.Name
	}
	id, err := s.ws.RunID(p)
	if err == nil {
		pid := 0
		if panes, e := s.ws.Panes(); e == nil {
			for _, pane := range panes {
				if pane.ID == id || (id == "" && pane.Active && pane.WindowActive) {
					id, pid = pane.ID, pane.PID
					break
				}
			}
		}
		server := s.ws.RecoveryServerID()
		s.metadataMu.Lock()
		s.metadata["pane:"+server+":"+id] = terminalMetadata{Kind: r.Kind, Dir: spec.Dir, Resume: launch.Conversation(r), PID: pid}
		s.metadataMu.Unlock()
		if s.recovery != nil {
			s.recovery.wake()
		}
	}
	return id, err
}

// PaneInfo is a workspace pane and what runs in it.
type PaneInfo struct {
	workspace.Pane
	Agent   string `json:"agent"`   // "" when the pane runs something else
	Session string `json:"session"` // the agent session, when it says
}

// WorkspacePanes lists the workspace's panes with the agent in each.
func (s *TerminalService) WorkspacePanes() ([]PaneInfo, error) {
	panes, err := s.ws.Panes()
	if err != nil {
		return nil, err
	}
	byTTY := map[string]live.Proc{}
	for _, p := range live.Scan() {
		if p.TTY != "" {
			byTTY[p.TTY] = p
		}
	}
	out := make([]PaneInfo, len(panes))
	for i, p := range panes {
		out[i] = PaneInfo{Pane: p}
		if pr, ok := byTTY[p.TTY]; ok {
			out[i].Agent, out[i].Session = pr.Agent, pr.Session
		}
	}
	return out, nil
}

// SelectPane shows a pane in the workspace terminal.
func (s *TerminalService) SelectPane(id string) error { return s.ws.Select(id) }

// RenameWindow uses a pane's stable identity, never a possibly duplicated name.
func (s *TerminalService) RenameWindow(paneID, name string) error {
	if err := s.ws.RenameWindow(paneID, name); err != nil {
		return err
	}
	if s.recovery != nil {
		s.recovery.wake()
	}
	return nil
}

// workspacePanes are the workspace's panes as live panes, for session
// detection alongside the user's own tmux.
func workspacePanes(ws *workspace.Workspace) map[string]live.Pane {
	out := map[string]live.Pane{}
	panes, _ := ws.Panes()
	for _, p := range panes {
		out[p.TTY] = live.Pane{Session: ws.Session, Window: p.ID, ID: p.ID, Socket: ws.Socket}
	}
	return out
}
