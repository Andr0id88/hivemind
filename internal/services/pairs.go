package services

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/pairs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/takeover"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// PairService is the Agent menu: another agent about the session in the
// active pane, opened beside it and briefed, and its answer handed back.
type PairService struct {
	hub      *overview.Hub
	ws       *workspace.Workspace
	terms    *TerminalService
	takeover *TakeoverService
	book     *pairs.Book
	hive     string // the hive CLI, for the council
	shell    string // the login shell agents start through ("" for $SHELL)
	settings *settings.Store
}

// opens is the pair.opens setting: where a partner opens beside a pane.
func (s *PairService) opens() string {
	if s.settings == nil {
		return ""
	}
	return s.settings.String("pair.opens")
}

func NewPairService(hub *overview.Hub, ws *workspace.Workspace, terms *TerminalService) *PairService {
	hive := "hive"
	if exe, err := os.Executable(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), "hive"); fileExists(p) {
			hive = p
		}
	}
	return &PairService{hub: hub, ws: ws, terms: terms, takeover: NewTakeoverService(hub),
		book: pairs.Open(filepath.Join(hub.Paths.Data, "pairs.json")), hive: hive}
}

func fileExists(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }

// Here is the active pane, as the window knows it.
type Here struct {
	Agent   string `json:"agent"`
	Session string `json:"session"`
	Dir     string `json:"dir"`
	Pane    string `json:"pane"` // a workspace pane, "%N"
	Tab     string `json:"tab"`  // or a terminal tab
}

func (h Here) origin() pairs.Place {
	if h.Pane != "" {
		return pairs.Place{Kind: "pane", ID: h.Pane}
	}
	return pairs.Place{Kind: "tab", ID: h.Tab}
}

// beside is where a partner opens: as opens says (pair.opens) beside a
// workspace pane, right of it by default; a terminal tab gets a window.
func (h Here) beside(opens string) (where, target string) {
	switch {
	case h.Pane == "" || opens == string(workspace.Window):
		return string(workspace.Window), ""
	case opens == string(workspace.Down):
		return string(workspace.Down), h.Pane
	}
	return string(workspace.Right), h.Pane
}

// Open starts partner, briefed for action about the session here, beside it.
func (s *PairService) Open(action string, here Here, partner, model string) (string, error) {
	if !slices.Contains(agent.IDs, here.Agent) {
		return "", errors.New("Focus a pane running an agent")
	}
	if !slices.Contains(agent.IDs, partner) {
		return "", fmt.Errorf("unknown agent %q", partner)
	}
	sum, err := s.takeover.summary(here.Agent, here.Session, here.Dir)
	if err != nil && !(errors.Is(err, errNoPrompt) && action == takeover.Pair) {
		return "", err
	}
	if sum.Dir == "" {
		sum.Dir = here.Dir
	}
	if action == takeover.Review && exec.Command("git", "-C", sum.Dir, "rev-parse", "--is-inside-work-tree").Run() != nil {
		return "", errors.New("not a Git repository")
	}
	brief, err := sum.Brief(action, partner)
	if err != nil {
		return "", err
	}
	where, target := here.beside(s.opens())
	pane, err := s.terms.placeIDShell(OpenRequest{Kind: partner, Dir: sum.Dir, Prompt: brief, Model: model}, where, target, s.shell)
	if err != nil {
		return "", err
	}
	return pane, s.book.Add(pairs.Pair{Action: action, From: here.Agent, Session: sum.Session, Dir: sum.Dir,
		Origin: here.origin(), Partner: partner, PartnerPane: pane, Started: time.Now(), Server: s.ws.ServerID(), Brief: pairs.BriefHead(brief)})
}

