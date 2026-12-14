package store

import (
	"database/sql"
	"strings"
	"time"
)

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
		// Directory names are literal and case-sensitive, unlike search terms.
		cw = append(cw, `(dir = ? OR instr(dir, ?) = 1)`)
		cargs = append(cargs, d, d+"/")
		ww = append(ww, `instr(path, ?) = 1`)
		wargs = append(wargs, d+"/")
	}
	if q.Failed {
		cw = append(cw, "failed = 1 AND COALESCE(blocked, 0) = 0")
	}
	if q.Blocked {
		cw = append(cw, "blocked = 1")
	}
	for _, t := range q.Terms {
		pattern := "%" + escapeLike(t) + "%"
		cw = append(cw, `text LIKE ? ESCAPE '\'`)
		cargs = append(cargs, pattern)
		ww = append(ww, `path LIKE ? ESCAPE '\'`)
		wargs = append(wargs, pattern)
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
		conds = append(conds, `instr(path, ?) = 1`)
		args = append(args, p)
	}
	for _, p := range parts {
		conds = append(conds, `instr(path, ?) > 0`)
		args = append(args, p)
	}
	if len(conds) == 0 {
		return nil, nil
	}
	return s.writes("WHERE "+strings.Join(conds, " OR ")+" ORDER BY at DESC LIMIT 100000", args...)
}
