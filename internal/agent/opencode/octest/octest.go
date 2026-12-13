// Package octest builds synthetic opencode v2 databases for tests: the
// session_v2, session_message and session_part columns observed in opencode
// v2.5.0, with made-up ids, paths and text. No real session is copied. The
// v1 tables opencode leaves behind after its migration are written too, with
// a decoy row, so readers can show they ignore them.
package octest

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// V2Schema is the part of opencode v2's schema Hivemind reads, with the
// columns it does not read kept so the fixture looks like the real file.
const V2Schema = "CREATE TABLE IF NOT EXISTS session_v2 (id text PRIMARY KEY, project_id text, parent_id text, fork_session_id text, " +
	"slug text, directory text, title text, version text, tokens_input integer, tokens_output integer, tokens_reasoning integer, " +
	"tokens_cache_read integer, tokens_cache_write integer, cost real, agent text, model text, time_created integer, " +
	"time_updated integer, time_busy integer, time_idle integer, idle_outcome text, time_archived integer);" +
	"CREATE TABLE IF NOT EXISTS session_message (id text PRIMARY KEY, session_id text NOT NULL, type text NOT NULL, seq integer NOT NULL, " +
	"time_created integer, time_updated integer, data text);" +
	"CREATE TABLE IF NOT EXISTS session_part (message_id text NOT NULL, session_id text NOT NULL, ordinal integer NOT NULL, type text, " +
	"call_id text, time_created integer, time_updated integer, data text, PRIMARY KEY (message_id, ordinal))"

// V1Schema is the v1 tables opencode keeps in the file after migrating
// them, no longer updated.
const V1Schema = "CREATE TABLE IF NOT EXISTS session (id text PRIMARY KEY, project_id text, parent_id text, slug text, directory text, " +
	"title text, version text, time_created integer, time_updated integer);" +
	"CREATE TABLE IF NOT EXISTS message (id text PRIMARY KEY, session_id text, time_created integer, time_updated integer, data text);" +
	"CREATE TABLE IF NOT EXISTS part (id text PRIMARY KEY, message_id text, session_id text, time_created integer, time_updated integer, data text)"

// Session is one v2 session as the fixture writes it. An empty Title is
// written as NULL, as opencode leaves a session it has not titled yet.
type Session struct {
	ID, ParentID, Slug, Directory, Title string
	Archived                             bool
	Created, Updated                     time.Time
	Messages                             []Message
}

// Message is one session_message row. Data, when set, is written as is;
// otherwise a user message gets {"text":Text} and an assistant message its
// model and tokens.
type Message struct {
	ID, Type        string
	Seq             int64
	At              time.Time
	Text            string
	Model, Provider string
	Tokens          Tokens
	Data            json.RawMessage
	Parts           []Part
}

// Tokens is an assistant message's token counts.
type Tokens struct {
	Input, Output, Reasoning, CacheRead, CacheWrite int64
}

// Part is one session_part row of its message.
type Part struct {
	Ordinal      int64
	Type, CallID string
	At           time.Time
	Data         json.RawMessage
}

// Path is the database file opencode keeps in dir.
func Path(dir string) string { return filepath.Join(dir, "opencode.db") }

// Open opens the fixture database in dir in WAL mode, as opencode keeps it.
func Open(t testing.TB, dir string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+Path(dir)+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	return db
}

