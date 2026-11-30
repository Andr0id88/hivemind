package store

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"path/filepath"
	"testing"
	"time"
)

func TestFormatMigrationRetainsOffsetsEventsAndPriorActivity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	e = s.Apply("rollout", FileState{Inode: 42, Size: 20, Offset: 20}, []agent.Event{agent.Usage{Agent: "codex", Key: "old", Session: "s", At: time.Now(), Input: 40}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`DROP TABLE file_diagnostics; ALTER TABLE files DROP COLUMN modified; ALTER TABLE files DROP COLUMN parser_revision; PRAGMA user_version=9`); e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	f, ok, e := s.File("rollout")
	if e != nil || !ok || f.Offset != 20 || f.Inode != 42 || !f.Diagnostics.HadActivity || f.Diagnostics.Parsed != 1 {
		t.Fatal(f, ok, e)
	}
	stats, e := s.FormatStats()
	if e != nil || stats["codex"].Warns() {
		t.Fatal(stats, e)
	}
}
func TestFormatAndReplacementRollbackTogether(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "cache.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	original := FileState{Inode: 1, Size: 10, Offset: 10, Diagnostics: agent.FormatStats{Agent: "codex", Lines: 1, Unknown: 1}}
	if e = s.Apply("f", original, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`CREATE TRIGGER fail_format BEFORE INSERT ON file_diagnostics BEGIN SELECT RAISE(ABORT,'fixture disk failure'); END;`); e != nil {
		t.Fatal(e)
	}
	next := FileState{Inode: 2, Size: 20, Offset: 20, Replace: true, Diagnostics: agent.FormatStats{Agent: "codex", Lines: 2, Parsed: 2}}
	if e = s.Apply("f", next, []agent.Event{agent.Usage{Agent: "codex", Key: "new", At: time.Now(), Input: 9}}); e == nil {
		t.Fatal("expected rollback")
	}
	got, ok, e := s.File("f")
	if e != nil || !ok || got != original {
		t.Fatal("offset/diagnostics changed on rollback", got, e)
	}
	var rows int
	s.db.QueryRow(`SELECT COUNT(*) FROM usage`).Scan(&rows)
	if rows != 0 {
		t.Fatal("partial replacement committed")
	}
}

func TestParserRevisionMigrationPreservesCacheUntilSuccessfulReindex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := FileState{Inode: 42, Size: 100, Offset: 95, Modified: 123, ParserRevision: agent.ParserRevision, Diagnostics: agent.FormatStats{Agent: "codex", Lines: 3, Parsed: 1, Unknown: 2, HadActivity: true}}
	if err = s.Apply("fixture", old, []agent.Event{agent.Usage{Agent: "codex", Key: "old", At: time.Now(), Input: 15}}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`ALTER TABLE files DROP COLUMN parser_revision; ALTER TABLE file_diagnostics DROP COLUMN usage_records; ALTER TABLE file_diagnostics DROP COLUMN supplementary_records; ALTER TABLE file_diagnostics DROP COLUMN missing_accounting; ALTER TABLE file_diagnostics DROP COLUMN unread; PRAGMA user_version=10`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, known, err := s.File("fixture")
	old.ParserRevision = 0
	if err != nil || !known || got != old {
		t.Fatalf("migration changed baseline: %+v %v", got, err)
	}
	totals, err := s.Since("codex", time.Time{})
	if err != nil || totals.Input != 15 {
		t.Fatalf("migration discarded history: %+v %v", totals, err)
	}
	if _, err = s.db.Exec(`CREATE TRIGGER fail_format BEFORE INSERT ON file_diagnostics BEGIN SELECT RAISE(ABORT,'fixture disk failure'); END;`); err != nil {
		t.Fatal(err)
	}
	next := old
	next.ParserRevision = agent.ParserRevision
	next.Replace = true
	next.Diagnostics = agent.FormatStats{Agent: "codex", Parsed: 1, UsageRecords: 1, HadActivity: true}
	if err = s.Apply("fixture", next, []agent.Event{agent.Usage{Agent: "codex", Key: "new", At: time.Now(), Input: 20}}); err == nil {
		t.Fatal("expected failed replacement")
	}
	got, _, _ = s.File("fixture")
	totals, _ = s.Since("codex", time.Time{})
	if got != old || totals.Input != 15 {
		t.Fatal("failed reindex lost previous events/revision/diagnostics", got, totals)
	}
	if _, err = s.db.Exec(`DROP TRIGGER fail_format`); err != nil {
		t.Fatal(err)
	}
	if err = s.Apply("fixture", next, []agent.Event{agent.Usage{Agent: "codex", Key: "new", At: time.Now(), Input: 20}}); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.File("fixture")
	totals, _ = s.Since("codex", time.Time{})
	if got.ParserRevision != agent.ParserRevision || got.Diagnostics.Warns() || totals.Input != 20 {
		t.Fatal("replacement did not commit atomically", got, totals)
	}
}

func TestSupplementaryMissingCoverageAggregatesPerFile(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for name, d := range map[string]agent.FormatStats{"covered": {Agent: "codex", UsageRecords: 1}, "unsupported": {Agent: "codex", SupplementaryRecords: 1, MissingAccounting: true}} {
		if err = s.Apply(name, FileState{Diagnostics: d}, nil); err != nil {
			t.Fatal(err)
		}
	}
	stats, err := s.FormatStats()
	if err != nil || !stats["codex"].MissingAccounting || !stats["codex"].Warns() {
		t.Fatal("another file's usage hid unsupported accounting", stats, err)
	}
}

// The count of known records left unread is kept per file and summed per
// agent; a cache from before it migrates with none.
func TestUnreadRecordsAreKeptAndMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	st := FileState{Inode: 7, Size: 10, Offset: 10, Diagnostics: agent.FormatStats{Agent: "gemini", Lines: 5, Parsed: 2, Unread: 3}}
	if err = s.Apply("conv.db", st, nil); err != nil {
		t.Fatal(err)
	}
	if got, _, err := s.File("conv.db"); err != nil || got.Diagnostics.Unread != 3 {
		t.Fatalf("file = %+v %v", got, err)
	}
	if stats, err := s.FormatStats(); err != nil || stats["gemini"].Unread != 3 || stats["gemini"].Warns() {
		t.Fatalf("stats = %+v %v", stats, err)
	}
	if _, err = s.db.Exec(`ALTER TABLE file_diagnostics DROP COLUMN unread; PRAGMA user_version=11`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, ok, err := s.File("conv.db")
	if err != nil || !ok || got.Offset != 10 || got.Diagnostics.Lines != 5 || got.Diagnostics.Unread != 0 {
		t.Fatalf("after migration = %+v %v %v", got, ok, err)
	}
}
