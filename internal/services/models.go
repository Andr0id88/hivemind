package services

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/overview"
)

// ModelService says which model a new agent starts with and which it can be
// given, for the New terminal popup.
type ModelService struct {
	hub         *overview.Hub
	homes       agent.Homes
	copilotHelp func() (string, error)
	// geminiModels runs `agy models`.
	geminiModels func() (string, error)
	mu           sync.Mutex
	copilot      []string   // read once, when it worked
	geminiMu     sync.Mutex // apart: agy's listing can take seconds
	gemini       []string   // read once, when it worked
	geminiErr    error      // the last listing's failure, kept geminiRetry
	geminiErrAt  time.Time
	now          func() time.Time
}

// geminiRetry is how long a failed `agy models` is kept: with agy offline a
// listing takes up to its 30 s timeout, and picker refreshes meanwhile show
// the failure instead of running it again.
const geminiRetry = time.Minute

func NewModelService(hub *overview.Hub) *ModelService {
	return &ModelService{hub: hub, homes: agent.ConfigHomes(), copilotHelp: runCopilotHelp, geminiModels: runGeminiModels, now: time.Now}
}

// runCopilotHelp asks Copilot for its settings, models among them, through
// the login shell: a desktop launcher does not pass on the PATH it is in.
func runCopilotHelp() (string, error) {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/sh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sh, "-lc", "copilot help config").Output()
	return string(out), err
}

// runGeminiModels asks agy for the models it can be given. It fetches them
// from Google, so it gets longer than Copilot's help.
func runGeminiModels() (string, error) {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/sh"
	}
	return runListing(sh, agent.Binary("gemini")+" models", 30*time.Second)
}

// runListing runs command through the login shell sh and returns what it
// wrote to stdout. When it fails, the error carries the last thing it
// wrote to stderr, without spinner redraws.
func runListing(sh, command string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, sh, "-lc", command)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := lastLine(stderr.String()); msg != "" {
			return string(out), fmt.Errorf("%s: %s", command, msg)
		}
		return string(out), fmt.Errorf("%s: %w", command, err)
	}
	return string(out), nil
}

// lastLine is the last line of terminal output with text in it, as it
// shows after carriage-return redraws and control sequences.
func lastLine(s string) string {
	s = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`).ReplaceAllString(s, "")
	last := ""
	for l := range strings.SplitSeq(strings.ReplaceAll(s, "\r", "\n"), "\n") {
		if t := strings.TrimSpace(l); t != "" {
			last = t
		}
	}
	return last
}

// GoophyHealth returns an empty status for other providers. Only a
// provider/model can be supplied by a window, never an endpoint.
func (s *ModelService) GoophyHealth(model string) string {
	return models.GoophyHealth(s.homes, model)
}

// ModelChoice is a model to offer; Recent when the agent has used it.
type ModelChoice struct {
	Name    string        `json:"name"`
	Recent  bool          `json:"recent"`
	Details *models.Model `json:"details,omitempty"`
}

// ModelChoices is the model an agent starts with and the ones to offer.
type ModelChoices struct {
	Current models.Current `json:"current"`
	Models  []ModelChoice  `json:"models"`
	// CatalogError is why the agent's own list of models could not be
	// read; the models it used are still offered.
	CatalogError string `json:"catalogError,omitempty"`
}

// Choices are agentID's models in dir: those it used, latest first, then the
// rest of what it offers.
func (s *ModelService) Choices(agentID, dir string) (ModelChoices, error) {
	var catalog []string
	var details map[string]*models.Model
	var catalogErr error
	switch agentID {
	case "claude":
		catalog = models.ClaudeCatalog()
	case "codex":
		catalog = models.CodexCatalog(s.homes)
	case "copilot":
		catalog = s.copilotCatalog()
	case "gemini":
		catalog, catalogErr = s.geminiCatalog()
	case "opencode":
		var ms []models.Model
		ms, catalogErr = models.OpencodeCatalog(s.homes)
		details = make(map[string]*models.Model, len(ms))
		for _, m := range ms {
			details[m.ID] = &m
			catalog = append(catalog, m.ID)
		}
	default:
		return ModelChoices{}, fmt.Errorf("%q has no models", agentID)
	}
	if d, err := launch.ResolveDir(dir, s.homes.Home); err == nil && strings.TrimSpace(dir) != "" {
		dir = d
	} else {
		dir = ""
	}
	out := ModelChoices{Current: models.Default(agentID, dir, s.homes), Models: []ModelChoice{}}
	if catalogErr != nil {
		out.CatalogError = fmt.Sprintf("Could not list %s's models: %v", agent.DisplayName(agentID), catalogErr)
	}
	recent, err := s.hub.Store.Models(agentID, 12)
	if err != nil {
		return out, err
	}
	// History has model.id only. OpenCode needs provider/model, so never
	// offer a bare name or guess between providers with the same model.
	if agentID == "opencode" {
		names := map[string]string{}
		for _, full := range catalog {
			_, m, _ := strings.Cut(full, "/")
			if _, ok := names[m]; ok {
				names[m] = ""
			} else {
				names[m] = full
			}
		}
		var qualified []string
		for _, m := range recent {
			if full := names[m]; full != "" {
				qualified = append(qualified, full)
			}
		}
		recent = qualified
	}
	seen := map[string]bool{}
	for _, m := range recent {
		seen[m] = true
		out.Models = append(out.Models, ModelChoice{Name: m, Recent: true, Details: details[m]})
	}
	for _, m := range catalog {
		if !seen[m] {
			seen[m] = true
			out.Models = append(out.Models, ModelChoice{Name: m, Details: details[m]})
		}
	}
	return out, nil
}

func (s *ModelService) copilotCatalog() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.copilot == nil {
		if help, err := s.copilotHelp(); err == nil {
			if c := models.CopilotCatalog(help); len(c) > 0 {
				s.copilot = c
			}
		}
	}
	return s.copilot
}

// geminiCatalog is what `agy models` lists, kept once it was read; a
// listing that failed is kept for geminiRetry, then asked for again. Callers
// that come while a listing runs wait for that one run and share its result.
func (s *ModelService) geminiCatalog() ([]string, error) {
	s.geminiMu.Lock()
	defer s.geminiMu.Unlock()
	if s.gemini != nil {
		return s.gemini, nil
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	if s.geminiErr != nil && now().Sub(s.geminiErrAt) < geminiRetry {
		return nil, s.geminiErr
	}
	c, err := s.listGemini()
	if err != nil {
		s.geminiErr, s.geminiErrAt = err, now()
		return nil, err
	}
	s.gemini, s.geminiErr = c, nil
	return c, nil
}

func (s *ModelService) listGemini() ([]string, error) {
	out, err := s.geminiModels()
	if err != nil {
		return nil, err
	}
	return models.GeminiCatalog(out)
}