// Exec runs one statement or fails the test.
func Exec(t testing.TB, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// BuildDB writes opencode.db in dir holding these sessions, v1 tables with
// a decoy row beside them, left checkpointed and closed, and returns its
// path.
func BuildDB(t testing.TB, dir string, sessions ...Session) string {
	t.Helper()
	db := Open(t, dir)
	defer db.Close()
	Exec(t, db, V1Schema)
	Exec(t, db, "INSERT OR IGNORE INTO session(id,slug,directory,title,time_created,time_updated) VALUES('ses_v1','old-v1','/work/v1','v1 decoy',1,1)")
	Exec(t, db, V2Schema)
	insert(t, db, sessions)
	return Path(dir)
}

// BuildV1DB writes opencode.db in dir with only the v1 tables, as opencode 1
// left it, and returns its path.
func BuildV1DB(t testing.TB, dir string) string {
	t.Helper()
	db := Open(t, dir)
	defer db.Close()
	Exec(t, db, V1Schema)
	Exec(t, db, "INSERT INTO session(id,slug,directory,title,time_created,time_updated) VALUES('ses_v1','old-v1','/work/v1','v1 decoy',1,1)")
	return Path(dir)
}

// WALOnly writes these sessions into opencode.db in dir (creating the v2
// tables if needed) with checkpointing off, and keeps the writer open until
// the test ends, so the rows exist only in opencode.db-wal, as opencode
// leaves its recent writes.
func WALOnly(t testing.TB, dir string, sessions ...Session) {
	t.Helper()
	db := Open(t, dir)
	t.Cleanup(func() { db.Close() })
	Exec(t, db, "PRAGMA wal_autocheckpoint=0")
	Exec(t, db, V2Schema)
	insert(t, db, sessions)
}

func insert(t testing.TB, db *sql.DB, sessions []Session) {
	t.Helper()
	for _, s := range sessions {
		var archived any
		if s.Archived {
			archived = ms(s.Updated)
		}
		Exec(t, db, "INSERT INTO session_v2(id,project_id,parent_id,slug,directory,title,version,time_created,time_updated,time_archived) VALUES(?,?,?,?,?,?,?,?,?,?)",
			s.ID, "prj_1", null(s.ParentID), s.Slug, s.Directory, null(s.Title), "2.5.0", ms(s.Created), ms(s.Updated), archived)
		for _, m := range s.Messages {
			Exec(t, db, "INSERT INTO session_message(id,session_id,type,seq,time_created,time_updated,data) VALUES(?,?,?,?,?,?,?)",
				m.ID, s.ID, m.Type, m.Seq, ms(m.At), ms(m.At), string(data(m)))
			for _, p := range m.Parts {
				Exec(t, db, "INSERT INTO session_part(message_id,session_id,ordinal,type,call_id,time_created,time_updated,data) VALUES(?,?,?,?,?,?,?,?)",
					m.ID, s.ID, p.Ordinal, p.Type, null(p.CallID), ms(p.At), ms(p.At), string(p.Data))
			}
		}
	}
}

func data(m Message) json.RawMessage {
	if m.Data != nil {
		return m.Data
	}
	var v any
	switch m.Type {
	case "user":
		v = map[string]any{"text": m.Text}
	case "assistant":
		v = map[string]any{
			"model": map[string]any{"id": m.Model, "providerID": m.Provider},
			"agent": "build", "finish": "stop", "cost": 0,
			"tokens": map[string]any{"input": m.Tokens.Input, "output": m.Tokens.Output, "reasoning": m.Tokens.Reasoning,
				"cache": map[string]any{"read": m.Tokens.CacheRead, "write": m.Tokens.CacheWrite}},
		}
	default:
		v = map[string]any{}
	}
	b, _ := json.Marshal(v)
	return b
}

// ms is t in Unix milliseconds, as opencode stores times.
func ms(t time.Time) int64 { return t.UnixMilli() }

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Tool parts exactly as opencode v2.5.0 wrote them (a sandbox run in a
// scratch folder, 2026-12-09): a write, an edit of the same file and a
// shell call. Two things were replaced, nothing else: the owner and group
// in the shell call's ls output (now "user"), and the scratch folder the
// calls ran in, in the write and edit inputs (now /work/proj2).
const (
	RealWrite = `{"type":"tool","id":"call_f2d966510b764bedbd0a5f06","name":"write","executed":false,"state":{"status":"completed","input":{"content":"hello","path":"/work/proj2/notes.txt"},"content":[{"type":"text","text":"Created file successfully: notes.txt"}],"metadata":{"truncated":false}},"time":{"created":1796813054168,"ran":1796813054177,"completed":1796813054184}}`
	RealEdit  = `{"type":"tool","id":"call_76b4d0543a664ffb8e9bbf43","name":"edit","executed":false,"state":{"status":"completed","input":{"path":"/work/proj2/notes.txt","oldString":"hello","newString":"goodbye"},"content":[{"type":"text","text":"Edited notes.txt (1 replacement)"}],"metadata":{"files":[{"file":"notes.txt","patch":"Index: notes.txt\n===================================================================\n--- notes.txt\n+++ notes.txt\n@@ -1,1 +1,1 @@\n-hello\n\\ No newline at end of file\n+goodbye\n\\ No newline at end of file\n","status":"modified","additions":1,"deletions":1}],"truncated":false}},"time":{"created":1796813054852,"ran":1796813054855,"completed":1796813054861}}`
	RealShell = `{"type":"tool","id":"call_184f06db032c43c6b3b4c8bb","name":"shell","executed":false,"state":{"status":"completed","input":{"command":"ls -la"},"content":[{"type":"text","text":"total 8\ndrwxr-xr-x. 2 user user   23 Dec  9 11:44 .\ndrwxr-xr-x. 8 user user 4096 Dec  9 11:44 ..\n-rw-r--r--. 1 user user    7 Dec  9 11:44 notes.txt\n"}],"metadata":{"status":"completed","truncated":false,"exit":0}},"time":{"created":1796813055238,"ran":1796813055246,"completed":1796813055321}}`
	// RealProj is the folder the real write, edit and shell calls ran in.
	RealProj = "/work/proj2"
)
