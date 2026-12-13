package antigravity

import (
	"database/sql"

	"github.com/Andr0id88/hivemind/internal/agent/sqlsnap"
)

// agy keeps its databases open in WAL mode while it runs, so a database is
// read from a private copy taken by sqlsnap: agy's files are only ever read
// with plain file reads.

// copyAttempts bounds how often a copy is retried when agy wrote during it.
const copyAttempts = sqlsnap.Attempts

// errChanging is a database agy kept writing through every copy attempt:
// a collision with agy's work, not a fault in the data (agent.ErrRetry).
var errChanging = sqlsnap.ErrChanging

// afterCopy runs after each copy, before the files are looked at again; a
// test makes agy "write" there.
var afterCopy = func(path string) {}

func init() { sqlsnap.AfterCopy = func(path string) { afterCopy(path) } }

// openSnapshot copies the database at path and its write-ahead log into a
// private directory and opens the copy; close removes the copy.
func openSnapshot(path string) (db *sql.DB, closeFn func(), err error) {
	return sqlsnap.Open(path)
}
