package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/commands"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/search"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/worklist"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// SessionsService is the prompt search (Ctrl F) and the Sessions view.
type SessionsService struct {
	hub   *overview.Hub
	ws    *workspace.Workspace // the app's tmux; nil in tests
	marks *worklist.Marks      // favourites; nil: none

	mu      sync.Mutex
	index   *search.Index
	stamp   string                 // prompt count and newest prompt, to know when to rebuild
	steps   map[string]cachedSteps // timelines by transcript
	exports []*exportSnapshot      // oldest first, bounded to four

	// Publish live mappings independently of search, export and timeline work.
	// Never hold liveMu for discovery, process checks or terminal capture.
	liveMu        sync.RWMutex
	liveAt        time.Time
	liveMap       map[string]live.Live
	liveScan      sync.Mutex
	daemonMap     map[string]live.Live
	discovery     LiveDiscoveryStatus
	unlinked      map[string]UnlinkedTerminal
	terminalError error
}

func NewSessionsService(hub *overview.Hub) *SessionsService {
	return &SessionsService{hub: hub}
}

// Hit is one search result.
type Hit struct {
	Agent   string     `json:"agent"`
	Session string     `json:"session"`
	Project string     `json:"project"`
	Title   string     `json:"title"`
	At      time.Time  `json:"at"`
	Text    string     `json:"text"` // masked matching text
	Kind    string     `json:"kind"`
	Prompt  string     `json:"prompt,omitempty"`
	Live    *live.Live `json:"live,omitempty"`
}

// SessionRow is one session in the Sessions view.
type SessionRow struct {
	Agent   string     `json:"agent"`
	ID      string     `json:"id"`
	Project string     `json:"project"`
	Title   string     `json:"title"`
	First   time.Time  `json:"first"`
	Last    time.Time  `json:"last"`
	Prompts int        `json:"prompts"`
	Live    *live.Live `json:"live,omitempty"`
	Fav     bool       `json:"fav"`   // a favourite: always at the top
	Short   bool       `json:"short"` // short or automated: listed last, collapsed in the picker
}

// Detail is one session with every prompt, for the preview.
type Detail struct {
	SessionRow
	PromptList []PromptView `json:"promptList"`
	AnswerList []PromptView `json:"answerList"`
	Resume     string       `json:"resume"` // shell command that resumes it
}

type PromptView struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

const snippet = 300

func (s *SessionsService) ensureIndex() (*search.Index, error) {
	st, err := s.hub.Store.SearchStamp()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index != nil && st == s.stamp {
		return s.index, nil
	}
	rows, err := s.hub.Store.AllPrompts()
	if err != nil {
		return nil, err
	}
	titles, err := s.hub.Store.Titles()
	if err != nil {
		return nil, err
	}
	items := make([]search.Item, len(rows))
	// Sessions can only open conversations with a prompt. Keep their titles
	// here so an answer from a headless run cannot crowd out an openable hit.
	sessionTitles := make(map[string]string)
	for i, r := range rows {
		key := r.Agent + "/" + r.Session
		title, ok := sessionTitles[key]
		if !ok {
			title = commands.Mask(titles[key])
			sessionTitles[key] = title
		}
		items[i] = search.Item{Agent: r.Agent, Session: r.Session, Project: r.Project,
			Title: title, Text: commands.Mask(r.Text), At: r.At, Kind: "prompt"}
	}
	answers, err := s.hub.Store.AllAnswers()
	if err != nil {
		return nil, err
	}
	for _, r := range answers {
		title, ok := sessionTitles[r.Agent+"/"+r.Session]
		if !ok {
			continue
		}
		items = append(items, search.Item{Agent: r.Agent, Session: r.Session, Project: r.Project,
			Title: title, Text: commands.Mask(r.Text), At: r.At, Kind: "answer", Prompt: commands.Mask(r.Prompt)})
	}
	slices.SortStableFunc(items, func(a, b search.Item) int { return b.At.Compare(a.At) })
	s.index, s.stamp = search.New(items), st
	return s.index, nil
}

// lives is the running sessions, rescanned at most every few seconds.
func (s *SessionsService) lives() map[string]live.Live {
	s.liveScan.Lock()
	defer s.liveScan.Unlock()
	s.liveMu.RLock()
	if time.Since(s.liveAt) < 3*time.Second && s.liveMap != nil {
		m := s.liveMap
		s.liveMu.RUnlock()
		return m
	}
	s.liveMu.RUnlock()
	recent, _ := s.hub.Store.Sessions("", 200)
	var cands []live.Candidate
	for _, r := range recent {
		cands = append(cands, live.Candidate{Agent: r.Agent, ID: r.ID, Project: r.Project, Last: r.LastPrompt})
	}
	panes := live.Panes()
	workspaceTargets := map[string]live.Pane{}
	var terminalError error
	if s.ws != nil {
		var rows []workspace.Pane
		rows, terminalError = s.ws.PanesChecked()
		for _, p := range rows {
			if p.Dead {
				continue
			}
			pane := live.Pane{Session: s.ws.Session, Window: p.ID, ID: p.ID, Socket: s.ws.Socket}
			panes[p.TTY], workspaceTargets[p.TTY] = pane, pane
		}
	}
	procs := live.Scan()
	daemon, err := live.CodexDaemon(context.Background(), agent.ConfigHomes().Codex)
	m := matchLiveConversations(procs, panes, cands, daemon.Available || err != nil)
	terminals := unlinkedTerminals(procs, workspaceTargets, m)
	s.liveMu.Lock()
	s.mergeDaemon(m, daemon, err, time.Now())
	s.unlinked, s.terminalError = terminals, terminalError
	s.liveMap, s.liveAt = m, time.Now()
	s.liveMu.Unlock()
	return m
}

