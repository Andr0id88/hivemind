package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

// wholeFake is an adapter whose one source is not lines: it is read whole
// (a database), and a change to its companion file (a write-ahead log) means
// it must be read again.
type wholeFake struct {
	path, also string
	reads      *atomic.Int64
	read       func() ([]agent.Event, agent.FormatStats, error)
}

func (f wholeFake) ID() string                        { return "fake" }
func (f wholeFake) Name() string                      { return "Fake" }
func (f wholeFake) Probe(context.Context) agent.Probe { return agent.Probe{Found: true} }
func (f wholeFake) Sources() ([]agent.Source, error) {
	return []agent.Source{{Path: f.path, Also: []string{f.also}, Read: func() ([]agent.Event, agent.FormatStats, error) {
		f.reads.Add(1)
		return f.read()
	}}}, nil
}

func prompts(t *testing.T, st *store.Store) []string {
	t.Helper()
	rows, err := st.SessionPrompts("fake", "s")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, r.Text)
	}
	return out
}

func setupWhole(t *testing.T) (*store.Store, string, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, filepath.Join(dir, "conv.db"), filepath.Join(dir, "conv.db-wal")
}

func prompt(key, text string) agent.Prompt {
	return agent.Prompt{Agent: "fake", Key: key, Session: "s", At: time.Unix(1, 0), Text: text}
}

func TestFailedDatabaseRefreshKeepsLastSuccessfulHistory(t *testing.T) {
	st, path, wal := setupWhole(t)
	write(t, path, "db", false)
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: wal, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		switch reads.Load() {
		case 1:
			return []agent.Event{prompt("k", "original")}, agent.FormatStats{Lines: 1, Parsed: 1}, nil
		case 2:
			return []agent.Event{prompt("k", "partial")}, agent.FormatStats{Malformed: 1}, errors.New("read interrupted")
		case 3:
			return nil, agent.FormatStats{Malformed: 1}, errors.New("read interrupted")
		default:
			return []agent.Event{prompt("k", "refreshed")}, agent.FormatStats{Lines: 1, Parsed: 1}, nil
		}
	}})
	scan(t, sc)
	write(t, wal, "changed", false)
	for range 2 {
		report := sc.Scan(context.Background()).Agents[0]
		if !strings.Contains(report.Err, "read interrupted") || report.Skipped != 1 {
			t.Fatalf("failure was hidden: %+v", report)
		}
		if got := strings.Join(prompts(t, st), ","); got != "original" {
			t.Errorf("failed refresh replaced history with %q", got)
		}
	}
	scan(t, sc)
	scan(t, sc)
	if got := strings.Join(prompts(t, st), ","); got != "refreshed" || reads.Load() != 4 {
		t.Fatalf("want one successful retry, got %q after %d reads", got, reads.Load())
	}
}

func TestWholeSourceIsReadOnceUntilItOrItsCompanionChanges(t *testing.T) {
	st, path, wal := setupWhole(t)
	write(t, path, "db", false)
	text := "first"
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: wal, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		return []agent.Event{prompt("k", text)}, agent.FormatStats{Lines: 1, Parsed: 1}, nil
	}})
	scan(t, sc)
	scan(t, sc)
	if reads.Load() != 1 {
		t.Fatalf("an unchanged source was read %d times, want 1", reads.Load())
	}
	if got := prompts(t, st); strings.Join(got, ",") != "first" {
		t.Fatalf("prompts = %v", got)
	}
	// The database itself is untouched; only its log grew.
	text = "second"
	write(t, wal, "frames", false)
	scan(t, sc)
	if reads.Load() != 2 {
		t.Fatalf("a changed companion file did not cause a reread (%d reads)", reads.Load())
	}
	if got := prompts(t, st); strings.Join(got, ",") != "second" {
		t.Fatalf("a reread did not replace the earlier rows: %v", got)
	}
}

// A source that is only partly readable keeps what was read, and the scan
// names the file and counts what it could not read: a failed read is never
// an empty history.
func TestWholeSourcePartlyReadKeepsEventsAndNamesTheFile(t *testing.T) {
	st, path, wal := setupWhole(t)
	write(t, path, "db", false)
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: wal, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		return []agent.Event{prompt("k", "from the summary")}, agent.FormatStats{Lines: 1, Parsed: 1, Malformed: 1}, errors.New("database cannot be opened")
	}})
	r := sc.Scan(context.Background())
	ar := r.Agents[0]
	if !strings.Contains(ar.Err, path) || !strings.Contains(ar.Err, "database cannot be opened") {
		t.Errorf("the scan error does not name the file and the cause: %q", ar.Err)
	}
	if ar.Skipped != 1 {
		t.Errorf("skipped = %d, want the one unreadable record", ar.Skipped)
	}
	if got := prompts(t, st); strings.Join(got, ",") != "from the summary" {
		t.Errorf("events read before the failure were dropped: %v", got)
	}
	stats, err := st.FormatStats()
	if err != nil {
		t.Fatal(err)
	}
	if !stats["fake"].Warns() {
		t.Errorf("no persistent format warning for an unreadable source: %+v", stats["fake"])
	}
	// Unchanged, it is read again: the error is reported while it lasts.
	if r := sc.Scan(context.Background()); !strings.Contains(r.Agents[0].Err, path) || reads.Load() != 2 {
		t.Errorf("a failed source was not retried on the next scan (%d reads): %+v", reads.Load(), r.Agents[0])
	}
}

