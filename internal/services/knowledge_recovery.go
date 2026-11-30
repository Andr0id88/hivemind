package services

import (
	"github.com/Andr0id88/hivemind/internal/knowledge"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"path/filepath"
)

func (s *KnowledgeService) recovery() *knowledge.RecoveryStore {
	return &knowledge.RecoveryStore{Dir: filepath.Join(s.library.Data, "knowledge-recovery")}
}
func (s *KnowledgeService) RecoveryDrafts() (knowledge.RecoveryList, error) {
	return s.recovery().List()
}
func (s *KnowledgeService) RememberDraft(scope string, doc onesource.Document, text string) error {
	return s.library.RememberRecovery(scope, doc, text)
}
func (s *KnowledgeService) CompareDraft(id string) (knowledge.RecoveryView, error) {
	d, err := s.recovery().Get(id)
	if err != nil {
		return knowledge.RecoveryView{}, err
	}
	return s.library.InspectRecovery(d), nil
}
func (s *KnowledgeService) DiscardDraft(id string) error { return s.recovery().Remove(id) }
func (s *KnowledgeService) ClearRecovery() error         { return s.recovery().Clear() }
