package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/workspace"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// RecoveryService serializes capture and recovery. A startup decision gates
// capture: opening the app must never overwrite the workspace it is offering.
type RecoveryService struct {
	mu         sync.Mutex
	path       string
	t          *TerminalService
	hub        *overview.Hub
	snap       recovery.Snapshot
	revision   string
	problem    string
	captureErr error
	invalid    bool
	decided    bool
	signal     chan struct{}
	cancel     context.CancelFunc
	done       chan struct{}
	stopped    chan struct{}
	// Current process tab IDs are not durable identities.
	tabs map[string]string
}

type RecoveryItem struct {
	recovery.Entry
	Status    string `json:"status"`
	Available bool   `json:"available"`
	// ContinueLatest, when set, is the label of the action offered for an
	// agent whose conversation id is not known for certain: starting it on
	// its own latest conversation in the folder (launch.Continue). Only
	// RecoveryService.ContinueLatest runs it, as the user's explicit choice:
	// the item is never selected, and Resume never runs it.
	ContinueLatest string `json:"continueLatest,omitempty"`
}
type RecoveryState struct {
	Revision string         `json:"revision"`
	Saved    time.Time      `json:"saved"`
	UI       recovery.UI    `json:"ui"`
	Items    []RecoveryItem `json:"items"`
	Problem  string         `json:"problem"`
	Decided  bool           `json:"decided"`
	Invalid  bool           `json:"invalid"`
}
type RecoveredTab struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Dir      string `json:"dir"`
	Kind     string `json:"kind"`
	SavedTab string `json:"savedTab"`
}
type RecoveryResult struct {
	State RecoveryState  `json:"state"`
	Tabs  []RecoveredTab `json:"tabs"`
	UI    recovery.UI    `json:"ui"`
}

func recoveryID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

func newRecoveryService(path string, t *TerminalService, hub *overview.Hub) *RecoveryService {
	snap, rev, err := recovery.Read(path)
	s := &RecoveryService{path: path, t: t, hub: hub, snap: snap, revision: rev, signal: make(chan struct{}, 1), tabs: map[string]string{}}
	if err != nil {
		s.problem = err.Error()
		s.invalid = true
		s.snap = recovery.Snapshot{Version: recovery.Version, Entries: []recovery.Entry{}}
	}
	for i := range s.snap.Entries {
		s.snap.Entries[i].Pending = true
	}
	t.recovery = s
	return s
}

func (s *RecoveryService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, s.cancel = context.WithCancel(ctx)
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			case <-s.signal:
			}
			s.mu.Lock()
			if s.decided && !s.invalid {
				s.captureLocked()
			}
			s.mu.Unlock()
		}
	}()
	return nil
}

func (s *RecoveryService) wake() {
	select {
	case s.signal <- struct{}{}:
	default:
	}
}

func (s *RecoveryService) stop() {
	s.mu.Lock()
	if s.stopped != nil {
		stopped := s.stopped
		s.mu.Unlock()
		<-stopped
		return
	}
	// TerminalService may concurrently be waiting to close all PTYs.
	s.stopped = make(chan struct{})
	defer close(s.stopped)
	cancel, done := s.cancel, s.done
	s.cancel = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.decided && !s.invalid {
		s.captureLocked()
	}
}

func (s *RecoveryService) ServiceShutdown() error { s.stop(); return nil }

func (s *RecoveryService) saveLocked(next recovery.Snapshot) error {
	next.Saved = s.snap.Saved
	if reflect.DeepEqual(next, s.snap) && s.revision != "" {
		return nil
	}
	return s.forceSaveLocked(next)
}

func (s *RecoveryService) forceSaveLocked(next recovery.Snapshot) error {
	next.Saved = time.Now().UTC()
	rev, err := recovery.Write(s.path, s.revision, next)
	s.revision = rev
	if err != nil {
		s.problem = err.Error()
		return err
	}
	s.snap = next
	s.problem = ""
	return nil
}

// The boot and server scope the pane number. The marker also covers a
// successful launch just before a crash, before its number was persisted.
func matchesRecoveryPane(e recovery.Entry, p workspace.Pane, server string) bool {
	return (e.Pane != "" && e.Server == server && p.ID == e.Pane) || (p.Recovery != "" && p.Recovery == e.ID)
}

