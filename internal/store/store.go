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
	"os"
	"path/filepath"
	"strings"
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
	// Replace atomically drops a changed/stateful file before adding its reread.
	Replace bool
}

// Open opens or creates the cache at path. A cache from another schema
// version is deleted and recreated.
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
	if v == schemaVersion {
		return s, nil
	}
	if v == 11 {
		if err := s.migrateUnread(); err != nil {
			s.Close()
			return nil, err
		}
		return s, nil
	}
	if v == 10 {
		if err := s.migrateParserRevision(); err != nil {
			s.Close()
			return nil, err
		}
		return s, nil
	}
	if v == 9 {
		if err := s.migrateFormat(); err != nil {
			s.Close()
			return nil, err
		}
		return s, nil
	}
	if v != 0 {
		s.Close()
		for _, suffix := range []string{"", "-wal", "-shm"} {
			os.Remove(path + suffix)
		}
		if s, err = open(path); err != nil {
			return nil, err
		}
	}
	if _, err := s.db.Exec(schema + formatSchema + fmt.Sprintf("PRAGMA user_version = %d;", schemaVersion)); err != nil {
		s.Close()
		return nil, fmt.Errorf("creating cache schema: %w", err)
	}
	return s, nil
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
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)")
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
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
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

// ResetFile forgets everything read from path, before it is read again from
// the start.
func (s *Store) ResetFile(path string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := deleteFileRows(tx, path); err != nil {
		return err
	}
	return tx.Commit()
}