// LiveDiscoveryStatus makes a failed/limited Codex read visible alongside the
// independently discovered CLI sessions. ObservedAt is the last successful read.
type LiveDiscoveryStatus struct {
	Error      string    `json:"error"`
	ObservedAt time.Time `json:"observedAt"`
	Stale      bool      `json:"stale"`
	Limited    bool      `json:"limited"`
}

func (s *SessionsService) LiveDiscovery() LiveDiscoveryStatus {
	s.lives()
	s.liveMu.RLock()
	defer s.liveMu.RUnlock()
	return s.discovery
}

// mergeDaemon is called with liveMu held. Never mutate a map already returned to
// an observer, and never replace a directly identified terminal with a daemon.
func (s *SessionsService) mergeDaemon(m map[string]live.Live, snapshot live.DaemonSnapshot, err error, now time.Time) {
	if err != nil {
		s.discovery.Error, s.discovery.Stale = err.Error(), true
		s.discovery.Limited = s.discovery.Limited || snapshot.Available
	} else {
		s.daemonMap = snapshot.Sessions
		s.discovery = LiveDiscoveryStatus{ObservedAt: now, Limited: snapshot.Available}
	}
	for key, value := range s.daemonMap {
		if _, exists := m[key]; exists {
			continue
		}
		value.Stale = s.discovery.Stale
		m[key] = value
	}
}

func liveOf(m map[string]live.Live, agent, id string) *live.Live {
	if l, ok := m[agent+"/"+id]; ok {
		return &l
	}
	return nil
}

// Search runs a query over every prompt. agent "" means all agents.
func (s *SessionsService) Search(query, agent string, limit int) ([]Hit, error) {
	return s.SearchProject(query, agent, limit, "")
}

func (s *SessionsService) SearchProject(query, agent string, limit int, project string) ([]Hit, error) {
	return s.SearchContent(query, agent, limit, project, "prompts")
}

