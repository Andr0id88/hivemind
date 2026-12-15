// Package store is Hivemind's SQLite cache of what the adapters parsed.
//
// It is disposable: every row can be rebuilt by rescanning the agents' files,
// so a schema change bumps schemaVersion and the cache starts again. Nothing
// here is the only copy of anything.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"

	_ "modernc.org/sqlite"
)

const schemaVersion = 12 // 11: parser revisions and supplementary accounting coverage; 12: known records left unread; additive from 9/10/11

const schema = `
CREATE TABLE files (
  path   TEXT PRIMARY KEY,
  inode  INTEGER NOT NULL,
  size   INTEGER NOT NULL,
  offset INTEGER NOT NULL,
  modified INTEGER NOT NULL,
  parser_revision INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE usage (
  agent TEXT NOT NULL, key TEXT NOT NULL, file TEXT NOT NULL,
  session TEXT, project TEXT, model TEXT, at INTEGER NOT NULL,
  input INTEGER, output INTEGER, cache_read INTEGER, cache_write INTEGER, cache_write_1h INTEGER DEFAULT 0, reasoning INTEGER,
  PRIMARY KEY (agent, key)
);
CREATE INDEX usage_at ON usage(at);
CREATE INDEX usage_file ON usage(file);
CREATE INDEX usage_session ON usage(agent, session, at);
CREATE TABLE quota (
  agent TEXT NOT NULL, window TEXT NOT NULL, observed_at INTEGER NOT NULL, file TEXT NOT NULL,
  used_pct REAL, resets_at INTEGER, plan TEXT, unlimited INTEGER, used INTEGER, lim INTEGER, label TEXT DEFAULT '',
  PRIMARY KEY (agent, window, observed_at)
);
CREATE INDEX quota_file ON quota(file);
CREATE TABLE prompts (
  agent TEXT NOT NULL, key TEXT NOT NULL, file TEXT NOT NULL,
  session TEXT NOT NULL, project TEXT, at INTEGER NOT NULL, text TEXT NOT NULL,
  automated INTEGER DEFAULT 0,
  PRIMARY KEY (agent, key)
);
CREATE INDEX prompts_session ON prompts(agent, session, at);
CREATE TABLE answers (agent TEXT NOT NULL, key TEXT NOT NULL, file TEXT NOT NULL, session TEXT NOT NULL, project TEXT, at INTEGER NOT NULL, text TEXT NOT NULL, PRIMARY KEY(agent,key));
CREATE INDEX answers_file ON answers(file);
CREATE INDEX answers_session ON answers(agent,session,at);
CREATE INDEX prompts_file ON prompts(file);
CREATE TABLE titles (
  agent TEXT NOT NULL, session TEXT NOT NULL, rank INTEGER NOT NULL, file TEXT NOT NULL,
  title TEXT NOT NULL,
  PRIMARY KEY (agent, session, rank)
);
CREATE INDEX titles_file ON titles(file);
CREATE TABLE commands (
  agent TEXT NOT NULL, key TEXT NOT NULL, file TEXT NOT NULL,
  session TEXT, dir TEXT, at INTEGER NOT NULL, text TEXT NOT NULL, tool TEXT,
  exit INTEGER, failed INTEGER, blocked INTEGER,
  PRIMARY KEY (agent, key)
);
CREATE INDEX commands_at ON commands(at);
CREATE INDEX commands_file ON commands(file);
CREATE TABLE file_writes (
  agent TEXT NOT NULL, key TEXT NOT NULL, file TEXT NOT NULL,
  session TEXT, path TEXT NOT NULL, at INTEGER NOT NULL, tool TEXT,
  PRIMARY KEY (agent, key)
);
CREATE INDEX file_writes_path ON file_writes(path);
CREATE INDEX file_writes_file ON file_writes(file);
`

// Store is the cache.
type Store struct{ db *sql.DB }

// FileState is how far a file has been read.
type FileState struct {
	Inode          uint64
	Size           int64
	Offset         int64
	Modified       int64
	ParserRevision int
	Diagnostics    agent.FormatStats
	// ResumeHash is supplied by incremental readers on Apply. It is checked
	// separately on growth so unchanged files cost no extra lookup.
	ResumeHash string
	// Replace atomically drops a changed/stateful file before adding its reread.
	Replace bool
}