// A source whose own file does not exist yet but whose companion does (a
// conversation known only from a summary) is still read; one with neither
// is forgotten.
func TestWholeSourceWithOnlyItsCompanionIsReadAndForgottenWhenBothGo(t *testing.T) {
	st, path, also := setupWhole(t)
	write(t, also, "summary", false)
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: also, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		return []agent.Event{prompt("k", "listed")}, agent.FormatStats{Lines: 1, Parsed: 1}, nil
	}})
	scan(t, sc)
	if got := prompts(t, st); len(got) != 1 {
		t.Fatalf("a source known only from its companion was not read: %v", got)
	}
	os.Remove(also)
	if r := scan(t, sc); r.Agents[0].Read != 1 {
		t.Errorf("a source whose files are all gone did not count as a change: %+v", r)
	}
	if got := prompts(t, st); len(got) != 0 {
		t.Errorf("rows of a vanished source remain: %v", got)
	}
}

// A read that collided with the agent's own write (agent.ErrRetry) is not a
// failure: what is stored stays as it was, no error or warning appears, and
// the source is read again on the next scan.
func TestWholeSourceRetryLeavesStoredRowsAndReadsAgain(t *testing.T) {
	st, path, wal := setupWhole(t)
	write(t, path, "db", false)
	retry := false
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: wal, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		if retry {
			return nil, agent.FormatStats{}, fmt.Errorf("copying: %w", agent.ErrRetry)
		}
		return []agent.Event{prompt("k", "kept")}, agent.FormatStats{Lines: 1, Parsed: 1}, nil
	}})
	scan(t, sc)
	retry = true
	write(t, wal, "frames", false)
	r := sc.Scan(context.Background())
	if r.Agents[0].Err != "" || r.Agents[0].Skipped != 0 {
		t.Errorf("a collided read is reported: %+v", r.Agents[0])
	}
	if got := prompts(t, st); strings.Join(got, ",") != "kept" {
		t.Errorf("a collided read replaced the stored rows: %v", got)
	}
	if stats, _ := st.FormatStats(); stats["fake"].Warns() || stats["fake"].Parsed != 1 {
		t.Errorf("a collided read changed the diagnostics: %+v", stats["fake"])
	}
	retry = false
	scan(t, sc)
	if reads.Load() != 3 {
		t.Errorf("a collided source was not read again on the next scan (%d reads)", reads.Load())
	}
}

func TestWholeSourceDetectsReplacedCompanionBehindNewerDatabase(t *testing.T) {
	st, path, wal := setupWhole(t)
	write(t, path, "db", false)
	write(t, wal, "old", false)
	stamp := time.Now().Add(-time.Minute)
	if err := os.Chtimes(wal, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: wal, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		b, err := os.ReadFile(wal)
		return []agent.Event{prompt("k", string(b))}, agent.FormatStats{Lines: 1, Parsed: 1}, err
	}})
	scan(t, sc)
	write(t, wal+".new", "new", false)
	if err := os.Chtimes(wal+".new", stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(wal+".new", wal); err != nil {
		t.Fatal(err)
	}
	scan(t, sc)
	scan(t, sc)
	if got := prompts(t, st); strings.Join(got, ",") != "new" || reads.Load() != 2 {
		t.Fatalf("prompts %v after %d reads, want new after 2 reads", got, reads.Load())
	}
}

func TestWholeSourceDetectsInPlaceCompanionRewrite(t *testing.T) {
	st, path, wal := setupWhole(t)
	write(t, path, "db", false)
	var reads atomic.Int64
	sc := New(st, wholeFake{path: path, also: wal, reads: &reads, read: func() ([]agent.Event, agent.FormatStats, error) {
		b, err := os.ReadFile(wal)
		return []agent.Event{prompt("k", string(b))}, agent.FormatStats{Lines: 1, Parsed: 1}, err
	}})
	stamp := time.Now().Add(-time.Hour)
	for _, value := range []string{"old", "new"} {
		writeWithRestoredTime(t, wal, value, stamp)
		scan(t, sc)
		scan(t, sc)
	}
	if got := prompts(t, st); strings.Join(got, ",") != "new" || reads.Load() != 2 {
		t.Fatalf("prompts %v after %d reads, want new after 2 reads", got, reads.Load())
	}
}
