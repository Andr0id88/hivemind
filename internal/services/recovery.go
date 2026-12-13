package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/workspace"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// RecoveryService serializes capture and recovery. A startup decision gates
// capture: opening the app must never overwrite the workspace it is offering.
type RecoveryService struct {
	mu       sync.Mutex
	path     string
	t        *TerminalService
	hub      *overview.Hub
	snap     recovery.Snapshot
	revision string
	problem  string
	invalid  bool
	decided  bool
	signal   chan struct{}
	cancel   context.CancelFunc
	done     chan struct{}
	stopped  bool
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
	if s.stopped {
		s.mu.Unlock()
		return
	}
	s.stopped = true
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

// observations uses the existing conservative session matcher. Ambiguous
// processes are left without an ID; recovery never guesses the newest chat.
func (s *RecoveryService) observations() map[string]live.Proc {
	var rows []store.SessionInfo
	if s.hub != nil {
		rows, _ = s.hub.Store.Sessions("", 1000)
	}
	return matchSessions(live.Scan(), rows)
}

// matchedByFolder reports whether recovery may take an agent's conversation
// id from live.Match's single-session-in-the-folder match. Not for
// Antigravity: its id is stored only when certain, from
// a source tied to the process itself. That source is live.Proc.Session,
// which live.Scan fills for agy from the presence lock that process holds
// and which is kept as it is (live.Match never matches agy by folder
// either). Without it, recovery offers ContinueLatest. opencode is matched
// by folder like the others, as a fallback: a terminal Hivemind starts names
// its session on the command line (opencode --session), which live.Scan
// reads, and a resumed one does too.
func matchedByFolder(agentID string) bool { return agentID != "gemini" }

// matchSessions is procs by terminal, each with the conversation id read from
// the process or, where allowed, matched to one stored session.
func matchSessions(procs []live.Proc, rows []store.SessionInfo) map[string]live.Proc {
	var candidates []live.Candidate
	for _, r := range rows {
		if matchedByFolder(r.Agent) {
			candidates = append(candidates, live.Candidate{Agent: r.Agent, ID: r.ID, Project: r.Project, Last: r.LastPrompt})
		}
	}
	matched := live.Match(procs, nil, candidates)
	for key, v := range matched {
		for i := range procs {
			if procs[i].PID == v.PID {
				_, procs[i].Session, _ = strings.Cut(key, "/")
			}
		}
	}
	byTTY := map[string]live.Proc{}
	for _, p := range procs {
		if p.TTY != "" {
			byTTY[p.TTY] = p
		}
	}
	return byTTY
}

func (s *RecoveryService) captureLocked() {
	panes, err := s.t.ws.Panes()
	if err != nil {
		s.problem = err.Error()
		return
	}
	server := s.t.ws.RecoveryServerID()
	byTTY := s.observations()
	next := s.snap
	next.Entries = []recovery.Entry{}
	// Unselected/unavailable items are never erased by a successful partial save.
	for _, e := range s.snap.Entries {
		if e.Pending {
			next.Entries = append(next.Entries, e)
		}
	}
	s.t.metadataMu.Lock()
	metadata := make(map[string]terminalMetadata, len(s.t.metadata))
	for k, v := range s.t.metadata {
		metadata[k] = v
	}
	s.t.metadataMu.Unlock()
	for _, p := range panes {
		var old recovery.Entry
		for _, e := range s.snap.Entries {
			if (e.Server == server && e.Pane == p.ID) || (p.Recovery != "" && p.Recovery == e.ID) {
				old = e
				break
			}
		}
		if old.Pending {
			continue
		}
		e := old
		if e.ID == "" {
			e.ID = recoveryID()
		}
		if e.Group == "" {
			e.Group = fmt.Sprintf("%s/%d", server, p.Window)
			e.SourcePane = p.ID
		}
		partial := slices.ContainsFunc(s.snap.Entries, func(peer recovery.Entry) bool { return peer.Pending && peer.Group == e.Group })
		if !partial {
			e.SourcePane, e.SourceLayout, e.Group = p.ID, p.Layout, fmt.Sprintf("%s/%d", server, p.Window)
		}
		e.Pane, e.Server, e.Window, e.Index, e.Layout = p.ID, server, p.Window, p.Index, p.Layout
		e.Title, e.Dir, e.Active, e.WindowActive = p.WindowName, p.Dir, p.Active, p.WindowActive
		if e.Dir == "" {
			e.Dir = old.Dir
		}
		e.Kind, e.Conversation = "interrupted", ""
		if slices.Contains([]string{"sh", "bash", "zsh", "fish", "dash", "ksh"}, p.Command) {
			e.Kind = "shell"
		}
		if pr, ok := byTTY[p.TTY]; ok {
			e.Kind, e.Conversation, e.AgentPID = pr.Agent, pr.Session, pr.PID
			if e.Conversation == "" && old.Kind == pr.Agent && old.AgentPID == pr.PID {
				e.Conversation = old.Conversation
			}
		}
		if r, ok := metadata["pane:"+server+":"+p.ID]; ok && r.PID == p.PID && (e.Kind == r.Kind || e.Kind == "interrupted") && e.Conversation == "" {
			e.Kind, e.Conversation = r.Kind, r.Resume
		}
		// A recovery launch has a known ID before /proc observes its agent.
		if p.Recovery == old.ID && old.Conversation != "" && e.Conversation == "" && (e.Kind == old.Kind || p.Dead || (old.AgentPID == 0 && e.Kind == "interrupted")) {
			e.Kind, e.Conversation = old.Kind, old.Conversation
		}
		// A pane continued on the agent's latest conversation keeps its kind
		// and still no id: the next recovery offers the same explicit choice.
		// Until the agent has started, its login shell is the pane's command
		// (a slow machine): that is the launch under way, not a shell.
		if p.Recovery == old.ID && old.Conversation == "" && len(launch.Continue(old.Kind, "").Argv) > 0 &&
			(e.Kind == "interrupted" || (e.Kind == "shell" && old.ContinuedLatest)) {
			e.Kind = old.Kind
		}
		e.Pending, e.Problem = p.Dead, ""
		if p.Dead {
			e.Problem = "The restored process exited. Its terminal contains the error; remove this item when resolved."
		}
		next.Entries = append(next.Entries, e)
	}
	s.t.wsTab.mu.Lock()
	attach := s.t.wsTab.id
	s.t.wsTab.mu.Unlock()

	for _, t := range s.t.mgr.List() {
		if t.ID == attach {
			continue
		}
		id := s.tabs[t.ID]
		if id == "" {
			id = recoveryID()
			s.tabs[t.ID] = id
		}
		if slices.ContainsFunc(next.Entries, func(e recovery.Entry) bool { return e.ID == id }) {
			continue
		}
		e := recovery.Entry{ID: id, Tab: t.ID, Title: t.Title, Dir: t.Dir, Kind: "interrupted"}
		// A tab continued on its agent's latest conversation keeps saying so.
		e.ContinuedLatest = slices.ContainsFunc(s.snap.Entries, func(old recovery.Entry) bool { return old.ID == id && old.ContinuedLatest })
		if r, ok := metadata[t.ID]; ok {
			e.Kind, e.Conversation = r.Kind, r.Resume
		}
		tty, _ := os.Readlink(fmt.Sprintf("/proc/%d/fd/0", t.PID))
		if pr, ok := byTTY[tty]; ok {
			e.Kind, e.AgentPID = pr.Agent, pr.PID
			if pr.Session != "" {
				e.Conversation = pr.Session
			}
			if pr.Cwd != "" {
				e.Dir = pr.Cwd
			}
		}
		if e.Conversation == "" {
			for _, old := range s.snap.Entries {
				if old.ID == e.ID && old.Kind == e.Kind && old.AgentPID != 0 && old.AgentPID == e.AgentPID {
					e.Conversation = old.Conversation
					break
				}
			}
		}
		next.Entries = append(next.Entries, e)
	}
	// An agent which fails to launch remains recoverable even when its PTY
	// disappears before the next observation. Closing a tab explicitly forgets it.
	for _, old := range s.snap.Entries {
		if old.Tab != "" && !old.Pending && s.tabs[old.Tab] == old.ID && !slices.ContainsFunc(next.Entries, func(e recovery.Entry) bool { return e.ID == old.ID }) {
			old.Pending = true
			old.Problem = "The terminal process exited. Retry the saved conversation or remove it."
			next.Entries = append(next.Entries, old)
		}
	}

	// Stable order prevents a hash change on every process scan.
	slices.SortStableFunc(next.Entries, func(a, b recovery.Entry) int { return strings.Compare(a.ID, b.ID) })
	_ = s.saveLocked(next)
}

func (s *RecoveryService) item(e recovery.Entry, panes []workspace.Pane, server string) RecoveryItem {
	it := RecoveryItem{Entry: e}
	for _, p := range panes {
		if (e.Pane != "" && e.Server == server && p.ID == e.Pane) || (p.Recovery != "" && p.Recovery == e.ID) {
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
	panes, err := s.t.ws.Panes()
	server := s.t.ws.RecoveryServerID()
	state := RecoveryState{Revision: s.revision, Saved: s.snap.Saved, UI: s.snap.UI, Items: []RecoveryItem{}, Problem: s.problem, Decided: s.decided, Invalid: s.invalid}
	if err != nil {
		state.Problem = err.Error()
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
	s.decided = true
	next := s.snap
	next.UI = recovery.UI{}
	if err := s.saveLocked(next); err != nil {
		return s.stateLocked(), err
	}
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

func (s *RecoveryService) Resume(ids []string, revision string) (RecoveryResult, error) {
	return s.restore(ids, "", revision)
}

// ContinueLatest restores one item whose conversation id is not known for
// certain by starting its agent on the agent's own latest conversation in
// the saved folder: the action the user picked for that item (see
// RecoveryItem.ContinueLatest). It refuses any other item.
func (s *RecoveryService) ContinueLatest(id, revision string) (RecoveryResult, error) {
	return s.restore([]string{id}, id, revision)
}

// restore resumes ids; latest, when set, is the one item to continue on its
// agent's latest conversation instead.
func (s *RecoveryService) restore(ids []string, latest, revision string) (RecoveryResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	release, leaseErr := recovery.Lease(s.path)
	if leaseErr != nil {
		return RecoveryResult{}, leaseErr
	}
	defer release()
	result := RecoveryResult{UI: s.snap.UI, Tabs: []RecoveredTab{}}
	if err := s.checkLocked(revision); err != nil {
		return result, err
	}
	if s.invalid {
		return result, errors.New("invalid snapshot; choose Start fresh to preserve it and continue")
	}
	if latest != "" {
		panes, err := s.t.ws.Panes()
		if err != nil {
			return result, err
		}
		items := s.pendingItems(panes, s.t.ws.RecoveryServerID())
		i := slices.IndexFunc(items, func(it RecoveryItem) bool { return it.ID == latest })
		if i < 0 {
			return result, errors.New("that recovery item is gone; refresh before retrying")
		}
		if it := items[i]; it.ContinueLatest == "" {
			return result, fmt.Errorf("this item cannot continue the latest conversation: %s", it.Status)
		}
	}
	// Save the exact recovery intent before any new process is launched.
	if _, err := s.forceSaveLocked(s.snap); err != nil {
		return result, err
	}
	slices.SortStableFunc(s.snap.Entries, func(a, b recovery.Entry) int {
		if a.Pane != "" && b.Pane == "" {
			return -1
		}
		if a.Pane == "" && b.Pane != "" {
			return 1
		}
		if a.Pane != "" && b.Pane != "" {
			if a.Window != b.Window {
				return a.Window - b.Window
			}
			return a.Index - b.Index
		}
		return 0
	})
	selected := map[string]bool{}
	for _, id := range ids {
		selected[id] = true
	}
	s.decided = true
	panes, err := s.t.ws.Panes()
	if err != nil {
		return result, err
	}
	server := s.t.ws.RecoveryServerID()
	mapping := map[string]map[string]string{}
	changedGroups := map[string]bool{}
	mapPane := func(group, old, id string) {
		if mapping[group] == nil {
			mapping[group] = map[string]string{}
		}
		mapping[group][old] = id
	}
	groups := map[string]string{}
	// Include previously recovered peers when retrying part of a window.
	for _, e := range s.snap.Entries {
		if !e.Pending && e.Pane != "" && e.Server == server {
			groups[e.Group] = e.Pane
			mapPane(e.Group, e.SourcePane, e.Pane)
		}
	}
	var active string
	workspaceUsed := false
	for i := range s.snap.Entries {
		e := s.snap.Entries[i]
		if !e.Pending || !selected[e.ID] {
			continue
		}
		item := s.item(e, panes, server)
		cont := e.ID == latest && item.ContinueLatest != ""
		if !item.Available && !cont {
			s.snap.Entries[i].Problem = item.Status
			continue
		}
		var pane string
		dead := false
		for _, p := range panes {
			if (e.Pane != "" && e.Server == server && p.ID == e.Pane) || (p.Recovery != "" && p.Recovery == e.ID) {
				pane, dead = p.ID, p.Dead
				break
			}
		}
		if e.Pane != "" && (pane == "" || dead) {
			// Rebuild only from an allowlisted kind and a validated conversation ID.
			r := launch.Request{Kind: e.Kind, Dir: e.Dir, Resume: e.Conversation, Continue: cont}
			var specErr error
			spec, specErr := launch.WithTerm(r, os.Getenv("SHELL"), e.Dir, s.t.ws.DefaultTerminal())
			err = specErr
			if err == nil {
				p := workspace.Place{Where: workspace.Window, Dir: e.Dir, Name: e.Title, Command: shell.Join(spec.Argv), Recovery: e.ID}
				if target := groups[e.Group]; target != "" {
					p.Where, p.Target = workspace.Down, target
				}
				if dead {
					err = s.t.ws.RetryRestored(pane, e.ID, e.Dir, p.Command)
				} else {
					pane, err = s.t.ws.RestorePane(p)
				}
				if pane != "" {
					groups[e.Group] = pane
					changedGroups[e.Group] = true
					_ = s.t.ws.Tile(pane)
				}
			}
		} else if e.Pane == "" {
			var tab RecoveredTab
			t, openErr := s.t.Open(OpenRequest{Kind: e.Kind, Dir: e.Dir, Resume: e.Conversation, Continue: cont})
			err = openErr
			if err == nil {
				tab = RecoveredTab{ID: t.ID, Title: e.Title, Dir: t.Dir, Kind: e.Kind, SavedTab: "tab/" + e.ID}
				result.Tabs = append(result.Tabs, tab)
				s.tabs[t.ID] = e.ID
				s.snap.Entries[i].Tab = t.ID
			}
		}
		if err != nil {
			s.snap.Entries[i].Problem = err.Error()
			err = nil
			continue
		}
		if pane != "" {
			workspaceUsed = true
			groups[e.Group] = pane
			mapPane(e.Group, e.SourcePane, pane)
			s.snap.Entries[i].Pane, s.snap.Entries[i].Server = pane, s.t.ws.RecoveryServerID()
			if e.Active && e.WindowActive {
				active = pane
			}
		}
		s.snap.Entries[i].Pending = false
		s.snap.Entries[i].Problem = ""
		if cont {
			s.snap.Entries[i].ContinuedLatest = true
		}
		// Commit each success; tmux's recovery marker covers a crash before this save.
		next := s.snap
		next.Entries = slices.Clone(s.snap.Entries)
		next.Saved = time.Time{}
		if _, saveErr := s.forceSaveLocked(next); saveErr != nil {
			// Return the already opened terminals along with the visible save error.
			break
		}
	}
	// Apply an exact layout only when all of its panes were recovered. Partial
	// windows stay tiled and unavailable entries keep their original layout.
	for _, e := range s.snap.Entries {
		if e.Pending || e.Pane == "" || e.SourceLayout == "" || !changedGroups[e.Group] {
			continue
		}
		if layoutErr := s.t.ws.RestoreLayout(e.Pane, e.SourceLayout, mapping[e.Group]); layoutErr != nil {
			// Missing peers are expected in partial recovery; preserve layout metadata.
			continue
		}
	}
	for _, e := range s.snap.Entries {
		if !e.Pending && e.Pane != "" && e.Active && changedGroups[e.Group] {
			_ = s.t.ws.Select(e.Pane)
		}
	}
	if active != "" {
		_ = s.t.ws.Select(active)
	}
	if workspaceUsed {
		t, openErr := s.t.OpenWorkspace("")
		if openErr != nil {
			s.problem = openErr.Error()
			for i, e := range s.snap.Entries {
				if selected[e.ID] && !e.Pending && e.Pane != "" {
					s.snap.Entries[i].Pending = true
					s.snap.Entries[i].Problem = "Could not attach workspace: " + openErr.Error()
				}
			}
		} else {
			result.Tabs = append([]RecoveredTab{{ID: t.ID, Title: "Workspace", Dir: t.Dir, Kind: "workspace", SavedTab: "workspace"}}, result.Tabs...)
		}
	}
	_, err = s.forceSaveLocked(s.snap)
	result.State = s.stateLocked()
	if workspaceUsed || len(result.Tabs) > 0 {
		return result, nil
	}
	return result, err
}
func (s *RecoveryService) forceSaveLocked(next recovery.Snapshot) (string, error) {
	next.Saved = time.Now().UTC()
	rev, err := recovery.Write(s.path, s.revision, next)
	s.revision = rev
	if err != nil {
		s.problem = err.Error()
		return rev, err
	}
	s.snap = next
	return rev, nil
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