// Open upgrades compatible caches in place and rebuilds older formats.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	s, err := open(path)
	if err != nil {
		return nil, err
	}
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		s.Close()
		return nil, err
	}
	switch v {
	case schemaVersion:
	case 11:
		err = s.installSchema(addUnread)
	case 10:
		err = s.installSchema(fromVersion10)
	case 9:
		err = s.installSchema(fromVersion9)
	default:
		if v != 0 {
			s.Close()
			for _, suffix := range []string{"", "-wal", "-shm"} {
				if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
					return nil, err
				}
			}
			if s, err = open(path); err != nil {
				return nil, err
			}
		}
		err = s.installSchema(schema + formatSchema)
	}
	if err == nil {
		// The optional resume hashes and indexes also work with existing caches and older readers.
		// Install them on writable opens without forcing a full rescan.
		_, err = s.db.Exec(`
            CREATE TABLE IF NOT EXISTS file_resume (path TEXT PRIMARY KEY, offset INTEGER NOT NULL, hash TEXT NOT NULL);
            CREATE INDEX IF NOT EXISTS usage_agent_at ON usage(agent,at);
            CREATE INDEX IF NOT EXISTS prompts_agent_at ON prompts(agent,at);
            CREATE INDEX IF NOT EXISTS file_writes_session ON file_writes(agent,session,at,key);`)
	}
	if err != nil {
		s.Close()
		return nil, fmt.Errorf("initializing cache schema: %w", err)
	}
	return s, nil
}

// Update the tables and their version in one transaction, including the
// initial creation. A failed migration keeps the previous cache usable.
func (s *Store) installSchema(statements string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(statements + fmt.Sprintf("PRAGMA user_version = %d;", schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// ErrOtherSchema is a cache made by another version of Hivemind.
var ErrOtherSchema = errors.New("the cache is from another version")

// OpenReadOnly opens an existing cache only to read it: it creates,
// migrates, chmods and writes nothing, and refuses a cache from another
// schema rather than rebuild it. For a reader run so often (a status bar)
// that it must never change what the app has open.
func OpenReadOnly(path string) (*Store, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		s.Close()
		return nil, err
	}
	if v != schemaVersion {
		s.Close()
		return nil, ErrOtherSchema
	}
	return s, nil
}

func open(path string) (*Store, error) {
	// The cache holds prompt text. SQLite creates its files 0644 and gives
	// the WAL and SHM files the database's mode, so the database is created
	// private first and an existing one is tightened.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.Chmod(p, 0o600); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
	}
	// busy_timeout: the app and `hive status` may scan at the same moment.
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &Store{db: db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

// File returns how far path has been read.
func (s *Store) File(path string) (FileState, bool, error) {
	var f FileState
	err := s.db.QueryRow(`SELECT f.inode,f.size,f.offset,f.modified,f.parser_revision,COALESCE(d.agent,''),COALESCE(d.lines,0),COALESCE(d.parsed,0),COALESCE(d.malformed,0),COALESCE(d.oversized,0),COALESCE(d.unknown,0),COALESCE(d.unreadable_shape,0),COALESCE(d.had_activity,0),COALESCE(d.zero_after_prior,0),COALESCE(d.usage_records,0),COALESCE(d.supplementary_records,0),COALESCE(d.missing_accounting,0),COALESCE(d.unread,0) FROM files f LEFT JOIN file_diagnostics d ON d.file=f.path WHERE f.path=?`, path).Scan(&f.Inode, &f.Size, &f.Offset, &f.Modified, &f.ParserRevision, &f.Diagnostics.Agent, &f.Diagnostics.Lines, &f.Diagnostics.Parsed, &f.Diagnostics.Malformed, &f.Diagnostics.Oversized, &f.Diagnostics.Unknown, &f.Diagnostics.UnreadableShape, &f.Diagnostics.HadActivity, &f.Diagnostics.ZeroAfterPrior, &f.Diagnostics.UsageRecords, &f.Diagnostics.SupplementaryRecords, &f.Diagnostics.MissingAccounting, &f.Diagnostics.Unread)
	if errors.Is(err, sql.ErrNoRows) {
		return f, false, nil
	}
	return f, err == nil, err
}

// CanResume verifies the bytes that an incremental read would skip. Older
// caches have no hash, so their first change requires one complete read.
func (s *Store) CanResume(path string, offset int64, digest string) (bool, error) {
	var ok bool
	err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM file_resume WHERE path=? AND offset=? AND hash=?)", path, offset, digest).Scan(&ok)
	return ok, err
}

func unixMilli(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

func fromMilli(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// Files lists every file the cache has read.
func (s *Store) Files() ([]string, error) {
	rows, err := s.db.Query(`SELECT path FROM files`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
