package opencode

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

var t0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func quickMeadow() octest.Session {
	return octest.Session{
		ID: "ses_a", Slug: "quick-meadow", Directory: "/work/repo",
		Created: t0, Updated: t0.Add(time.Minute),
		Messages: []octest.Message{
			// Written out of order: the reader sorts by seq.
			{ID: "msg_2", Type: "assistant", Seq: 2, At: t0.Add(10 * time.Second),
				Model: "local-coder", Provider: "goophy", Tokens: octest.Tokens{Input: 4966, Output: 5, Reasoning: 33},
				Parts: []octest.Part{{Ordinal: 0, Type: "text", At: t0.Add(11 * time.Second), Data: json.RawMessage(`{"text":"hallo"}`)}}},
			{ID: "msg_1", Type: "user", Seq: 1, At: t0, Text: "hei"},
		},
	}
}

func TestReadV2Sessions(t *testing.T) {
	dir := t.TempDir()
	octest.BuildDB(t, dir, quickMeadow())
	db, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Sessions) != 1 {
		t.Fatalf("sessions = %+v, want only ses_a (v1 rows are ignored)", db.Sessions)
	}
	s := db.Sessions[0]
	if s.ID != "ses_a" || s.Title != "" || s.Slug != "quick-meadow" || s.Directory != "/work/repo" || s.Archived {
		t.Errorf("session = %+v", s)
	}
	if !s.Created.Equal(t0) || !s.Updated.Equal(t0.Add(time.Minute)) {
		t.Errorf("times = %v, %v; want %v, %v", s.Created, s.Updated, t0, t0.Add(time.Minute))
	}
	if db.ByID["ses_a"] != &db.Sessions[0] {
		t.Errorf("ByID[ses_a] = %p, want the listed session", db.ByID["ses_a"])
	}
	if len(s.Messages) != 2 || s.Messages[0].ID != "msg_1" || s.Messages[1].ID != "msg_2" {
		t.Fatalf("messages = %+v, want msg_1, msg_2 in seq order", s.Messages)
	}
	user, asst := s.Messages[0], s.Messages[1]
	var u struct{ Text string }
	if err := json.Unmarshal(user.Data, &u); err != nil || u.Text != "hei" || user.Type != "user" || user.Seq != 1 || !user.At.Equal(t0) {
		t.Errorf("user message = %+v (%s), err %v", user, user.Data, err)
	}
	var a struct {
		Model  struct{ ID, ProviderID string }
		Tokens struct{ Input, Output, Reasoning int64 }
	}
	if err := json.Unmarshal(asst.Data, &a); err != nil || a.Model.ID != "local-coder" || a.Model.ProviderID != "goophy" || a.Tokens.Input != 4966 {
		t.Errorf("assistant data = %s, err %v", asst.Data, err)
	}
	if len(user.Parts) != 0 || len(asst.Parts) != 1 {
		t.Fatalf("parts = %d user, %d assistant; want 0, 1", len(user.Parts), len(asst.Parts))
	}
	p := asst.Parts[0]
	if p.Type != "text" || p.Ordinal != 0 || string(p.Data) != `{"text":"hallo"}` || !p.At.Equal(t0.Add(11*time.Second)) {
		t.Errorf("part = %+v (%s)", p, p.Data)
	}
}

// opencode keeps recent writes in opencode.db-wal; a copy of the main file
// alone misses them, so the snapshot must carry the log.
func TestReadSeesWALOnlyRows(t *testing.T) {
	dir := t.TempDir()
	octest.BuildDB(t, dir, quickMeadow())
	octest.WALOnly(t, dir, octest.Session{ID: "ses_b", Slug: "late-river", Directory: "/work/other", Title: "Fresh",
		Created: t0.Add(time.Hour), Updated: t0.Add(time.Hour),
		Messages: []octest.Message{{ID: "msg_b1", Type: "user", Seq: 1, At: t0.Add(time.Hour), Text: "ny"}}})

	if mainFileHas(t, octest.Path(dir), "ses_b") {
		t.Fatal("fixture: ses_b reached the main file; it must live only in the -wal")
	}
	db, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	b := db.ByID["ses_b"]
	if len(db.Sessions) != 2 || b == nil || b.Title != "Fresh" || len(b.Messages) != 1 || b.Messages[0].ID != "msg_b1" {
		t.Fatalf("sessions = %+v, want ses_a and ses_b with its message", db.Sessions)
	}
}

// mainFileHas copies only the database file, without its log, and reports
// whether that copy holds the session.
func mainFileHas(t *testing.T, path, id string) bool {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + "-wal"); err != nil {
		t.Fatalf("fixture has no -wal: %v", err)
	}
	cp := filepath.Join(t.TempDir(), "main-only.db")
	if err := os.WriteFile(cp, src, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+cp)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow("SELECT count(*) FROM session_v2 WHERE id = ?", id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n > 0
}

func TestReadV1OnlyIsErrNoSchema(t *testing.T) {
	dir := t.TempDir()
	octest.BuildV1DB(t, dir)
	db, err := Read(dir)
	if !errors.Is(err, ErrNoSchema) {
		t.Fatalf("Read = %+v, %v; want ErrNoSchema", db, err)
	}
}

func TestReadMissingDirIsEmpty(t *testing.T) {
	db, err := Read(filepath.Join(t.TempDir(), "no-opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if db == nil || len(db.Sessions) != 0 || len(db.ByID) != 0 {
		t.Errorf("Read = %+v, want an empty DB", db)
	}
}
