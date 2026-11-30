package services

import (
	"errors"
	"github.com/Andr0id88/hivemind/internal/models"
)

// Reasoning reads cached provider capabilities without launching a CLI or agent.
func (s *ModelService) Reasoning(agentID, model string) (models.ReasoningInfo, error) {
	if agentID != "codex" {
		return models.ReasoningInfo{}, errors.New("per-launch reasoning selection is currently available for Codex; other providers use their own configuration")
	}
	return models.CodexReasoning(s.homes, model)
}
