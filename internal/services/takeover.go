package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/takeover"
)

// TakeoverService continues a session with another agent: it writes a
// handoff from the session's transcript for the user to read and edit,
// and the window opens the other agent with it as the first prompt.
type TakeoverService struct{ hub *overview.Hub }

func NewTakeoverService(hub *overview.Hub) *TakeoverService { return &TakeoverService{hub: hub} }

// Draft is a handoff written to a file, ready to send.
type Draft struct {
	Path    string `json:"path"`
	Text    string `json:"text"`
	Dir     string `json:"dir"`
	From    string `json:"from"`
	To      string `json:"to"`
	Session string `json:"session"`
}

func (s *TakeoverService) dir() string {
	return filepath.Join(s.hub.Paths.Data, "handoffs", "continue")
}

// Prepare writes the handoff for one session, to be sent to agent to.
func (s *TakeoverService) Prepare(from, session, to string) (Draft, error) {
	if !slices.Contains(agent.IDs, to) || !slices.Contains(agent.IDs, from) {
		return Draft{}, fmt.Errorf("unknown agent")
	}
	if to == from {
		return Draft{}, fmt.Errorf("pick an agent other than %s", agent.DisplayName(from))
	}
	sum, err := s.summary(from, session, "")
	if errors.Is(err, errNoPrompt) {
		return Draft{}, errors.New("no such session")
	}
	if err != nil {
		return Draft{}, err
	}
	dir := sum.Dir
	text := sum.Markdown(to)
	if err := os.MkdirAll(s.dir(), 0o700); err != nil {
		return Draft{}, err
	}
	s.prune()
	path := filepath.Join(s.dir(), fmt.Sprintf("%s-%s-to-%s-%s.md", from, safeName(session), to, time.Now().Format("20060102-150405")))
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return Draft{}, err
	}
	return Draft{Path: path, Text: text, Dir: dir, From: from, To: to, Session: session}, nil
}

// readTakeover reads a session's handoff material; a test stands in for
// the agent writing it.
var readTakeover = takeover.Read

// readMustSucceed says whether a failed read of from's conversation is an
// error rather than a handoff of the prompts alone: for Gemini and opencode
// the database holds every reply, and the store only the prompts. The other
// agents keep their prompts-only fallback.
func readMustSucceed(from string) bool { return from == "gemini" || from == "opencode" }

// unreadable is a failed conversation read, said plainly.
func unreadable(from string, err error) error {
	return fmt.Errorf("Could not read the %s conversation: %w", agent.DisplayName(from), err)
}

var errNoPrompt = errors.New("Nothing to look at yet: it has no prompt")

// summary is a session's handoff material: its prompts (the user's own, not
// Claude's "!" shell lines), plan, changed files and last message. With no
// session id, the newest session of from in dir (codex names none).
func (s *TakeoverService) summary(from, session, dir string) (takeover.Summary, error) {
	if session == "" {
		ss, err := s.hub.Store.Sessions(from, 500)
		if err != nil {
			return takeover.Summary{}, err
		}
		for _, x := range ss { // newest first
			if filepath.Clean(x.Project) == filepath.Clean(dir) {
				session = x.ID
				break
			}
		}
		if session == "" {
			return takeover.Summary{From: from, Dir: dir}, errNoPrompt
		}
	}
	ps, err := s.hub.Store.SessionPrompts(from, session)
	if err != nil {
		return takeover.Summary{}, err
	}
	if len(ps) == 0 {
		return takeover.Summary{From: from, Session: session, Dir: dir}, errNoPrompt
	}
	if d := ps[0].Project; d != "" {
		dir = d
	}
	if dir == "" {
		return takeover.Summary{}, errors.New("the session has no directory on record, so there is nowhere to continue it")
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return takeover.Summary{}, fmt.Errorf("%s is no longer there (a merged task, or a deleted project)", dir)
	}
	sum := takeover.Summary{From: from, Session: session, Dir: dir}
	if f := s.hub.Store.SessionFile(from, session); f != "" {
		got, err := readTakeover(from, f, dir)
		if errors.Is(err, agent.ErrRetry) {
			// The agent was writing it (Antigravity): say so, rather
			// than hand on a session without its last message.
			return takeover.Summary{}, err
		}
		if err != nil && readMustSucceed(from) {
			return takeover.Summary{}, unreadable(from, err)
		}
		if err == nil {
			sum = got
			sum.Session = session
		}
	}
	for _, p := range ps {
		if from == "claude" && strings.HasPrefix(strings.TrimSpace(p.Text), "!") {
			continue
		}
		sum.Prompts = append(sum.Prompts, p.Text)
	}
	return sum, nil
}

// safeName is a session id fit for a file name: letters, digits, dashes.
func safeName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "session"
	}
	return launch.Short(b.String())
}

// keepDrafts is how long a draft is kept: it holds my prompts.
const keepDrafts = 14 * 24 * time.Hour

func (s *TakeoverService) prune() {
	es, _ := os.ReadDir(s.dir())
	for _, e := range es {
		if fi, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".md") && time.Since(fi.ModTime()) > keepDrafts {
			os.Remove(filepath.Join(s.dir(), e.Name()))
		}
	}
}

// PrepareDir is Prepare for the newest session agent from ran in dir: a
// task's worktree, or a terminal's directory.
func (s *TakeoverService) PrepareDir(from, dir, to string) (Draft, error) {
	ss, err := s.hub.Store.Sessions(from, 500)
	if err != nil {
		return Draft{}, err
	}
	for _, x := range ss { // newest first
		if filepath.Clean(x.Project) == filepath.Clean(dir) {
			return s.Prepare(from, x.ID, to)
		}
	}
	return Draft{}, fmt.Errorf("no %s session in %s yet", agent.DisplayName(from), dir)
}

// draft is path when it is a draft file, never anything outside them.
func (s *TakeoverService) draft(path string) (string, error) {
	root, err := filepath.EvalSymlinks(s.dir())
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if filepath.Dir(real) != root || !strings.HasSuffix(real, ".md") {
		return "", errors.New("not a handoff draft")
	}
	return real, nil
}

func checkText(text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("the handoff is empty")
	}
	if len(text) > takeover.Max {
		return fmt.Errorf("the handoff is %d KiB; the most an agent can be started with is %d KiB", len(text)>>10, takeover.Max>>10)
	}
	return nil
}

// Save writes the user's edits back to a draft, and only to a draft.
func (s *TakeoverService) Save(path, text string) error {
	if err := checkText(text); err != nil {
		return err
	}
	real, err := s.draft(path)
	if err != nil {
		return err
	}
	return os.WriteFile(real, []byte(text), 0o600)
}

// Load is a draft as it is now, with any edits made to the file itself:
// what Send starts the agent with.
func (s *TakeoverService) Load(path string) (string, error) {
	real, err := s.draft(path)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(real)
	if err != nil {
		return "", err
	}
	return string(b), checkText(string(b))
}