// SearchContent selects prompts, final answers, or both. Legacy methods retain
// prompt-only semantics for existing CLI callers.
func (s *SessionsService) SearchContent(query, agent string, limit int, project, content string) ([]Hit, error) {
	if content != "prompts" && content != "answers" && content != "both" {
		return nil, errors.New("choose prompts, answers or both")
	}
	ix, err := s.ensureIndex()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	lv := s.lives()
	var out []Hit
	for _, h := range ix.SearchWhere(query, limit, func(it search.Item) bool {
		return (agent == "" || it.Agent == agent) && projectMatch(it.Project, project) && (content == "both" || content == "answers" && it.Kind == "answer" || content == "prompts" && it.Kind == "prompt")
	}) {
		text := h.Item.Text
		if len(text) > snippet {
			text = strings.ToValidUTF8(text[:snippet], "") + "…"
		}
		out = append(out, Hit{Agent: h.Item.Agent, Session: h.Item.Session, Project: h.Item.Project,
			Title: h.Item.Title, At: h.Item.At, Text: text, Kind: h.Item.Kind, Prompt: h.Item.Prompt, Live: liveOf(lv, h.Item.Agent, h.Item.Session)})
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// List is the sessions, most recent first.
func (s *SessionsService) List(agent string, limit int) ([]SessionRow, error) {
	return s.ListProject(agent, limit, "")
}

func (s *SessionsService) ListProject(agent string, limit int, project string) ([]SessionRow, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.hub.Store.SessionsInProject(agent, project, limit)
	if err != nil {
		return nil, err
	}
	var favs []string
	if s.marks != nil {
		favs = s.marks.Favs(worklist.SessionFavs)
	}
	lv := s.lives()
	out := []SessionRow{}
	for _, e := range worklist.Arrange(rows, favs, s.sessionOf, listedScope(agent, project)) {
		r := row(e.SessionInfo, lv)
		r.Fav, r.Short = e.Fav, e.Short
		out = append(out, r)
	}
	return out, nil
}

// sessionOf is a favourite the listing's limit left out.
func (s *SessionsService) sessionOf(agent, id string) (store.SessionInfo, bool) {
	x, ok, _ := s.hub.Store.SessionOf(agent, id)
	return x, ok
}

// listedScope is the listing's agent and project filter, for favourites found
// outside it: the same rule as the store's query.
func listedScope(agent, project string) func(store.SessionInfo) bool {
	dir := strings.TrimRight(project, "/") + "/"
	return func(x store.SessionInfo) bool {
		return (agent == "" || x.Agent == agent) && (project == "" || x.Project == project || strings.HasPrefix(x.Project, dir))
	}
}

// Favourite keeps a session at the top of every list, or stops.
func (s *SessionsService) Favourite(agent, id string, on bool) error {
	if s.marks == nil {
		return errors.New("favourites are not available")
	}
	return s.marks.SetFav(worklist.SessionFavs, worklist.SessionKey(agent, id), on)
}

// ProjectFavourites are the starred project folders that exist, in the
// order they were starred. One that is gone stays starred for when it is back.
func (s *SessionsService) ProjectFavourites() []string {
	out := []string{}
	if s.marks == nil {
		return out
	}
	for _, d := range s.marks.Favs(worklist.ProjectFavs) {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			out = append(out, d)
		}
	}
	return out
}

// ProjectStar is a project folder as starring resolved it, and whether it
// is starred now.
type ProjectStar struct {
	Dir string `json:"dir"`
	On  bool   `json:"on"`
}

// ToggleProjectFavourite stars a project folder ("~/x" works), or unstars
// it when it is starred. A starred folder that is gone can be unstarred.
func (s *SessionsService) ToggleProjectFavourite(dir string) (ProjectStar, error) {
	if s.marks == nil {
		return ProjectStar{}, errors.New("favourites are not available")
	}
	if strings.TrimSpace(dir) == "" {
		return ProjectStar{}, errors.New("choose a folder to star first")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ProjectStar{}, err
	}
	resolved, rerr := launch.ResolveDir(dir, home)
	if rerr != nil {
		resolved = strings.TrimSpace(dir)
	}
	resolved = filepath.Clean(resolved)
	on := !slices.Contains(s.marks.Favs(worklist.ProjectFavs), resolved)
	if on && rerr != nil {
		return ProjectStar{}, rerr
	}
	return ProjectStar{Dir: resolved, On: on}, s.marks.SetFav(worklist.ProjectFavs, resolved, on)
}

func row(r store.SessionInfo, lv map[string]live.Live) SessionRow {
	return SessionRow{Agent: r.Agent, ID: r.ID, Project: r.Project, Title: r.Title, First: r.First,
		Last: r.Last, Prompts: r.Prompts, Live: liveOf(lv, r.Agent, r.ID)}
}

// Get is one session with its prompts.
func (s *SessionsService) Get(agent, id string) (Detail, error) {
	ps, err := s.hub.Store.SessionPrompts(agent, id)
	if err != nil {
		return Detail{}, err
	}
	info, ok, err := s.hub.Store.SessionOf(agent, id)
	if err != nil {
		return Detail{}, err
	}
	if !ok || len(ps) == 0 {
		return Detail{}, errors.New("no such session")
	}
	d := Detail{SessionRow: SessionRow{Agent: agent, ID: id, Project: ps[0].Project, Title: info.Title,
		First: ps[0].At, Last: info.Last, Prompts: len(ps), Live: liveOf(s.lives(), agent, id)}}
	for _, p := range ps {
		d.PromptList = append(d.PromptList, PromptView{At: p.At, Text: p.Text})
	}
	answers, err := s.hub.Store.SessionAnswers(agent, id)
	if err != nil {
		return Detail{}, err
	}
	for _, a := range answers {
		d.AnswerList = append(d.AnswerList, PromptView{At: a.At, Text: commands.Mask(a.Text)})
	}
	d.Resume = launch.Resume(agent, id, d.Project).Shell()
	return d, nil
}

// Jump switches tmux to the pane a running session is in. For a pane in the
// app's own workspace it selects the pane there; the window switches to the
// Terminals view itself.
func (s *SessionsService) Jump(agent, id string) error {
	l := liveOf(s.lives(), agent, id)
	if l == nil || l.Pane == nil {
		return errors.New("that session is not running in a tmux pane")
	}
	if s.ws != nil && l.Pane.Socket == s.ws.Socket {
		return s.ws.Select(l.Pane.ID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, argv := range live.JumpCommand(*l.Pane) {
		if out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %v: %s", strings.Join(argv, " "), err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

// Directories are the directories recent sessions ran in that still exist,
// most recent first: what every directory picker offers.
func (s *SessionsService) Directories(limit int) ([]string, error) {
	if limit <= 0 || limit > 500 {
		limit = 40
	}
	rows, err := s.hub.Store.Sessions("", 500)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	out := []string{}
	for _, r := range rows {
		if r.Project == "" || seen[r.Project] {
			continue
		}
		seen[r.Project] = true
		if st, err := os.Stat(r.Project); err == nil && st.IsDir() {
			out = append(out, r.Project)
			if len(out) == limit {
				break
			}
		}
	}
	return out, nil
}
