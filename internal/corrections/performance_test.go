//go:build !race

package corrections

import (
	"testing"
	"time"
)

// The normal suite enforces the latency budget. TestManyPrompts checks
// the same workload for correctness even with the race detector enabled.
func TestManyPromptsQuickly(t *testing.T) {
	ps := manyPrompts()
	start := time.Now()
	Find(ps, nil)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("40k prompts took %v", d)
	}
}
