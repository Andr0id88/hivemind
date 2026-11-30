package services

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/approvals"
	"github.com/Andr0id88/hivemind/internal/live"
)

// Inspect stays read-only; editor writes require an immutable reviewed operation.
type ApprovalsService struct {
	inspector approvals.Inspector
	editor    *approvals.Editor
}

func NewApprovalsService(data string) *ApprovalsService {
	i := approvals.Inspector{Homes: agent.ConfigHomes(), Managed: approvals.ManagedSources()}
	return &ApprovalsService{inspector: i, editor: &approvals.Editor{Inspector: i, Data: data, CopilotRunning: func() bool {
		for _, p := range live.Scan() {
			if p.Agent == "copilot" {
				return true
			}
		}
		return false
	}}}
}
func (s *ApprovalsService) Inspect(scope string) (approvals.Inventory, error) {
	return s.inspector.Inspect(scope)
}

func (s *ApprovalsService) OpenEditor(scope, who, path string) (approvals.EditView, error) {
	return s.editor.Open(scope, who, path)
}
func (s *ApprovalsService) ReviewEdit(scope, who, path, revision string, op approvals.EditOperation) (approvals.EditReview, error) {
	return s.editor.Review(scope, who, path, revision, op)
}
func (s *ApprovalsService) ApplyEdit(id string, globalAck, stoppedAck bool) (approvals.EditView, error) {
	return s.editor.Apply(id, globalAck, stoppedAck)
}
func (s *ApprovalsService) EditHistory(scope, who, path string) ([]approvals.EditBackup, error) {
	return s.editor.History(scope, who, path)
}
func (s *ApprovalsService) ReviewRestore(scope, who, path, revision, id string) (approvals.EditReview, error) {
	return s.editor.ReviewRestore(scope, who, path, revision, id)
}
func (s *ApprovalsService) CheckCommand(scope, path, revision, reviewID string, args []string) (approvals.Evaluation, error) {
	return s.editor.CheckCommand(scope, path, revision, reviewID, args)
}
