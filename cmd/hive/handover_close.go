package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/handover"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// paneCloser is what settling a finished handover's pane needs from the
// outside world: the partner's conversation, a check that the partner still
// runs on its pane (with the command tmux shows there), and the close.
type paneCloser struct {
	find   func() (string, error)
	onPane func() (string, bool)
	kill   func(paneCommand string) error
}

// settlePane records the partner's conversation and closes its pane when the
// handover is finished and the conversation can be resumed. Anything less
// leaves the pane open and says why in r.PaneNote.
// recorded is a conversation partner.json already holds (a re-wait): the pane
// is closed only while it still runs that same conversation.
func settlePane(r *handover.Result, dir string, keep bool, recorded string, pc paneCloser) {
	if r.Status == handover.Done {
		if id, err := pc.find(); err == nil && id != "" {
			if recorded != "" && id != recorded {
				r.PaneNote = "the pane runs a different conversation than this handover's partner; left open"
				return
			}
			resume := launch.Resume(r.Agent, id, dir)
			if len(resume.Argv) == 0 {
				r.PaneNote = "invalid conversation ID for resume; left open"
				return
			}
			r.Conversation = id
			r.Resume = shell.Join(resume.Argv)
		}
	}
	d := handover.DecideClose(r.Status, keep, r.Conversation)
	if !d.Close {
		r.PaneNote = d.Reason
		return
	}
	cmd, ok := pc.onPane()
	if !ok {
		r.PaneNote = "the pane no longer runs " + r.Agent + "; left open"
		return
	}
	if err := pc.kill(cmd); err != nil {
		r.PaneNote = "could not close the pane: " + err.Error()
		return
	}
	r.PaneClosed = true
}

// newPaneCloser is replaced in tests that drive the whole command.
var newPaneCloser = realPaneCloser

// realPaneCloser reads processes, panes and the session index (read-only).
func realPaneCloser(c *call, ws *workspace.Workspace, agentID, pane, dir string, since time.Time) paneCloser {
	candidates := func() []live.Candidate {
		h, err := overview.OpenReadOnly(c.paths)
		if err != nil {
			return nil
		}
		defer h.Close()
		rows, err := h.Store.SessionsInProject(agentID, dir, 50)
		if err != nil {
			return nil
		}
		out := make([]live.Candidate, 0, len(rows))
		for _, s := range rows {
			out = append(out, live.Candidate{Agent: s.Agent, ID: s.ID, Project: s.Project, Last: s.LastPrompt})
		}
		return out
	}
	return paneCloser{
		find: func() (string, error) {
			return handover.FindConversation(ws, pane, agentID, dir, since, candidates, 15*time.Second)
		},
		onPane: func() (string, bool) { return handover.PartnerOnPane(ws, pane, agentID, since) },
		kill:   func(cmd string) error { return ws.KillPane(pane, cmd) },
	}
}

// rememberConversation adds the partner's conversation to partner.json, so a
// closed pane's conversation can still be found from the handover folder.
func rememberConversation(dir string, pf partnerFile, conversation string) error {
	if conversation == "" {
		return nil
	}
	pf.Conversation = conversation
	b, err := json.Marshal(pf)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "partner.json"), b, 0o600)
}
