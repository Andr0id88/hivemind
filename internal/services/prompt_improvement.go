package services

import (
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/promptimprove"
)

// PromptImprovementService has no file or terminal mutation endpoint. Its review
// result can only be applied by the window to the currently open editor draft.
type PromptImprovementService struct{ jobs *promptimprove.Jobs }

func NewPromptImprovementService(runner *hive.Runner) *PromptImprovementService {
	return &PromptImprovementService{jobs: &promptimprove.Jobs{Runner: runner, Available: runner.Available}}
}
func (s *PromptImprovementService) Start(q promptimprove.Request) (promptimprove.Proposal, error) {
	return s.jobs.Start(q)
}
func (s *PromptImprovementService) Get(id string) (promptimprove.Proposal, error) {
	return s.jobs.Get(id)
}
func (s *PromptImprovementService) Cancel(id string) error { return s.jobs.Cancel(id) }
func (s *PromptImprovementService) Forget(id string) error { return s.jobs.Forget(id) }
func (s *PromptImprovementService) Review(id, original, text string) (promptimprove.Review, error) {
	return s.jobs.Review(id, original, text)
}
func (s *PromptImprovementService) ServiceShutdown() error { return s.jobs.Close() }
