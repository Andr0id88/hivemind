package services

import (
	"context"
	"time"

	"github.com/Andr0id88/hivemind/internal/council"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/settings"
)

// CouncilService puts one question to every installed agent. It never
// starts by itself: the window shows the plan, then asks with it.
type CouncilService struct {
	hub      *overview.Hub
	runner   *hive.Runner
	councils *council.Councils
	settings *settings.Store
}

func NewCouncilService(hub *overview.Hub, runner *hive.Runner) *CouncilService {
	return &CouncilService{hub: hub, runner: runner, councils: council.New(runner, hub.Paths.Data)}
}

// CouncilPlan is what asking would start.
type CouncilPlan struct {
	Agents []string `json:"agents"`
	Synth  string   `json:"synth"`
	Why    string   `json:"why"`
	Runs   int      `json:"runs"`
}

func (s *CouncilService) Plan() (CouncilPlan, error) {
	ov, err := s.hub.Build(context.Background(), time.Now(), nil, nil)
	if err != nil {
		return CouncilPlan{}, err
	}
	ask, synth, why := council.Plan(ov.Agents, s.runner.Available, s.list("council.leave_out"), s.list("council.include"))
	return CouncilPlan{Agents: ask, Synth: synth, Why: why, Runs: council.Runs(ask)}, nil
}

// Ask starts a council with the plan the window showed.
func (s *CouncilService) Ask(question, dir string, plan CouncilPlan) (council.View, error) {
	c, err := s.councils.Start(council.Request{Question: question, Dir: dir, Agents: plan.Agents, Synth: plan.Synth, SynthWhy: plan.Why})
	if err != nil {
		return council.View{}, err
	}
	go s.councils.Wait(c) // starts the synthesis once the answers are in
	return s.councils.View(c), nil
}

// list is a council setting: council.leave_out keeps agents off the
// council, council.include brings manual agents on.
func (s *CouncilService) list(key string) []string {
	if s.settings == nil {
		return nil
	}
	return s.settings.List(key)
}

func (s *CouncilService) List(n int) []council.View { return s.councils.List(n) }
func (s *CouncilService) Cancel(id string) error    { return s.councils.Cancel(id) }
