package services

import (
	"testing"

	"github.com/Andr0id88/hivemind/internal/attention"
)

// An agent still at work in a worktree can write after the user looked and
// before it goes: discarding waits for it, whatever the fingerprint says.
func TestDiscardWaitsForAWorkingAgent(t *testing.T) {
	at := func(dir string, st attention.State) attention.Item {
		return attention.Item{Project: dir, Status: attention.Status{State: st}}
	}
	for _, c := range []struct {
		items []attention.Item
		busy  bool
	}{
		{nil, false},
		{[]attention.Item{at("/wt", attention.Working)}, true},
		{[]attention.Item{at("/wt", attention.Permission)}, true},
		{[]attention.Item{at("/wt", attention.Idle)}, false},
		{[]attention.Item{at("/other", attention.Working)}, false},
	} {
		if err := workingIn(c.items, "/wt"); (err != nil) != c.busy {
			t.Errorf("%+v: %v", c.items, err)
		}
	}
}