func (s *RecoveryService) item(e recovery.Entry, panes []workspace.Pane, server string) RecoveryItem {
	it := RecoveryItem{Entry: e}
	for _, p := range panes {
		if matchesRecoveryPane(e, p, server) {
			if p.Dead {
				if p.Recovery == e.ID {
					break
				}
				it.Status = "Interrupted process · exited; see terminal output"
				return it
			}
			it.Status, it.Available = "Running in tmux · reattach", true
			return it
		}
	}
	st, err := os.Stat(e.Dir)
	if err != nil || !st.IsDir() {
		it.Status = "Repository folder unavailable · restore the folder and retry"
		return it
	}
	if e.Kind == "shell" {
		it.Status, it.Available = "New shell in saved folder · previous process cannot be restored", true
		return it
	}
	if !slices.Contains(agent.IDs, e.Kind) || len(launch.Resume(e.Kind, "x", "").Argv) == 0 {
		it.Status = "Interrupted process · cannot be restored"
		return it
	}
	if e.Conversation != "" && len(launch.Resume(e.Kind, e.Conversation, "").Argv) == 0 {
		it.Status = "Invalid conversation ID · cannot resume"
		return it
	}
	if e.Conversation == "" && len(launch.Continue(e.Kind, "").Argv) == 0 {
		it.Status = "Interrupted agent · no saved conversation ID"
		return it
	}
	if _, err := agent.LookPath(agent.Binary(e.Kind)); err != nil {
		it.Status = "Agent unavailable · install or restore it on PATH, then retry"
		return it
	}
	if e.Conversation == "" {
		a, _ := agent.Lookup(e.Kind)
		it.Status = "Conversation ID not known for certain · Hivemind does not guess it"
		it.ContinueLatest = "Continue the latest " + a.Short + " conversation in this folder"
		return it
	}
	if s.hub != nil {
		file := s.hub.Store.SessionFile(e.Kind, e.Conversation)
		if e.Kind == "opencode" {
			// --session also creates a session. Only offer Resume if
			// the saved ID still exists, even before the first scan.
			if file == "" {
				file = agent.SessionPath(opencode.Path(agent.OpencodeDataDir()), e.Conversation)
			}
			if _, err := opencode.ReadSession(file); err != nil {
				switch {
				case errors.Is(err, os.ErrNotExist):
					it.Status = "Saved OpenCode conversation unavailable · restore it and retry"
				case errors.Is(err, agent.ErrRetry):
					it.Status = "OpenCode is writing the database · retry shortly"
				case errors.Is(err, opencode.ErrNoSchema):
					it.Status = "Incompatible database · an OpenCode 2 database is required"
				default:
					it.Status = "Could not read the OpenCode database · check file permissions and database integrity"
				}
				return it
			}
		} else if file != "" {
			if _, err := agent.StatFile(file); err != nil {
				it.Status = "Saved conversation file unavailable · restore it and retry"
				return it
			}
		}
	}
	it.Status, it.Available = "Saved conversation · resume in a new process", true
	return it
}

func (s *RecoveryService) stateLocked() RecoveryState {
	state := RecoveryState{Revision: s.revision, Saved: s.snap.Saved, UI: s.snap.UI, Items: []RecoveryItem{}, Problem: s.problem, Decided: s.decided, Invalid: s.invalid}
	if s.captureErr != nil {
		state.Problem = s.captureErr.Error()
	}
	// The capture worker already checks running processes. An idle status
	// poll only needs a new pane listing to classify pending items.
	if s.decided && !slices.ContainsFunc(s.snap.Entries, func(e recovery.Entry) bool { return e.Pending }) {
		return state
	}
	panes, server, err := s.t.ws.RecoveryPanes()
	if err != nil {
		state.Problem = err.Error()
		for _, e := range s.snap.Entries {
			if e.Pending {
				state.Items = append(state.Items, RecoveryItem{Entry: e, Status: "Could not verify running terminals · refresh to retry"})
			}
		}
		return state
	}
	state.Items = append(state.Items, s.pendingItems(panes, server)...)
	return state
}

// pendingItems are the items of the pending entries. Continuing the latest
// conversation is offered once per agent and folder: two items there would
// open the same conversation in two processes. The first item keeps the
// offer; the others say where it is.
//
// An item already continued on that conversation (ContinuedLatest) holds it
// while it is not itself offering the choice again (it runs, or its
// process exited in a way the user must look at): then no item in its
// folder offers it, and each says which item continued it.
func (s *RecoveryService) pendingItems(panes []workspace.Pane, server string) []RecoveryItem {
	key := func(e recovery.Entry) string { return e.Kind + "\x00" + filepath.Clean(e.Dir) }
	name := func(title string) string {
		if title != "" {
			return strconv.Quote(title)
		}
		return "another item"
	}
	var items []RecoveryItem
	pending := map[string]RecoveryItem{}
	continued := map[string]string{} // key -> the title of the item that continued it
	for _, e := range s.snap.Entries {
		if !e.Pending && !e.ContinuedLatest {
			continue
		}
		it := s.item(e, panes, server)
		if e.ContinuedLatest && (!e.Pending || it.ContinueLatest == "") {
			if _, ok := continued[key(e)]; !ok {
				continued[key(e)] = e.Title
			}
		}
		if e.Pending {
			pending[e.ID] = it
		}
	}
	offered := map[string]RecoveryItem{}
	for _, e := range s.snap.Entries {
		it, ok := pending[e.ID]
		if !ok || !e.Pending {
			continue
		}
		if it.ContinueLatest != "" {
			a, _ := agent.Lookup(e.Kind)
			if title, ok := continued[key(e)]; ok {
				it.Status = "Conversation ID not known for certain · the latest " + a.Short + " conversation in this folder was already continued on " + name(title)
				it.ContinueLatest = ""
			} else if first, ok := offered[key(e)]; ok {
				it.Status = "Conversation ID not known for certain · continuing the latest " + a.Short + " conversation in this folder is already offered on " + name(first.Title)
				it.ContinueLatest = ""
			} else {
				offered[key(e)] = it
			}
		}
		items = append(items, it)
	}
	return items
}