// Council runs `hive council` on the session's last question in a pane
// beside it: every agent answers read-only, then one compares.
func (s *PairService) Council(here Here) (string, error) {
	if !slices.Contains(agent.IDs, here.Agent) {
		return "", errors.New("Focus a pane running an agent")
	}
	sum, err := s.takeover.summary(here.Agent, here.Session, here.Dir)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.hub.Paths.Data, "handoffs", "council")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	q := filepath.Join(dir, fmt.Sprintf("%s-%s.txt", safeName(sum.Session), time.Now().Format("20060102-150405")))
	if err := os.WriteFile(q, []byte(sum.Question()), 0o600); err != nil {
		return "", err
	}
	// sh -c whatever the user's shell is: the question is read from the file
	// into one argument, and the pane waits for Enter before it closes.
	script := shell.Join([]string{s.hive, "council", "--dir", sum.Dir, "--"}) + ` "$(cat ` + shell.Quote(q) + `)"; printf '\n(Enter closes this pane)'; read -r _`
	where, target := here.beside(s.opens())
	return s.ws.RunID(workspace.Place{Where: workspace.Where(where), Target: target, Dir: sum.Dir, Name: "council",
		Command: shell.Join([]string{"sh", "-c", script})})
}

// IsPartner is whether a pane is a partner the Agent menu opened (and so
// Hand back applies there).
func (s *PairService) IsPartner(pane string) bool {
	s.prune()
	_, ok := s.book.ByPartner(pane)
	return ok
}

// HandBack pastes the partner's last answer into the original agent's
// prompt, without Enter, and says where it went.
func (s *PairService) HandBack(partnerPane string) (pairs.Place, error) {
	s.prune()
	p, ok := s.book.ByPartner(partnerPane)
	if !ok {
		return pairs.Place{}, errors.New("not a partner pane")
	}
	last, err := s.partnerAnswer(p)
	if err != nil {
		return pairs.Place{}, err
	}
	pane, tab := "", ""
	if p.Origin.Kind == "pane" {
		pane = p.Origin.ID
	} else {
		tab = p.Origin.ID
	}
	if err := s.terms.Paste(pane, tab, last); err != nil {
		if strings.Contains(err.Error(), "gone") {
			return pairs.Place{}, errors.New("the original pane is gone")
		}
		return pairs.Place{}, err
	}
	return p.Origin, nil
}

// partnerAnswer is the partner's last message: its session from its pane,
// else (codex names none) the session in the directory since the pair
// started whose first prompt is the brief.
func (s *PairService) partnerAnswer(p pairs.Pair) (string, error) {
	session := ""
	if panes, err := s.terms.WorkspacePanes(); err == nil {
		for _, x := range panes {
			if x.ID == p.PartnerPane && x.Agent == p.Partner {
				session = x.Session
			}
		}
	}
	if session == "" {
		ss, _ := s.hub.Store.Sessions(p.Partner, 200)
		for _, x := range ss { // newest first
			if filepath.Clean(x.Project) != filepath.Clean(p.Dir) || x.LastPrompt.Before(p.Started) {
				continue
			}
			// The one that got this brief, when the pair knows how it began:
			// another of the same agent may be working in the directory too.
			if p.Brief != "" {
				ps, _ := s.hub.Store.SessionPrompts(p.Partner, x.ID)
				if len(ps) == 0 || !p.MatchesBrief(ps[0].Text) {
					continue
				}
			}
			session = x.ID
			break
		}
	}
	f := ""
	if session != "" {
		f = s.hub.Store.SessionFile(p.Partner, session)
	}
	if f == "" {
		return "", errors.New("the partner has not answered yet")
	}
	sum, err := readTakeover(p.Partner, f, p.Dir)
	if errors.Is(err, agent.ErrRetry) {
		return "", err // the partner is writing its conversation right now
	}
	if err != nil && readMustSucceed(p.Partner) {
		return "", unreadable(p.Partner, err)
	}
	if err != nil || sum.Last == "" {
		return "", errors.New("the partner has not answered yet")
	}
	return sum.Last, nil
}

func (s *PairService) paneAlive(id string) bool {
	panes, err := s.ws.Panes()
	if err != nil {
		return false
	}
	for _, x := range panes {
		if x.ID == id {
			return true
		}
	}
	return false
}

// prune drops pairs whose partner pane is gone, or that were made on
// another tmux server (after a reboot pane ids start at %0 again).
func (s *PairService) prune() {
	if !s.ws.Running() {
		return
	}
	server := s.ws.ServerID()
	s.book.Prune(func(p pairs.Pair) bool { return p.Server == server && s.paneAlive(p.PartnerPane) })
}
