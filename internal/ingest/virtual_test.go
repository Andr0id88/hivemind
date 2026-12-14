package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

// shared is an adapter whose sessions all live in one database file: each
// is a source of its own, addressed as db#session. list decides, per scan,
// which sessions are listed and whether listing failed.
type shared struct {
	db   string
	list func() ([]string, error)
}

func (f shared) SessionDatabase() string           { return f.db }
func (f shared) ID() string                        { return "fake" }
func (f shared) Name() string                      { return "Fake" }
func (f shared) Probe(context.Context) agent.Probe { return agent.Probe{Found: true} }
func (f shared) Sources() ([]agent.Source, error) {
	ids, err := f.list()
	var out []agent.Source
	for _, id := range ids {
		out = append(out, agent.Source{Path: agent.SessionPath(f.db, id), Also: []string{f.db, f.db + "-wal"},
			Read: func() ([]agent.Event, agent.FormatStats, error) {
				return []agent.Event{agent.Usage{Agent: "fake", Key: id, Session: id, At: time.Now(), Input: 7}},
					agent.FormatStats{Lines: 1, Parsed: 1, UsageRecords: 1}, nil
			}})
	}
	return out, err
}

func sharedSetup(t *testing.T) (*store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	db := filepath.Join(dir, "opencode.db")
	write(t, db, "sqlite", false)
	return st, db
}

func TestReindexUnchangedSessionWithOldToolHistory(t *testing.T) {
	st, db := sharedSetup(t)
	path := agent.SessionPath(db, "ses_x")
	sc := New(st)
	src := agent.Source{Path: path, Read: func() ([]agent.Event, agent.FormatStats, error) {
		return nil, agent.FormatStats{}, nil
	}}
	if _, _, err := sc.whole(src, "opencode"); err != nil {
		t.Fatal(err)
	}
	old, _, err := st.File(path)
	if err != nil {
		t.Fatal(err)
	}
	old.ParserRevision = 1 // Older adapters indexed running tools as completed writes.
	pending := agent.FileWrite{Agent: "opencode", Session: "ses_x", Key: "call", Path: "/repo/pending.go"}
	if err := st.Apply(path, old, []agent.Event{pending}); err != nil {
		t.Fatal(err)
	}
	for _, wantRead := range []bool{true, false} {
		if read, _, err := sc.whole(src, "opencode"); err != nil || read != wantRead {
			t.Fatalf("reindex read = %v, want %v, error %v", read, wantRead, err)
		}
	}
	if writes, err := st.SessionWrites("opencode", "ses_x"); err != nil || len(writes) != 0 {
		t.Fatalf("pending write survived refresh: %v, %v", writes, err)
	}
}

func TestVirtualSourceNotResetWhileDBExists(t *testing.T) {
	st, db := sharedSetup(t)
	ids, listErr := []string{"ses_x"}, error(nil)
	sc := New(st, shared{db: db, list: func() ([]string, error) { return ids, listErr }})
	sc.Scan(context.Background())
	if got := total(t, st); got != 7 {
		t.Fatalf("first scan stored %d, want 7", got)
	}
	// The database was busy: listing failed and named no session.
	ids, listErr = nil, agent.ErrRetry
	if r := sc.Scan(context.Background()); r.Removed != 0 {
		t.Errorf("removed = %d after a failed listing, want 0", r.Removed)
	}
	if got := total(t, st); got != 7 {
		t.Errorf("rows of a session in a database that still exists were dropped: %d", got)
	}
}

func TestVirtualSourceResetWhenSessionGone(t *testing.T) {
	st, db := sharedSetup(t)
	ids := []string{"ses_x", "ses_y"}
	sc := New(st, shared{db: db, list: func() ([]string, error) { return ids, nil }})
	sc.Scan(context.Background())
	if got := total(t, st); got != 14 {
		t.Fatalf("first scan stored %d, want 14", got)
	}
	// The database is still there, read fine, and ses_x was deleted from it.
	ids = []string{"ses_y"}
	if r := sc.Scan(context.Background()); r.Removed != 1 {
		t.Errorf("removed = %d, want 1", r.Removed)
	}
	if got := total(t, st); got != 7 {
		t.Errorf("rows of a deleted session remain: total %d, want 7", got)
	}
}