func (s *RecoveryService) State() RecoveryState {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Migration: offer an existing tmux workspace even before the first snapshot.
	if s.revision == "" && !s.invalid && !s.decided {
		s.captureLocked()
		for i := range s.snap.Entries {
			s.snap.Entries[i].Pending = true
		}
	}
	return s.stateLocked()
}

func (s *RecoveryService) checkLocked(revision string) error {
	if revision != s.revision {
		return errors.New("workspace recovery changed; refresh before retrying")
	}
	_, disk, err := recovery.Read(s.path)
	if disk != s.revision {
		return errors.New("workspace changed in another window; reopen the app to reload recovery")
	}
	if !s.invalid && err != nil {
		return err
	}
	return nil
}

// Remember only accepts UI selection. Launch metadata always comes from the
// backend, not from browser storage or caller-supplied commands.
func (s *RecoveryService) Remember(ui recovery.UI) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.decided || s.invalid {
		return nil
	}
	if len(ui.Tabs) > 512 || len(ui.Project) > 4096 || len(ui.Active) > 160 {
		return errors.New("invalid workspace selection")
	}
	next := s.snap
	// Runtime term-N values restart at one. Persist stable recovery keys so a
	// fresh tab cannot collide with an unselected tab from the previous app.
	key := func(id string) string {
		if id == "" || id == "workspace" {
			return id
		}
		if s.tabs[id] == "" {
			s.tabs[id] = recoveryID()
		}
		return "tab/" + s.tabs[id]
	}
	ui.Active = key(ui.Active)
	ui.Tabs = slices.Clone(ui.Tabs)
	for i, id := range ui.Tabs {
		ui.Tabs[i] = key(id)
	}
	next.UI = ui
	return s.saveLocked(next)
}

// Fresh defers every saved session. It neither closes nor sends input to any
// process. Corrupt snapshots are preserved for inspection before opting out.
func (s *RecoveryService) Fresh(revision string) (RecoveryState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	release, leaseErr := recovery.Lease(s.path)
	if leaseErr != nil {
		return s.stateLocked(), leaseErr
	}
	defer release()
	if err := s.checkLocked(revision); err != nil {
		return s.stateLocked(), err
	}
	if s.invalid {
		if err := recovery.PreserveInvalid(s.path, s.revision); err != nil {
			return s.stateLocked(), err
		}
		s.revision, s.problem, s.invalid = "", "", false
	}
	next := s.snap
	next.UI = recovery.UI{}
	if err := s.saveLocked(next); err != nil {
		return s.stateLocked(), err
	}
	s.decided = true
	return s.stateLocked(), nil
}

func (s *RecoveryService) Remove(id, revision string) (RecoveryState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	release, leaseErr := recovery.Lease(s.path)
	if leaseErr != nil {
		return s.stateLocked(), leaseErr
	}
	defer release()
	if err := s.checkLocked(revision); err != nil {
		return s.stateLocked(), err
	}
	next := s.snap
	next.Entries = slices.DeleteFunc(slices.Clone(s.snap.Entries), func(e recovery.Entry) bool { return e.ID == id && e.Pending })
	if err := s.saveLocked(next); err != nil {
		return s.stateLocked(), err
	}
	return s.stateLocked(), nil
}

func (s *RecoveryService) forgetTab(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entryID := s.tabs[id]
	delete(s.tabs, id)
	next := s.snap
	next.Entries = slices.DeleteFunc(slices.Clone(s.snap.Entries), func(e recovery.Entry) bool { return e.Tab == id && e.ID == entryID })
	if s.decided && !s.invalid {
		_ = s.saveLocked(next)
	}
}

// Current reconnects a refreshed frontend to PTYs this backend already owns.
// It never opens or restarts a process and never exposes launch arguments.
func (s *RecoveryService) Current() RecoveryResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.t.wsTab.mu.Lock()
	attach := s.t.wsTab.id
	s.t.wsTab.mu.Unlock()
	s.t.metadataMu.Lock()
	defer s.t.metadataMu.Unlock()
	result := RecoveryResult{UI: s.snap.UI, Tabs: []RecoveredTab{}}
	for _, t := range s.t.mgr.List() {
		kind := s.t.metadata[t.ID].Kind
		if s.tabs[t.ID] == "" {
			s.tabs[t.ID] = recoveryID()
		}
		saved := "tab/" + s.tabs[t.ID]
		if t.ID == attach {
			kind = "workspace"
			saved = "workspace"
		}
		result.Tabs = append(result.Tabs, RecoveredTab{ID: t.ID, Title: t.Title, Dir: t.Dir, Kind: kind, SavedTab: saved})
	}
	return result
}
