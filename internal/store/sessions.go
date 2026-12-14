package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"time"
)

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

// sessionSelect is a session as the lists show it: its last activity is
// the later of its last prompt and the agent's last turn (usage), so hours
// of work after one prompt rank by the work.
const sessionSelect = `
		SELECT p.agent, p.session, MAX(p.project), MIN(p.at),
		  MAX(MAX(p.at), COALESCE((SELECT MAX(u.at) FROM usage u WHERE u.agent = p.agent AND u.session = p.session), 0)) AS last,
		  COUNT(*), MAX(p.automated), MAX(p.at),
		  COALESCE((SELECT t.title FROM titles t WHERE t.agent = p.agent AND t.session = p.session ORDER BY t.rank DESC LIMIT 1), '')
		FROM prompts p`

// SessionsInProject applies project scope before the limit.
func (s *Store) SessionsInProject(agentID, project string, limit int) ([]SessionInfo, error) {
	project, prefix := projectPaths(project)
	rows, err := s.db.Query(sessionSelect+` WHERE (? = '' OR p.agent = ?)
        AND `+projectScope+` GROUP BY p.agent,p.session ORDER BY last DESC LIMIT ?`,
		agentID, agentID, project, project, prefix, limit)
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

// PromptStamp also catches edits that preserve the timestamp and count.
// Other cache writes may conservatively invalidate corrections as well.
func (s *Store) PromptStamp() (string, error) { return s.SearchStamp() }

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

// SessionFile is the file a session's own turns are in: where its usage was
// read from, else where its prompts were (except Claude's history.jsonl,
// which holds prompts but not turns). A subagent's transcript carries its
// parent's session id but is not the parent's turn. "" when not known.
func (s *Store) SessionFile(agentID, session string) string {
	var p string
	// OpenCode attributes child usage to the parent, but the file still
	// names the child (opencode.db#child). Only use the parent's own rows.
	if s.db.QueryRow(`SELECT file FROM usage WHERE agent = ? AND session = ?
		AND file NOT LIKE '%/subagents/%'
		AND (agent <> 'opencode' OR substr(file, -length(session)-1) = '#' || session)
		ORDER BY at DESC LIMIT 1`, agentID, session).Scan(&p) == nil {
		return p
	}
	if s.db.QueryRow(`SELECT file FROM prompts WHERE agent = ? AND session = ? ORDER BY at DESC LIMIT 1`, agentID, session).Scan(&p) == nil &&
		!(agentID == "claude" && filepath.Base(p) == "history.jsonl") {
		return p
	}
	return ""
}