func TestVirtualSourceResetWhenDBGone(t *testing.T) {
	st, db := sharedSetup(t)
	ids, listErr := []string{"ses_x"}, error(nil)
	sc := New(st, shared{db: db, list: func() ([]string, error) { return ids, listErr }})
	sc.Scan(context.Background())
	os.Remove(db)
	ids, listErr = nil, os.ErrNotExist
	if r := sc.Scan(context.Background()); r.Removed != 1 {
		t.Errorf("removed = %d after the database was deleted, want 1", r.Removed)
	}
	if got := total(t, st); got != 0 {
		t.Errorf("rows of a deleted database remain: %d", got)
	}
}

func TestVirtualSourceInodeIsTheDatabases(t *testing.T) {
	st, db := sharedSetup(t)
	sc := New(st, shared{db: db, list: func() ([]string, error) { return []string{"ses_x"}, nil }})
	sc.Scan(context.Background())
	info, err := os.Stat(db)
	if err != nil {
		t.Fatal(err)
	}
	prev, known, err := st.File(agent.SessionPath(db, "ses_x"))
	if err != nil || !known {
		t.Fatalf("session not known: %v", err)
	}
	if want := info.Sys().(*syscall.Stat_t).Ino; prev.Inode != want {
		t.Errorf("inode = %d, want the database's %d", prev.Inode, want)
	}
	if r := sc.Scan(context.Background()); r.Agents[0].Read != 0 {
		t.Errorf("an unchanged database was read again: %+v", r.Agents[0])
	}
}

// A listing that collided with the agent's own write (agent.ErrRetry) says
// nothing about the data and is not reported (agent.ErrRetry's contract);
// any other listing failure is.
func TestListingRetryIsNotReported(t *testing.T) {
	st, db := sharedSetup(t)
	ids, listErr := []string{"ses_x"}, error(nil)
	sc := New(st, shared{db: db, list: func() ([]string, error) { return ids, listErr }})
	sc.Scan(context.Background())
	listErr = fmt.Errorf("copying %s: %w", db, agent.ErrRetry)
	if r := sc.Scan(context.Background()); r.Agents[0].Err != "" {
		t.Errorf("a busy listing is reported: %q", r.Agents[0].Err)
	}
	ids, listErr = nil, errors.New("file is not a database")
	if r := sc.Scan(context.Background()); r.Agents[0].Err != "file is not a database" {
		t.Errorf("a failed listing reports %q", r.Agents[0].Err)
	}
	if got := total(t, st); got != 7 {
		t.Errorf("rows dropped after failed listings: %d", got)
	}
}

func TestVirtualSourceCleanupIsScopedToItsDatabase(t *testing.T) {
	st, db := sharedSetup(t)
	other := filepath.Join(t.TempDir(), "opencode.db")
	write(t, other, "other", false)
	removed := []string{"ses_x"}
	var failure error
	first := shared{db: db, list: func() ([]string, error) { return removed, nil }}
	second := shared{db: other, list: func() ([]string, error) {
		if failure != nil {
			return nil, failure
		}
		return []string{"ses_y"}, nil
	}}
	New(st, first, second).Scan(context.Background())
	if got := total(t, st); got != 14 {
		t.Fatalf("initial usage = %d", got)
	}
	removed = nil
	failure = errors.New("unreadable second database")
	rep := New(st, first, second).Scan(context.Background())
	if rep.Removed != 1 || rep.Agents[0].Err != "" || rep.Agents[1].Err != failure.Error() {
		t.Errorf("expected one deletion and one failed listing: %+v", rep)
	}
	// A scan without the second adapter also has no authority to evict its rows.
	if rep := New(st, first).Scan(context.Background()); rep.Removed != 0 {
		t.Errorf("unrelated scan pruned %d sources", rep.Removed)
	}
	if got := total(t, st); got != 7 {
		t.Errorf("usage = %d, want only the second database's rows", got)
	}
}

func TestVirtualSourceReindexesReplacedWAL(t *testing.T) {
	st, db := sharedSetup(t)
	wal := db + "-wal"
	at := time.Unix(123456, 0)
	for _, p := range []string{wal, wal + ".new"} {
		write(t, p, "log", false)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	sc := New(st, shared{db: db, list: func() ([]string, error) { return []string{"ses_x"}, nil }})
	sc.Scan(context.Background())
	if err := os.Rename(wal+".new", wal); err != nil {
		t.Fatal(err)
	}
	if rep := sc.Scan(context.Background()); rep.Agents[0].Read != 1 {
		t.Fatalf("session skipped after WAL replacement: %+v", rep)
	}
	if rep := sc.Scan(context.Background()); rep.Agents[0].Read != 0 {
		t.Fatalf("unchanged WAL triggered a reread: %+v", rep)
	}
}
