// Package sqlsnap reads an SQLite database another program keeps open in
// WAL mode, without touching that program's files with SQLite.
//
// Agents such as agy and opencode keep their databases open while they run.
// Opening them in place, even read-only, would take SQLite locks beside the
// agent's and use its shared-memory index; a lock the agent holds
// exclusively would make the read fail. So a database is read from a private
// copy: the file and its write-ahead log are only ever read with plain file
// reads, and the copy is what SQLite opens.
package sqlsnap

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// Attempts bounds how often a copy is retried when the agent wrote during
// it.
const Attempts = 3

// Backoff is the pause before another copy attempt, so the agent can finish
// the write the last one collided with.
var Backoff = 25 * time.Millisecond

// ErrChanging is a database the agent kept writing through every copy
// attempt: a collision with the agent's work, not a fault in the data
// (agent.ErrRetry).
var ErrChanging = fmt.Errorf("the database kept changing while it was copied: %w", agent.ErrRetry)

// AfterCopy runs after each copy, before the files are looked at again; a
// test makes the agent "write" there.
var AfterCopy = func(path string) {}

// Stamp describes the database, its write-ahead log and any additional
// watched files. Keep their identities as well as sizes and timestamps:
// restoring a backup can preserve both size and modification time.
type Stamp struct {
	files []os.FileInfo
}

// Stat requires the main database. A missing log or optional file is
// represented by nil, so its appearance or disappearance changes the stamp.
func Stat(db string, also ...string) (Stamp, error) {
	paths := append([]string{db, db + "-wal"}, also...)
	files := make([]os.FileInfo, len(paths))
	for i, path := range paths {
		info, err := os.Stat(path)
		if i > 0 && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Stamp{}, err
		}
		files[i] = info
	}
	return Stamp{files}, nil
}

// Equal reports whether both observations describe the same unchanged files.
func (s Stamp) Equal(other Stamp) bool {
	return len(s.files) > 0 && slices.EqualFunc(s.files, other.files, func(a, b os.FileInfo) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
	})
}

// Open copies the database at db and its write-ahead log into a private
// directory and opens the copy read-only. The log is copied first: if the
// agent checkpoints between the two copies, the database copy already holds
// what the log copy carries, and replaying it again is harmless. A copy
// during which either file, or any of the also files, changed is taken
// again; the also files are only watched, not copied. After Attempts tries
// the error wraps agent.ErrRetry. closeFn closes the database and removes
// the copy.
func Open(db string, also ...string) (conn *sql.DB, closeFn func(), err error) {
	dir, err := os.MkdirTemp("", "hivemind-sqlsnap-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	dst := filepath.Join(dir, "copy.db")
	for attempt := range Attempts {
		if attempt > 0 {
			time.Sleep(Backoff)
		}
		os.Remove(dst + "-wal")
		before, err := Stat(db, also...)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if before.files[1] != nil {
			if err := copyFile(db+"-wal", dst+"-wal"); err != nil {
				cleanup()
				return nil, nil, err
			}
		}
		if err := copyFile(db, dst); err != nil {
			cleanup()
			return nil, nil, err
		}
		AfterCopy(db)
		after, err := Stat(db, also...)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if before.Equal(after) {
			conn, err := sql.Open("sqlite", "file:"+(&url.URL{Path: dst}).EscapedPath()+"?_pragma=query_only(1)")
			if err != nil {
				cleanup()
				return nil, nil, err
			}
			conn.SetMaxOpenConns(1)
			if err := conn.Ping(); err != nil {
				conn.Close()
				cleanup()
				return nil, nil, err
			}
			return conn, func() { conn.Close(); cleanup() }, nil
		}
	}
	cleanup()
	return nil, nil, ErrChanging
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
