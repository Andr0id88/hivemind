package services

import (
	"errors"
	"github.com/Andr0id88/hivemind/internal/board"
	"strings"
)

type IssueBatchResult struct {
	Token string      `json:"token"`
	Item  *board.Item `json:"item,omitempty"`
	Error string      `json:"error,omitempty"`
}

// QueuePlans confirms independent reviewed snapshots. A partial failure leaves
// successful entries held and never starts the global queue. Retrying consumed
// tokens cannot duplicate their work. There is deliberately no unsafe rollback.
func (s *IssueService) QueuePlans(tokens []string) ([]IssueBatchResult, error) {
	if len(tokens) == 0 || len(tokens) > 20 {
		return nil, errors.New("select between 1 and 20 reviewed issues")
	}
	seen := map[string]bool{}
	for _, token := range tokens {
		if strings.TrimSpace(token) == "" || seen[token] {
			return nil, errors.New("batch contains an empty or repeated launch review")
		}
		seen[token] = true
	}
	result := make([]IssueBatchResult, 0, len(tokens))
	for _, token := range tokens {
		r := IssueBatchResult{Token: token}
		item, err := s.QueuePlan(token)
		if err != nil {
			r.Error = err.Error()
		} else {
			r.Item = &item
		}
		result = append(result, r)
	}
	return result, nil
}
