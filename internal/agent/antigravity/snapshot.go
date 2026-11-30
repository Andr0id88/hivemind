package antigravity

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// agy keeps its databases open in WAL mode while it runs. Opening them in
// place, even read-only, would take SQLite locks beside agy's and use its
// shared-memory index; a lock agy holds exclusively would make the read
// fail. So a database is read from a private copy: the file and its
// write-ahead log are only ever read with plain file reads, and the copy is
// what SQLite opens.

// copyAttempts bounds how often a copy is retried when agy wrote during it.
const copyAttempts = 3

// copyBackoff is the pause before another copy attempt, so agy can finish
// the write the last one collided with.
var copyBackoff = 25 * time.Millisecond

// errChanging is a database agy kept writing through every copy attempt:
// a collision with agy's work, not a fault in the data (agent.ErrRetry).
var errChanging = fmt.Errorf("the database kept changing while it was copied: %w", agent.ErrRetry)

// afterCopy runs after each copy, before the files are looked at again; a
// test makes agy "write" there.
var afterCopy = func(path string) {}

type stamp struct {
	size, modified int64
	exists         bool
}

func stampOf(path string) (stamp, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return stamp{}, nil
	}
	if err != nil {
		return stamp{}, err
	}
	return stamp{info.Size(), info.ModTime().UnixNano(), true}, nil
}

// openSnapshot copies the database at path and its write-ahead log into a
// private directory and opens the copy. The log is copied first: if agy
// checkpoints between the two copies, the database copy already holds what
// the log copy carries, and replaying it again is harmless. A copy during
// which either file changed is taken again. close removes the copy.
func openSnapshot(path string) (db *sql.DB, closeFn func(), err error) {
	dir, err := os.MkdirTemp("", "hivemind-agy-")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	dst := filepath.Join(dir, "copy.db")
	for attempt := range copyAttempts {
		if attempt > 0 {
			time.Sleep(copyBackoff)
		}
		os.Remove(dst + "-wal")
		before, err := stamps(path)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if !before[0].exists {
			cleanup()
			return nil, nil, fmt.Errorf("%s: %w", path, os.ErrNotExist)
		}
		if before[1].exists {
			if err := copyFile(path+"-wal", dst+"-wal"); err != nil {
				cleanup()
				return nil, nil, err
			}
		}
		if err := copyFile(path, dst); err != nil {
			cleanup()
			return nil, nil, err
		}
		afterCopy(path)
		after, err := stamps(path)
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		if before == after {
			db, err := sql.Open("sqlite", "file:"+dst+"?_pragma=query_only(1)")
			if err != nil {
				cleanup()
				return nil, nil, err
			}
			db.SetMaxOpenConns(1)
			if err := db.Ping(); err != nil {
				db.Close()
				cleanup()
				return nil, nil, err
			}
			return db, func() { db.Close(); cleanup() }, nil
		}
	}
	cleanup()
	return nil, nil, errChanging
}

func stamps(path string) ([2]stamp, error) {
	db, err := stampOf(path)
	if err != nil {
		return [2]stamp{}, err
	}
	wal, err := stampOf(path + "-wal")
	return [2]stamp{db, wal}, err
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
