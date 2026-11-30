package attention

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
)

// Antigravity CLI (agy) keeps its conversations in SQLite databases, not a
// transcript to tail. What it records about a turn is the status of each
// conversation in conversation_summaries.db: CASCADE_RUN_STATUS_RUNNING
// while it works (also while a command it started runs) and
// CASCADE_RUN_STATUS_IDLE once the turn is over or interrupted, with
// last_modified_time set at that change. Observed with agy 1.5.9 on
// 2026-11-15. agy records no permission request, so running is reported
// as working but not exact, with that limit in its reason.
const (
	agyIdle    = "CASCADE_RUN_STATUS_IDLE"
	agyRunning = "CASCADE_RUN_STATUS_RUNNING"
)

// agyRunningWhy is what a running agy is said to be doing: it may be
// waiting for a permission answer the summaries do not show.
const agyRunningWhy = "working, or waiting for a permission answer in its terminal; Gemini does not report permission prompts"

// antigravityStatus is the state of the conversation whose database is at
// path (<root>/conversations/<id>.db), from <root>/conversation_summaries.db.
// A status agy did not have in 1.5.9, a conversation not summarised yet, or
// summaries that cannot be read give the unknown-agent fallback: working,
// not exact. Only a database that is not there is an error.
func antigravityStatus(path string) (Status, error) {
	st, err := os.Stat(path)
	if err != nil {
		return Status{}, err
	}
	fallback := Status{State: Working, Since: st.ModTime()}
	id := strings.TrimSuffix(filepath.Base(path), ".db")
	sums, err := antigravity.ReadSummaries(filepath.Join(filepath.Dir(filepath.Dir(path)), "conversation_summaries.db"))
	if err != nil {
		return fallback, nil
	}
	for _, s := range sums {
		if s.ID != id || s.LastModified.IsZero() {
			continue
		}
		switch s.Status {
		case agyIdle:
			return Status{State: Idle, Since: s.LastModified, Exact: true, Why: "finished its turn"}, nil
		case agyRunning:
			// Not exact: a permission prompt was never seen in the
			// summaries, and plausibly reads as running too.
			return Status{State: Working, Since: s.LastModified, Why: agyRunningWhy}, nil
		}
	}
	return fallback, nil
}
