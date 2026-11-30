package services

import (
	"path/filepath"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/pipeline"
)

// PipelineService runs the multi-agent pipelines: second opinion, review a
// diff, and plan -> implement (in a terminal) -> verify.
type PipelineService struct{ engine *pipeline.Engine }

func NewPipelineService(hub *overview.Hub, runner *hive.Runner) *PipelineService {
	return &PipelineService{engine: &pipeline.Engine{Runner: runner, Root: filepath.Join(hub.Paths.Data, "handoffs")}}
}

func (s *PipelineService) Start(r pipeline.Request) (pipeline.Pipeline, error) {
	return s.engine.Start(r)
}
func (s *PipelineService) Get(id string) (pipeline.Pipeline, bool) { return s.engine.Get(id) }
func (s *PipelineService) List(n int) []pipeline.Pipeline          { return s.engine.List(max(1, min(n, 100))) }

// Handover is how to open the implement step in a terminal.
func (s *PipelineService) Handover(id string) pipeline.Handover { return s.engine.Handover(id) }

// Continue says the implement step is done and runs the verify step.
func (s *PipelineService) Continue(id string) error { return s.engine.Continue(id) }
