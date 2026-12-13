package services

import (
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/launchpermissions"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/term"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// TerminalEvent tells the window a terminal has output to fetch with
// Output. It carries no output itself: the loopback server's events travel
// on a WebSocket that Wails serves outside the key check (main_server.go),
// so anything sent in an event is readable without the key.
const TerminalEvent = "terminal:ready"

// TerminalReady is the event payload: which terminal, nothing more.
type TerminalReady struct {
	SessionID string `json:"sessionId"`
}

func init() {
	application.RegisterEvent[TerminalReady](TerminalEvent)
}

// outputKept is how much output each terminal keeps for the window to
// fetch; the window fetches at once, so this only covers a slow moment.
const outputKept = 4 << 20

// forgetAfter is how long an ended terminal's output and end stay
// fetchable.
const forgetAfter = 2 * time.Minute

// terminalMetadata keeps only the launch identity, tied to its process. It
// cannot preserve a prompt, command line or a previous process's conversation.
type terminalMetadata struct {
	Kind, Dir, Resume string
	PID               int
}

// TerminalService runs agent CLIs and shells in terminals inside the app.
type TerminalService struct {
	settings             *settings.Store
	permissionMu         sync.Mutex
	permissionChecked    time.Time
	permissionCapability launchpermissions.Capability
	permissionProbe      func() launchpermissions.Capability
	permissionInspect    func(string, string) launchpermissions.Summary
	mgr                  *term.Manager
	out                  *term.Outbox
	ws                   *workspace.Workspace
	wsTab                workspaceTab
	// prompts is where a prompt too long for a command line is written
	// (launch.Spill); "" keeps every prompt inline.
	prompts    string
	metadataMu sync.Mutex
	metadata   map[string]terminalMetadata
	recovery   *RecoveryService
}

func NewTerminalService(ws *workspace.Workspace) *TerminalService {
	out := term.NewOutbox(outputKept)
	return &TerminalService{ws: ws, out: out, metadata: map[string]terminalMetadata{}, mgr: term.NewManager(func(c term.Chunk) {
		out.Add(c)
		if c.Done {
			time.AfterFunc(forgetAfter, func() { out.Forget(c.SessionID) })
		}
		if app := application.Get(); app != nil {
			app.Event.Emit(TerminalEvent, TerminalReady{SessionID: c.SessionID})
		}
	})}
}

// Output is a terminal's output after the entry numbered after (0 for all
// that is kept), in order, its end last.
func (s *TerminalService) Output(id string, after uint64) term.Batch {
	return s.out.Read(id, after)
}

func (s *TerminalService) ServiceShutdown() error {
	if s.recovery != nil {
		s.recovery.stop()
	}
	s.mgr.CloseAll()
	return nil
}

// OpenRequest says what to start; see launch.Request.
type OpenRequest = launch.Request

// Open starts a terminal.
func (s *TerminalService) Open(r OpenRequest) (term.Session, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	home, _ := os.UserHomeDir()
	r, err := s.spill(r)
	if err != nil {
		return term.Session{}, err
	}
	spec, err := launch.Terminal(r, os.Getenv("SHELL"), home)
	if err != nil {
		return term.Session{}, err
	}
	t, err := s.mgr.Open(spec)
	if err == nil {
		s.metadataMu.Lock()
		// Keep only recovery metadata, never prompts or shell commands.
		s.metadata[t.ID] = terminalMetadata{Kind: r.Kind, Dir: t.Dir, Resume: launch.Conversation(r), PID: t.PID}
		s.metadataMu.Unlock()
		if s.recovery != nil {
			s.recovery.wake()
		}
	}
	return t, err
}

func (s *TerminalService) spill(r OpenRequest) (OpenRequest, error) {
	var err error
	r, err = s.preparePermissions(r)
	if err != nil {
		return r, err
	}
	// A new opencode session gets its id here, also with prompts inline.
	r = launch.PickSession(r)
	if s.prompts == "" {
		return r, nil
	}
	return launch.Spill(r, s.prompts)
}

// Send types base64-encoded bytes into a terminal.
func (s *TerminalService) Send(id, data string) error {
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return errors.New("input was not base64")
	}
	return s.mgr.Send(id, raw)
}

// Paste puts text at an agent's prompt without Enter: a workspace pane by
// tmux's paste, a tab by bracketed paste, so the agent takes it as typed.
func (s *TerminalService) Paste(pane, tab, text string) error {
	switch {
	case pane != "":
		panes, err := s.ws.Panes()
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(panes, func(p workspace.Pane) bool { return p.ID == pane }) {
			return errors.New("That agent's pane is gone")
		}
		if err := s.ws.Paste(pane, text); err != nil {
			return err
		}
		s.ws.Select(pane)
		return nil
	case tab != "":
		if !slices.ContainsFunc(s.mgr.List(), func(t term.Session) bool { return t.ID == tab }) {
			return errors.New("That agent's pane is gone")
		}
		return s.mgr.Send(tab, []byte("\x1b[200~"+text+"\x1b[201~"))
	}
	return errors.New("Focus a pane running an agent")
}

func (s *TerminalService) Resize(id string, cols, rows int) error {
	return s.mgr.Resize(id, cols, rows)
}
func (s *TerminalService) Close(id string) {
	s.mgr.Close(id)
	if s.recovery != nil {
		s.recovery.forgetTab(id)
		s.recovery.wake()
	}
}

// Busy is what runs in a terminal, "" when it waits at a shell prompt or
// has ended: closing it would hang up on that.
func (s *TerminalService) Busy(id string) (string, error) { return s.mgr.Busy(id) }
func (s *TerminalService) List() []term.Session           { return s.mgr.List() }
