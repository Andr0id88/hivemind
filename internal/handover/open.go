package handover

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/pairs"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// Action is how a handover partner is booked in the pairs book.
const Action = "handover"

// Place says where the partner opens and where its bookkeeping lives.
type Place struct {
	WS         *workspace.Workspace
	Pane       string // the caller's pane, "%N"
	Opens      string // pair.opens: right, down or window
	LoginShell string // "" for $SHELL
	Prompts    string // where a long brief spills
	PairsBook  string
}

// Open starts the partner beside the caller, briefed, with the handover
// directory writable, and books it as a partner so Hand back works.
func Open(p Place, r Request, h Handover) (string, error) {
	brief, err := os.ReadFile(filepath.Join(h.Dir, "brief.md"))
	if err != nil {
		return "", err
	}
	loginShell := p.LoginShell
	if loginShell == "" {
		loginShell = os.Getenv("SHELL")
	}
	home, _ := os.UserHomeDir()
	lr, err := launch.Spill(launch.Request{Kind: r.To, Dir: r.Dir, Prompt: string(brief), Model: r.Model, AddDirs: []string{h.Dir}}, p.Prompts)
	if err != nil {
		return "", err
	}
	spec, err := launch.WithTerm(lr, loginShell, home, p.WS.DefaultTerminal())
	if err != nil {
		return "", err
	}
	where, target := workspace.Right, p.Pane
	switch p.Opens {
	case string(workspace.Down):
		where = workspace.Down
	case string(workspace.Window):
		where, target = workspace.Window, ""
	}
	pane, err := p.WS.RunID(workspace.Place{Where: where, Target: target, Dir: spec.Dir, Name: r.To, Command: shell.Join(spec.Argv)})
	if err != nil {
		return "", err
	}
	return pane, pairs.Open(p.PairsBook).Add(pairs.Pair{Action: Action, From: r.From, Dir: r.Dir,
		Origin: pairs.Place{Kind: "pane", ID: p.Pane}, Partner: r.To, PartnerPane: pane,
		Started: time.Now(), Server: p.WS.ServerID(), Brief: pairs.BriefHead(string(brief))})
}

// PaneAlive asks tmux whether pane is there. A tmux that does not answer is
// unknown, never a closed pane.
func PaneAlive(ws *workspace.Workspace, pane string) Alive {
	return func() (bool, error) {
		if !ws.Running() {
			return false, errors.New("the workspace's tmux does not answer")
		}
		panes, err := ws.Panes()
		if err != nil {
			return false, err
		}
		for _, x := range panes {
			if x.ID == pane {
				return true, nil
			}
		}
		return false, nil
	}
}