// Apply stores the events read from path and how far it has now been read, in
// one transaction, so a crash never leaves rows without the offset that
// accounts for them.
func (s *Store) Apply(path string, st FileState, events []agent.Event) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if st.Replace {
		if err := deleteFileRows(tx, path); err != nil {
			return err
		}
	}
	// A later line with the same key replaces an earlier one only if it has
	// at least as much output: a streamed reply grows, it never shrinks.
	upU, err := tx.Prepare(`INSERT INTO usage (agent, key, file, session, project, model, at, input, output, cache_read, cache_write, cache_write_1h, reasoning)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT (agent, key) DO UPDATE SET
		  file=excluded.file, session=excluded.session, project=excluded.project, model=excluded.model, at=excluded.at,
		  input=excluded.input, output=excluded.output, cache_read=excluded.cache_read,
		  cache_write=excluded.cache_write, cache_write_1h=excluded.cache_write_1h, reasoning=excluded.reasoning
		WHERE excluded.output >= usage.output`)
	if err != nil {
		return err
	}
	defer upU.Close()
	upQ, err := tx.Prepare(`INSERT OR REPLACE INTO quota (agent, window, observed_at, file, used_pct, resets_at, plan, unlimited, used, lim, label)
		VALUES (?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer upQ.Close()
	upP, err := tx.Prepare(`INSERT OR REPLACE INTO prompts (agent, key, file, session, project, at, text, automated) VALUES (?,?,?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer upP.Close()
	upT, err := tx.Prepare(`INSERT OR REPLACE INTO titles (agent, session, rank, file, title) VALUES (?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer upT.Close()
	// A command is kept where it was first read: a session resumed into a
	// second file repeats its calls, and read again it keeps its result.
	upC, err := tx.Prepare(`INSERT INTO commands (agent, key, file, session, dir, at, text, tool) VALUES (?,?,?,?,?,?,?,?)
		ON CONFLICT (agent, key) DO NOTHING`)
	if err != nil {
		return err
	}
	defer upC.Close()
	// A command read with its result: the row is written once with it. Read
	// before (a session resumed into a second file), its row keeps where
	// it was first read and takes the result, as an UPDATE would.
	upCR, err := tx.Prepare(`INSERT INTO commands (agent, key, file, session, dir, at, text, tool, exit, failed, blocked) VALUES (?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT (agent, key) DO UPDATE SET exit = excluded.exit, failed = excluded.failed, blocked = excluded.blocked`)
	if err != nil {
		return err
	}
	defer upCR.Close()
	upR, err := tx.Prepare(`UPDATE commands SET exit = ?, failed = ?, blocked = ? WHERE agent = ? AND key = ?`)
	if err != nil {
		return err
	}
	defer upR.Close()
	upW, err := tx.Prepare(`INSERT INTO file_writes (agent, key, file, session, path, at, tool) VALUES (?,?,?,?,?,?,?)
		ON CONFLICT (agent, key) DO NOTHING`)
	if err != nil {
		return err
	}
	defer upW.Close()
	// A write that was refused or failed (a denied Edit, a patch that did
	// not apply) wrote nothing: its row goes.
	delW, err := tx.Prepare(`DELETE FROM file_writes WHERE agent = ? AND (key = ? OR key LIKE ? ESCAPE '\')`)
	if err != nil {
		return err
	}
	defer delW.Close()
	upA, err := tx.Prepare(`INSERT INTO answers (agent,key,file,session,project,at,text) VALUES (?,?,?,?,?,?,?) ON CONFLICT(agent,key) DO UPDATE SET text=excluded.text, at=excluded.at, project=excluded.project`)
	if err != nil {
		return err
	}
	defer upA.Close()
	b := compact(events)
	for _, e := range b.events {
		switch e := e.(type) {
		case agent.Usage:
			if _, err := upU.Exec(e.Agent, e.Key, path, e.Session, e.Project, e.Model, e.At.UnixMilli(),
				e.Input, e.Output, e.CacheRead, e.CacheWrite, e.CacheWrite1h, e.Reasoning); err != nil {
				return err
			}
		case agent.Quota:
			if _, err := upQ.Exec(e.Agent, e.Window, e.ObservedAt.UnixMilli(), path, e.UsedPct, unixMilli(e.ResetsAt),
				e.Plan, e.Unlimited, e.Used, e.Limit, e.Label); err != nil {
				return err
			}
		case agent.Answer:
			if _, err := upA.Exec(e.Agent, e.Key, path, e.Session, e.Project, e.At.UnixMilli(), agent.Cap(e.Text)); err != nil {
				return err
			}
		case agent.Prompt:
			if _, err := upP.Exec(e.Agent, e.Key, path, e.Session, e.Project, e.At.UnixMilli(), e.Text, e.Automated); err != nil {
				return err
			}
		case agent.Title:
			if _, err := upT.Exec(e.Agent, e.Session, e.Rank, path, e.Title); err != nil {
				return err
			}
		case agent.Command:
			if r, ok := b.results[rowKey{e.Agent, e.Key}]; ok {
				if _, err := upCR.Exec(e.Agent, e.Key, path, e.Session, e.Dir, e.At.UnixMilli(), agent.Cap(e.Text), e.Tool, r.Exit, r.Failed, r.Blocked); err != nil {
					return err
				}
				continue
			}
			if _, err := upC.Exec(e.Agent, e.Key, path, e.Session, e.Dir, e.At.UnixMilli(), agent.Cap(e.Text), e.Tool); err != nil {
				return err
			}
		case agent.FileWrite:
			if _, err := upW.Exec(e.Agent, e.Key, path, e.Session, e.Path, e.At.UnixMilli(), e.Tool); err != nil {
				return err
			}
		case agent.CommandResult:
			// Its command is in this batch: the row was written with the
			// last result already, and a failed one is here only to drop
			// that call's write.
			if _, merged := b.results[rowKey{e.Agent, e.Key}]; merged {
				if _, err := delW.Exec(e.Agent, e.Key, escapeLike(e.Key)+"@%"); err != nil {
					return err
				}
				continue
			}
			// A result for a call that was no command (a file read) finds
			// no row, and changes nothing.
			if _, err := upR.Exec(e.Exit, e.Failed, e.Blocked, e.Agent, e.Key); err != nil {
				return err
			}
			if e.Failed || e.Blocked {
				if _, err := delW.Exec(e.Agent, e.Key, escapeLike(e.Key)+"@%"); err != nil {
					return err
				}
			}
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO files (path, inode, size, offset, modified, parser_revision) VALUES (?,?,?,?,?,?)`,
		path, st.Inode, st.Size, st.Offset, st.Modified, st.ParserRevision); err != nil {
		return err
	}
	if err := applyFormat(tx, path, st.Diagnostics); err != nil {
		return err
	}
	return tx.Commit()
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

func scanQuotas(rows *sql.Rows, agentID string) ([]agent.Quota, error) {
	defer rows.Close()
	var out []agent.Quota
	for rows.Next() {
		q := agent.Quota{Agent: agentID}
		var obs, resets int64
		if err := rows.Scan(&q.Window, &obs, &q.UsedPct, &resets, &q.Plan, &q.Unlimited, &q.Used, &q.Limit, &q.Label); err != nil {
			return nil, err
		}
		q.ObservedAt, q.ResetsAt = fromMilli(obs), fromMilli(resets)
		out = append(out, q)
	}
	return out, rows.Err()
}

// Latest is the newest observation of each window, in the order the windows
// were first seen, keeping only windows the agent reported in its most
// recent report for that limit. A window a plan change dropped is left out
// rather than shown forever as long since reset. Each limit family is judged
// on its own: Codex reports one limit per event, so its per-model limits
// ("gpt-reserve · 7d") come in other events than its main one.
func (s *Store) Latest(agentID string) ([]agent.Quota, error) {
	rows, err := s.db.Query(`
		SELECT q.window, q.observed_at, q.used_pct, q.resets_at, q.plan, q.unlimited, q.used, q.lim,
		  -- the newest non-empty label of the window, as some events leave it out
		  COALESCE((SELECT label FROM quota x WHERE x.agent = q.agent AND x.window = q.window AND x.label <> '' ORDER BY observed_at DESC LIMIT 1), '')
		FROM quota q
		JOIN (SELECT window, MAX(observed_at) AS m, MIN(rowid) AS first FROM quota WHERE agent = ? GROUP BY window) l
		  ON q.window = l.window AND q.observed_at = l.m
		WHERE q.agent = ?
		ORDER BY l.first`, agentID, agentID)
	if err != nil {
		return nil, err
	}
	all, err := scanQuotas(rows, agentID)
	if err != nil {
		return nil, err
	}
	newest := map[string]time.Time{}
	for _, q := range all {
		if f := agent.Family(q.Window); q.ObservedAt.After(newest[f]) {
			newest[f] = q.ObservedAt
		}
	}
	var out []agent.Quota
	for _, q := range all {
		if !q.ObservedAt.Before(newest[agent.Family(q.Window)].Add(-sameReport)) {
			out = append(out, q)
		}
	}
	return out, nil
}

// sameReport is how close two observations must be to count as one report.
// The windows of one report share a timestamp; the slack covers agents that
// report them on separate lines.
const sameReport = time.Minute

// Snapshots is every observation of one window since a time, oldest first.
func (s *Store) Snapshots(agentID, window string, since time.Time) ([]agent.Quota, error) {
	rows, err := s.db.Query(`
		SELECT window, observed_at, used_pct, resets_at, plan, unlimited, used, lim, label
		FROM quota WHERE agent = ? AND window = ? AND observed_at >= ? ORDER BY observed_at`,
		agentID, window, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	return scanQuotas(rows, agentID)
}

// Day is one calendar day's tokens by agent, cache reads excluded.
type Day struct {
	Date   string           // YYYY-MM-DD in the requested location
	Tokens map[string]int64 // agent → input + output + cache writes
}

// Daily sums usage per local day since a time. Days with no usage are absent.
func (s *Store) Daily(since time.Time, loc *time.Location) ([]Day, error) {
	return s.DailyInProject(since, loc, "")
}

func (s *Store) DailyInProject(since time.Time, loc *time.Location, project string) ([]Day, error) {
	prefix := strings.TrimRight(project, "/") + "/"
	rows, err := s.db.Query(`SELECT agent, at, input + output + cache_write FROM usage WHERE at >= ?
		AND (? = '' OR project = ? OR substr(project, 1, length(?)) = ?) ORDER BY at`, since.UnixMilli(), project, project, prefix, prefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Day
	idx := map[string]int{}
	for rows.Next() {
		var a string
		var at, n int64
		if err := rows.Scan(&a, &at, &n); err != nil {
			return nil, err
		}
		d := time.UnixMilli(at).In(loc).Format(time.DateOnly)
		i, ok := idx[d]
		if !ok {
			i = len(out)
			idx[d] = i
			out = append(out, Day{Date: d, Tokens: map[string]int64{}})
		}
		out[i].Tokens[a] += n
	}
	return out, rows.Err()
}

// Totals is an agent's usage over a period.
type Totals struct {
	Input, Output, CacheRead, CacheWrite int64
	Sessions                             int
}

// Since sums one agent's usage since a time.
func (s *Store) Since(agentID string, since time.Time) (Totals, error) {
	return s.SinceInProject(agentID, since, "")
}

func (s *Store) SinceInProject(agentID string, since time.Time, project string) (Totals, error) {
	prefix := strings.TrimRight(project, "/") + "/"
	var t Totals
	err := s.db.QueryRow(`SELECT COALESCE(SUM(input),0), COALESCE(SUM(output),0), COALESCE(SUM(cache_read),0),
		COALESCE(SUM(cache_write),0), COUNT(DISTINCT session) FROM usage WHERE agent = ? AND at >= ?
		AND (? = '' OR project = ? OR substr(project, 1, length(?)) = ?)`,
		agentID, since.UnixMilli(), project, project, prefix, prefix).Scan(&t.Input, &t.Output, &t.CacheRead, &t.CacheWrite, &t.Sessions)
	return t, err
}

// TurnsSinceInProject counts the prompts a person typed to one agent since
// a time (an agent's own automated sessions are not counted), in project
// and its descendants, or everywhere when project is "".
func (s *Store) TurnsSinceInProject(agentID string, since time.Time, project string) (int, error) {
	prefix := strings.TrimRight(project, "/") + "/"
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM prompts WHERE agent = ? AND at >= ? AND COALESCE(automated, 0) = 0
		AND (? = '' OR project = ? OR substr(project, 1, length(?)) = ?)`,
		agentID, since.UnixMilli(), project, project, prefix, prefix).Scan(&n)
	return n, err
}

// Session is one session's summary, for the recent-sessions list.
type Session struct {
	Agent, ID, Project, Model string
	Last                      time.Time
	Calls                     int
	Tokens                    int64
}

// Recent lists the sessions with the latest activity.
func (s *Store) Recent(limit int) ([]Session, error) {
	return s.RecentInProject(limit, "")
}

// RecentInProject filters usage before aggregation and the recent-session limit.
func (s *Store) RecentInProject(limit int, project string) ([]Session, error) {
	prefix := strings.TrimRight(project, "/") + "/"
	rows, err := s.db.Query(`
		SELECT agent, session, MAX(project), MAX(model), MAX(at), COUNT(*), SUM(input + output + cache_write)
		FROM usage WHERE session <> '' AND (? = '' OR project = ? OR substr(project, 1, length(?)) = ?)
		GROUP BY agent, session ORDER BY MAX(at) DESC LIMIT ?`, project, project, prefix, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Session
	for rows.Next() {
		var x Session
		var last int64
		if err := rows.Scan(&x.Agent, &x.ID, &x.Project, &x.Model, &last, &x.Calls, &x.Tokens); err != nil {
			return nil, err
		}
		x.Last = fromMilli(last)
		out = append(out, x)
	}
	return out, rows.Err()
}

// SessionInfo summarises one session for the sessions list.
type SessionInfo struct {
	Agent, ID, Project, Title string
	First                     time.Time
	Last                      time.Time // last activity: the last prompt or the agent's last turn
	LastPrompt                time.Time // the last prompt typed: what tells which running process is this session
	Prompts                   int
	Automated                 bool // the agent ran it on its own (see agent.Prompt)
}

// Sessions lists sessions that have prompts, most recently active first.
// agentID "" means every agent. The title is the best-ranked one the session
// has, or empty.
func (s *Store) Sessions(agentID string, limit int) ([]SessionInfo, error) {
	return s.SessionsInProject(agentID, "", limit)
}

// SessionsInProject applies scope before the limit; sibling directories do not match.
// sessionSelect is a session as the lists show it: its last activity is
// the later of its last prompt and the agent's last turn (usage), so hours
// of work after one prompt rank by the work.
const sessionSelect = `
		SELECT p.agent, p.session, MAX(p.project), MIN(p.at),
		  MAX(MAX(p.at), COALESCE((SELECT MAX(u.at) FROM usage u WHERE u.agent = p.agent AND u.session = p.session), 0)) AS last,
		  COUNT(*), MAX(p.automated), MAX(p.at),
		  COALESCE((SELECT t.title FROM titles t WHERE t.agent = p.agent AND t.session = p.session ORDER BY t.rank DESC LIMIT 1), '')
		FROM prompts p`

func (s *Store) SessionsInProject(agentID, project string, limit int) ([]SessionInfo, error) {
	rows, err := s.db.Query(sessionSelect+` WHERE (? = '' OR p.agent = ?)
 AND (? = '' OR p.project = ? OR substr(p.project, 1, length(?)) = ?)
		GROUP BY p.agent, p.session ORDER BY last DESC LIMIT ?`, agentID, agentID, project, project, strings.TrimRight(project, "/")+"/", strings.TrimRight(project, "/")+"/", limit)
	if err != nil {
		return nil, err
	}
	return scanSessions(rows)
}

// SessionOf is one session as Sessions lists it, false when it has no
// prompts (a favourite rotated out of the agent's files).
func (s *Store) SessionOf(agentID, id string) (SessionInfo, bool, error) {
	rows, err := s.db.Query(sessionSelect+` WHERE p.agent = ? AND p.session = ? GROUP BY p.agent, p.session`, agentID, id)
	if err != nil {
		return SessionInfo{}, false, err
	}
	all, err := scanSessions(rows)
	if err != nil || len(all) == 0 {
		return SessionInfo{}, false, err
	}
	return all[0], true, nil
}

func scanSessions(rows *sql.Rows) ([]SessionInfo, error) {
	defer rows.Close()
	var out []SessionInfo
	for rows.Next() {
		var x SessionInfo
		var first, last, lastPrompt int64
		var auto int
		if err := rows.Scan(&x.Agent, &x.ID, &x.Project, &first, &last, &x.Prompts, &auto, &lastPrompt, &x.Title); err != nil {
			return nil, err
		}
		x.First, x.Last, x.LastPrompt, x.Automated = fromMilli(first), fromMilli(last), fromMilli(lastPrompt), auto != 0
		out = append(out, x)
	}
	return out, rows.Err()
}

// PromptRow is one stored prompt.
type PromptRow struct {
	Agent, Session, Project, Text string
	At                            time.Time
}

func scanPrompts(rows *sql.Rows) ([]PromptRow, error) {
	defer rows.Close()
	var out []PromptRow
	for rows.Next() {
		var x PromptRow
		var at int64
		if err := rows.Scan(&x.Agent, &x.Session, &x.Project, &at, &x.Text); err != nil {
			return nil, err
		}
		x.At = fromMilli(at)
		out = append(out, x)
	}
	return out, rows.Err()
}

// SessionPrompts is every prompt of one session, oldest first.
func (s *Store) SessionPrompts(agentID, session string) ([]PromptRow, error) {
	rows, err := s.db.Query(`SELECT agent, session, COALESCE(project,''), at, text FROM prompts
		WHERE agent = ? AND session = ? ORDER BY at`, agentID, session)
	if err != nil {
		return nil, err
	}
	return scanPrompts(rows)
}

// AllPrompts is every prompt, newest first, for the in-memory search index.
func (s *Store) AllPrompts() ([]PromptRow, error) {
	rows, err := s.db.Query(`SELECT agent, session, COALESCE(project,''), at, text FROM prompts ORDER BY at DESC`)
	if err != nil {
		return nil, err
	}
	return scanPrompts(rows)
}

// Titles returns the best title of every session, keyed "agent/session".
func (s *Store) Titles() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT agent, session, title FROM titles t
		WHERE rank = (SELECT MAX(rank) FROM titles u WHERE u.agent = t.agent AND u.session = t.session)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var a, sess, title string
		if err := rows.Scan(&a, &sess, &title); err != nil {
			return nil, err
		}
		out[a+"/"+sess] = title
	}
	return out, rows.Err()
}

// PromptStamp changes whenever prompts are added or removed, so an in-memory
// index knows when to rebuild.
func (s *Store) PromptStamp() (string, error) {
	var n, last int64
	err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(at), 0) FROM prompts`).Scan(&n, &last)
	return fmt.Sprintf("%d/%d", n, last), err
}

// UsageSince is every usage row since a time, oldest first, for analytics.
func (s *Store) UsageSince(since time.Time) ([]agent.Usage, error) {
	rows, err := s.db.Query(`SELECT agent, key, COALESCE(session,''), COALESCE(project,''), COALESCE(model,''), at,
		input, output, cache_read, cache_write, cache_write_1h, reasoning, file FROM usage WHERE at >= ? ORDER BY at`, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []agent.Usage
	for rows.Next() {
		var u agent.Usage
		var at int64
		if err := rows.Scan(&u.Agent, &u.Key, &u.Session, &u.Project, &u.Model, &at,
			&u.Input, &u.Output, &u.CacheRead, &u.CacheWrite, &u.CacheWrite1h, &u.Reasoning, &u.File); err != nil {
			return nil, err
		}
		u.At = fromMilli(at)
		out = append(out, u)
	}
	return out, rows.Err()
}

// PromptBefore is the last prompt typed in a session at or before a time:
// the one that led to a model call.
func (s *Store) PromptBefore(agentID, session string, at time.Time) (string, error) {
	var text string
	err := s.db.QueryRow(`SELECT text FROM prompts WHERE agent = ? AND session = ? AND at <= ? ORDER BY at DESC LIMIT 1`,
		agentID, session, at.UnixMilli()).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return text, err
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

// SessionFile is the file a session's own turns are in: where its usage was
// read from, else where its prompts were (except Claude's history.jsonl,
// which holds prompts but not turns). A subagent's transcript carries its
// parent's session id but is not the parent's turn. "" when not known.
func (s *Store) SessionFile(agentID, session string) string {
	var p string
	if s.db.QueryRow(`SELECT file FROM usage WHERE agent = ? AND session = ? AND file NOT LIKE '%/subagents/%' ORDER BY at DESC LIMIT 1`, agentID, session).Scan(&p) == nil {
		return p
	}
	if s.db.QueryRow(`SELECT file FROM prompts WHERE agent = ? AND session = ? ORDER BY at DESC LIMIT 1`, agentID, session).Scan(&p) == nil &&
		!(agentID == "claude" && filepath.Base(p) == "history.jsonl") {
		return p
	}
	return ""
}

// CommandRow is one stored shell command.
type CommandRow struct {
	Agent, Key, Session, Dir, Text, Tool string
	At                                   time.Time
	Exit                                 *int // nil when not known
	Failed                               *bool
	Blocked                              bool // it never ran: refused, rejected, stopped by a hook
}

// CommandQuery selects commands: every term in the text (any case), one
// agent or all, newest first.
type CommandQuery struct {
	Terms   []string
	Agent   string
	Since   time.Time // zero for all
	Dir     string    // a project: this directory and those below it
	Session string
	Failed  bool // only those that ran and failed
	Blocked bool // only those that never ran
	Before  *CommandCursor
	Limit   int
}

// CommandCursor is where a page ended: the next starts after this row.
type CommandCursor struct {
	At    time.Time `json:"at"`
	Agent string    `json:"agent"`
	Kind  string    `json:"kind"` // "c" or "w"; "" is a command
	Key   string    `json:"key"`
}

// ActivityQuery selects commands and file writes together. A write's text
// is its path; a project holds the files written under it. Failed and
// Blocked are a command's, so either leaves the writes out.
type ActivityQuery struct {
	CommandQuery
	Kind string // "c" commands only, "w" writes only, "" both
}

// ActivityRow is a command (Kind "c") or a file write (Kind "w", its path
// in Text).
type ActivityRow struct {
	CommandRow
	Kind string
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// Commands are the stored commands that match, newest first.
func (s *Store) Commands(q CommandQuery) ([]CommandRow, error) {
	if q.Limit <= 0 {
		q.Limit = 200
	}
	var out []CommandRow
	err := s.EachCommand(q, func(c CommandRow) bool {
		out = append(out, c)
		return len(out) < q.Limit
	})
	return out, err
}

// EachCommand calls f for every matching command, newest first, until it
// returns false: a filter the database cannot apply (the risky patterns)
// reads as far as it needs, never a fixed number of rows.
func (s *Store) EachCommand(q CommandQuery, f func(CommandRow) bool) error {
	return s.EachActivity(ActivityQuery{CommandQuery: q, Kind: "c"}, func(r ActivityRow) bool { return f(r.CommandRow) })
}

// EachActivity calls f for every matching command and file write, newest
// first, until it returns false.
func (s *Store) EachActivity(q ActivityQuery, f func(ActivityRow) bool) error {
	cw, cargs := []string{"1=1"}, []any{}
	ww, wargs := []string{"1=1"}, []any{}
	both := func(cond string, args ...any) {
		cw, cargs = append(cw, cond), append(cargs, args...)
		ww, wargs = append(ww, cond), append(wargs, args...)
	}
	if q.Agent != "" {
		both("agent = ?", q.Agent)
	}
	if !q.Since.IsZero() {
		both("at >= ?", q.Since.UnixMilli())
	}
	if q.Session != "" {
		both("session = ?", q.Session)
	}
	if d := strings.TrimRight(q.Dir, "/"); d != "" {
		cw = append(cw, `(dir = ? OR dir LIKE ? ESCAPE '\')`)
		cargs = append(cargs, d, escapeLike(d)+"/%")
		ww = append(ww, `path LIKE ? ESCAPE '\'`)
		wargs = append(wargs, escapeLike(d)+"/%")
	}
	if q.Failed {
		cw = append(cw, "failed = 1 AND COALESCE(blocked, 0) = 0")
	}
	if q.Blocked {
		cw = append(cw, "blocked = 1")
	}
	for _, t := range q.Terms {
		cw = append(cw, `text LIKE ? ESCAPE '\'`)
		cargs = append(cargs, "%"+escapeLike(t)+"%")
		ww = append(ww, `path LIKE ? ESCAPE '\'`)
		wargs = append(wargs, "%"+escapeLike(t)+"%")
	}
	var parts []string
	var args []any
	if q.Kind != "w" {
		parts = append(parts, `SELECT 'c' AS kind, agent, key, COALESCE(session,'') AS session, COALESCE(dir,'') AS dir, at, text, COALESCE(tool,'') AS tool, exit, failed, COALESCE(blocked, 0) AS blocked
			FROM commands WHERE `+strings.Join(cw, " AND "))
		args = append(args, cargs...)
	}
	if q.Kind != "c" && !q.Failed && !q.Blocked {
		parts = append(parts, `SELECT 'w' AS kind, agent, key, COALESCE(session,'') AS session, '' AS dir, at, path AS text, COALESCE(tool,'') AS tool, NULL AS exit, NULL AS failed, 0 AS blocked
			FROM file_writes WHERE `+strings.Join(ww, " AND "))
		args = append(args, wargs...)
	}
	if len(parts) == 0 {
		return nil
	}
	outer := "1=1"
	if c := q.Before; c != nil {
		at, kind := c.At.UnixMilli(), c.Kind
		if kind == "" {
			kind = "c"
		}
		outer = "(at < ? OR (at = ? AND (agent < ? OR (agent = ? AND (kind < ? OR (kind = ? AND key < ?))))))"
		args = append(args, at, at, c.Agent, c.Agent, kind, kind, c.Key)
	}
	// Agent, kind and key after the time, so a page ends at one place exactly.
	rows, err := s.db.Query(`SELECT kind, agent, key, session, dir, at, text, tool, exit, failed, blocked FROM (`+
		strings.Join(parts, " UNION ALL ")+`) WHERE `+outer+` ORDER BY at DESC, agent DESC, kind DESC, key DESC`, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c ActivityRow
		var at int64
		var exit sql.NullInt64
		var failed sql.NullBool
		if err := rows.Scan(&c.Kind, &c.Agent, &c.Key, &c.Session, &c.Dir, &at, &c.Text, &c.Tool, &exit, &failed, &c.Blocked); err != nil {
			return err
		}
		c.At = fromMilli(at)
		if exit.Valid {
			e := int(exit.Int64)
			c.Exit = &e
		}
		if failed.Valid {
			b := failed.Bool
			c.Failed = &b
		}
		if !f(c) {
			break
		}
	}
	return rows.Err()
}

// WriteRow is one file an agent wrote.
type WriteRow struct {
	Agent, Session, Path, Tool string
	At                         time.Time
}

// SessionWrites are one session's file writes, oldest first.
func (s *Store) SessionWrites(agentID, session string) ([]WriteRow, error) {
	return s.writes(`WHERE agent = ? AND session = ? ORDER BY at, key`, agentID, session)
}

// WritesTo are every agent's writes to one file, newest first.
func (s *Store) WritesTo(path string) ([]WriteRow, error) {
	return s.writes(`WHERE path = ? ORDER BY at DESC, key`, path)
}

func (s *Store) writes(where string, args ...any) ([]WriteRow, error) {
	rows, err := s.db.Query(`SELECT agent, COALESCE(session,''), path, COALESCE(tool,''), at FROM file_writes `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WriteRow
	for rows.Next() {
		var w WriteRow
		var at int64
		if err := rows.Scan(&w.Agent, &w.Session, &w.Path, &w.Tool, &at); err != nil {
			return nil, err
		}
		w.At = fromMilli(at)
		out = append(out, w)
	}
	return out, rows.Err()
}

// FileWrites are the writes to paths with one of the given prefixes, or
// containing one of the given parts ("/memory/"), newest first.
func (s *Store) FileWrites(prefixes, parts []string) ([]WriteRow, error) {
	var conds []string
	var args []any
	for _, p := range prefixes {
		conds = append(conds, `path LIKE ? ESCAPE '\'`)
		args = append(args, escapeLike(p)+"%")
	}
	for _, p := range parts {
		conds = append(conds, `path LIKE ? ESCAPE '\'`)
		args = append(args, "%"+escapeLike(p)+"%")
	}
	if len(conds) == 0 {
		return nil, nil
	}
	rows, err := s.db.Query(`SELECT agent, COALESCE(session,''), path, COALESCE(tool,''), at FROM file_writes WHERE `+
		strings.Join(conds, " OR ")+` ORDER BY at DESC LIMIT 100000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WriteRow
	for rows.Next() {
		var w WriteRow
		var at int64
		if err := rows.Scan(&w.Agent, &w.Session, &w.Path, &w.Tool, &at); err != nil {
			return nil, err
		}
		w.At = fromMilli(at)
		out = append(out, w)
	}
	return out, rows.Err()
}

// Models lists the models an agent has used, the latest first.
// "<synthetic>" is Claude Code's own message, not a model.
func (s *Store) Models(agentID string, limit int) ([]string, error) {
	rows, err := s.db.Query(`
		SELECT model FROM usage WHERE agent = ? AND model <> '' AND model <> '<synthetic>'
		GROUP BY model ORDER BY MAX(at) DESC LIMIT ?`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
