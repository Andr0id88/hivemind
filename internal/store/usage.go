package store

import (
	"database/sql"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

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

// Project names are literal, case-sensitive paths. Use a slash boundary to
// include descendants without including sibling directories like /p-old.
const projectScope = `(? = '' OR project = ? OR instr(project, ?) = 1)`

func projectPaths(project string) (string, string) {
	dir := strings.TrimRight(project, "/")
	if dir == "" && project != "" {
		return "/", "/"
	}
	return dir, dir + "/"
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
	project, prefix := projectPaths(project)
	rows, err := s.db.Query(`SELECT agent, at, input + output + cache_write FROM usage WHERE at >= ?
		AND `+projectScope+` ORDER BY at`, since.UnixMilli(), project, project, prefix)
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
	project, prefix := projectPaths(project)
	var t Totals
	err := s.db.QueryRow(`SELECT COALESCE(SUM(input),0), COALESCE(SUM(output),0), COALESCE(SUM(cache_read),0),
		COALESCE(SUM(cache_write),0), COUNT(DISTINCT session) FROM usage WHERE agent = ? AND at >= ?
		AND `+projectScope,
		agentID, since.UnixMilli(), project, project, prefix).Scan(&t.Input, &t.Output, &t.CacheRead, &t.CacheWrite, &t.Sessions)
	return t, err
}

// TurnsSinceInProject counts the prompts a person typed to one agent since
// a time (an agent's own automated sessions are not counted), in project
// and its descendants, or everywhere when project is "".
func (s *Store) TurnsSinceInProject(agentID string, since time.Time, project string) (int, error) {
	project, prefix := projectPaths(project)
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM prompts WHERE agent = ? AND at >= ? AND COALESCE(automated, 0) = 0
		AND `+projectScope,
		agentID, since.UnixMilli(), project, project, prefix).Scan(&n)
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
	project, prefix := projectPaths(project)
	// Walk usage_at newest first, keeping the last matching turn of each
	// session (including its model and project). Only aggregate the sessions
	// we will display. rowid breaks ties when turns share a timestamp.
	rows, err := s.db.Query(`
        WITH scoped AS NOT MATERIALIZED (
            SELECT rowid AS id,* FROM usage WHERE session <> '' AND `+projectScope+`
        ), recent AS MATERIALIZED (
            SELECT id,agent,session,project,model,at FROM scoped u
            WHERE id=(SELECT id FROM scoped WHERE agent=u.agent AND session=u.session ORDER BY at DESC,id DESC LIMIT 1)
            ORDER BY at DESC,id DESC LIMIT ?
        )
        SELECT r.agent,r.session,r.project,r.model,r.at,COUNT(*),SUM(u.input+u.output+u.cache_write)
        FROM recent r JOIN scoped u ON r.agent=u.agent AND r.session=u.session
        GROUP BY r.id ORDER BY r.at DESC,r.id DESC`, project, project, prefix, limit)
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
