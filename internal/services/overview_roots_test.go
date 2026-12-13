package services

import (
	"path/filepath"
	"slices"
	"strings"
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

// opencode's data folder also holds logs, snapshots and caches that change
// all the time: it is watched alone, not as a tree, and only its database
// and the database's log wake a scan.
func TestOpencodeWatchIsItsDatabaseOnly(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	t.Setenv("XDG_DATA_HOME", data)
	s := &OverviewService{hub: &overview.Hub{}}
	dir := filepath.Join(data, "opencode")
	for _, r := range s.roots() {
		if r == dir || strings.HasPrefix(r, dir+string(filepath.Separator)) {
			t.Errorf("roots = %v: opencode's whole folder is watched as a tree", s.roots())
		}
	}
	if got := opencodeWatch(); got != dir {
		t.Errorf("opencodeWatch = %q, want %q", got, dir)
	}
	for name, want := range map[string]bool{
		filepath.Join(dir, "opencode.db"):               false,
		filepath.Join(dir, "opencode.db-wal"):           false,
		filepath.Join(dir, "opencode.db-shm"):           true,
		filepath.Join(dir, "log"):                       true,
		filepath.Join(dir, "snapshot"):                  true,
		filepath.Join(data, "elsewhere", "opencode.db"): false,
		filepath.Join(t.TempDir(), "codex", "x.jsonl"):  false,
	} {
		if got := ignoredEvent(name, dir); got != want {
			t.Errorf("ignoredEvent(%s) = %v, want %v", name, got, want)
		}
	}
}
