// Package opencode reads opencode v2's session database. opencode keeps
// opencode.db open in WAL mode with its recent writes in opencode.db-wal, so
// the database is read from a private copy of both (sqlsnap), never opened
// or written in place. Only the v2 tables (session_v2, session_message,
// session_part) are read; the v1 tables opencode leaves behind after
// migrating them are not updated and are ignored.
package opencode

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent/sqlsnap"
)

// ErrNoSchema is a database without opencode v2's tables: opencode 1 only,
// or something else.
var ErrNoSchema = errors.New("not an opencode v2 database (no session_v2 table)")

// DB is what opencode.db holds: its sessions oldest first, and the same
// sessions by id.
type DB struct {
	Sessions []Session
	ByID     map[string]*Session
}

// Session is one session_v2 row with its messages in seq order. Title is
// empty until opencode titles the session.
type Session struct {
	ID, ParentID, Slug, Directory, Title string
	Archived                             bool
	Created, Updated                     time.Time
	Messages                             []Message
}

// Message is one session_message row: Type is user, assistant, idle and so
// on; Data is its JSON as opencode wrote it.
type Message struct {
	ID, Type string
	Seq      int64
	At       time.Time
	Data     json.RawMessage
	Parts    []Part
}

// Part is one session_part row of a message, in ordinal order: text and
// tool calls.
type Part struct {
	Ordinal      int64
	Type, CallID string
	At           time.Time
	Data         json.RawMessage
}

// Path is opencode's database in its data folder.
func Path(dataDir string) string { return filepath.Join(dataDir, "opencode.db") }

// Read reads opencode.db in dataDir. A folder or database that does not
// exist is opencode never having run: an empty DB, no error. A database
// without the v2 tables is ErrNoSchema; one opencode kept writing through
// every copy attempt wraps agent.ErrRetry.
func Read(dataDir string) (*DB, error) {
	out := &DB{ByID: map[string]*Session{}}
	path := Path(dataDir)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	db, closeDB, err := sqlsnap.Open(path)
	if err != nil {
		return nil, err
	}
	defer closeDB()
	if err := checkSchema(db); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := read(db, out); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

func checkSchema(db *sql.DB) error {
	for _, table := range []string{"session_v2", "session_message", "session_part"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("%w: missing %s", ErrNoSchema, table)
		}
	}
	return nil
}

func read(db *sql.DB, out *DB) error {
	rows, err := db.Query(`SELECT id, COALESCE(parent_id, ''), COALESCE(slug, ''), COALESCE(directory, ''), COALESCE(title, ''),
		COALESCE(time_archived, 0) > 0, COALESCE(time_created, 0), COALESCE(time_updated, 0)
		FROM session_v2 ORDER BY time_created, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	index := map[string]int{}
	for rows.Next() {
		var s Session
		var created, updated int64
		if err := rows.Scan(&s.ID, &s.ParentID, &s.Slug, &s.Directory, &s.Title, &s.Archived, &created, &updated); err != nil {
			return err
		}
		s.Created, s.Updated = millis(created), millis(updated)
		index[s.ID] = len(out.Sessions)
		out.Sessions = append(out.Sessions, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	type at struct{ session, message int }
	messages := map[string]at{}
	rows, err = db.Query(`SELECT id, session_id, type, seq, COALESCE(time_created, 0), data
		FROM session_message ORDER BY session_id, seq, id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m Message
		var session string
		var created int64
		var data []byte
		if err := rows.Scan(&m.ID, &session, &m.Type, &m.Seq, &created, &data); err != nil {
			return err
		}
		i, ok := index[session]
		if !ok {
			continue // a message of no session: nothing to attach it to
		}
		m.At, m.Data = millis(created), json.RawMessage(data)
		messages[m.ID] = at{i, len(out.Sessions[i].Messages)}
		out.Sessions[i].Messages = append(out.Sessions[i].Messages, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	rows, err = db.Query(`SELECT message_id, ordinal, COALESCE(type, ''), COALESCE(call_id, ''), COALESCE(time_created, 0), data
		FROM session_part ORDER BY message_id, ordinal`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p Part
		var message string
		var created int64
		var data []byte
		if err := rows.Scan(&message, &p.Ordinal, &p.Type, &p.CallID, &created, &data); err != nil {
			return err
		}
		pos, ok := messages[message]
		if !ok {
			continue
		}
		p.At, p.Data = millis(created), json.RawMessage(data)
		m := &out.Sessions[pos.session].Messages[pos.message]
		m.Parts = append(m.Parts, p)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range out.Sessions {
		out.ByID[out.Sessions[i].ID] = &out.Sessions[i]
	}
	return nil
}

// millis converts opencode's Unix milliseconds; 0 is no time.
func millis(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms)
}
