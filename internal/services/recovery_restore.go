package services

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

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
	panes, server, err := s.t.ws.RecoveryPanes()
	if err != nil {
		return result, err
	}
	if latest != "" {
		items := s.pendingItems(panes, server)
		i := slices.IndexFunc(items, func(it RecoveryItem) bool { return it.ID == latest })
		if i < 0 {
			return result, errors.New("that recovery item is gone; refresh before retrying")
		}
		if it := items[i]; it.ContinueLatest == "" {
			return result, fmt.Errorf("this item cannot continue the latest conversation: %s", it.Status)
		}
	}
	// Save the exact recovery intent before any new process is launched.
	if err := s.forceSaveLocked(s.snap); err != nil {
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
			if matchesRecoveryPane(e, p, server) {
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
				if err == nil && pane != "" {
					// A new process cannot inherit the old boot's agent PID.
					s.snap.Entries[i].AgentPID = 0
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
		if saveErr := s.forceSaveLocked(s.snap); saveErr != nil {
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
	err = s.forceSaveLocked(s.snap)
	result.State = s.stateLocked()
	if workspaceUsed || len(result.Tabs) > 0 {
		return result, nil
	}
	return result, err
}
