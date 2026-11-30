package services

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/overview"
)

// Antigravity's conversations are watched like the other agents' session
// folders, so a new step shows without waiting for the timer.
func TestRootsWatchAntigravityConversations(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s := &OverviewService{hub: &overview.Hub{}}
	want := filepath.Join(home, ".gemini", "antigravity-cli", "conversations")
	if got := s.roots(); !slices.Contains(got, want) {
		t.Errorf("roots = %v, want %s among them", got, want)
	}
}
