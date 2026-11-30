package services

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/mcp"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/route"
)

// HiveService runs prompts on agents headlessly, read-only.
type HiveService struct {
	hub    *overview.Hub
	runner *hive.Runner
}

// NewRunner is the one runner single runs and pipelines share.
func NewRunner(hub *overview.Hub) *hive.Runner {
	return &hive.Runner{
		Store: filepath.Join(hub.Paths.Data, "runs"),
		// Copilot's own MCP servers are disabled for a run, by name.
		CopilotServers: func() []string {
			ss, _ := mcp.Read(mcpHomes())
			var out []string
			for _, x := range ss {
				if x.Agent == "copilot" {
					out = append(out, x.Name)
				}
			}
			return out
		},
	}
}

func NewHiveService(hub *overview.Hub, runner *hive.Runner) *HiveService {
	return &HiveService{hub: hub, runner: runner}
}

// Route is what "auto" would pick now, with every candidate's standing.
func (s *HiveService) Route() (route.Decision, error) {
	ov, err := s.hub.Build(context.Background(), time.Now(), nil, nil)
	if err != nil {
		return route.Decision{}, err
	}
	return WithHeadlessReasons(route.Pick(ov.Agents, s.runner.Runnable)), nil
}

// WithHeadlessReasons says why an agent declared without a headless run is
// unavailable here, instead of "not installed", which would be untrue of it.
func WithHeadlessReasons(d route.Decision) route.Decision {
	for i, c := range d.Candidates {
		if why := agent.Why(c.Agent, agent.CapHeadless); why != "" && c.Tier == route.Unavailable && !hive.Supports(c.Agent) {
			d.Candidates[i].Note = why
		}
	}
	return d
}

// Start runs a prompt on one agent in a directory, in its read-only mode.
func (s *HiveService) Start(spec hive.Spec) (hive.Run, error) {
	if spec.Agent == "auto" {
		return hive.Run{}, errors.New("auto runs go through StartAuto")
	}
	return s.runner.Start(spec)
}

// StartAuto picks the agent with the most room and records why. expected is
// the agent the window showed; if the pick has changed since, nothing runs,
// so the quota spent is always the one the user saw named.
func (s *HiveService) StartAuto(dir, prompt, expected string) (hive.Run, error) {
	spec := hive.Spec{Dir: dir, Prompt: prompt}
	d, err := s.Route()
	if err != nil {
		return hive.Run{}, err
	}
	if d.Agent == "" {
		return hive.Run{}, errors.New(d.Why)
	}
	if d.Agent != expected {
		return hive.Run{}, fmt.Errorf("the pick changed to %s since you looked (%s); look again before running", d.Agent, d.Why)
	}
	spec.Agent = d.Agent
	return s.runner.StartWhy(spec, "auto: "+d.Why)
}

func (s *HiveService) Get(id string) (hive.Run, bool) { return s.runner.Get(id) }
func (s *HiveService) List(n int) []hive.Run          { return s.runner.List(max(1, min(n, 200))) }
func (s *HiveService) Cancel(id string) error         { return s.runner.Cancel(id) }
