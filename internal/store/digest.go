package store

import "time"

// ActivityRef contains metadata only. In particular, command and prompt bodies
// cannot accidentally become part of a digest's session list.
type ActivityRef struct{ Agent, Session, Project string }

func (s *Store) ActivityBetween(from, to time.Time) ([]ActivityRef, error) {
	rows, err := s.db.Query(`WITH activity AS (
 SELECT agent,session,COALESCE(project,'') AS project FROM prompts WHERE at>=? AND at<?
 UNION SELECT agent,COALESCE(session,''),COALESCE(project,'') FROM usage WHERE at>=? AND at<?
 UNION SELECT agent,COALESCE(session,''),COALESCE(dir,'') FROM commands WHERE at>=? AND at<?
 UNION SELECT w.agent,COALESCE(w.session,''),COALESCE((SELECT p.project FROM prompts p WHERE p.agent=w.agent AND p.session=w.session AND p.at<=w.at ORDER BY p.at DESC LIMIT 1),'') FROM file_writes w WHERE w.at>=? AND w.at<?
 ) SELECT DISTINCT agent,session,project FROM activity ORDER BY project,agent,session`, from.UnixMilli(), to.UnixMilli(), from.UnixMilli(), to.UnixMilli(), from.UnixMilli(), to.UnixMilli(), from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ActivityRef
	for rows.Next() {
		var x ActivityRef
		if err := rows.Scan(&x.Agent, &x.Session, &x.Project); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) WritesBetween(from, to time.Time) ([]WriteRow, error) {
	return s.writes(`WHERE at>=? AND at<? ORDER BY at,key`, from.UnixMilli(), to.UnixMilli())
}

// DigestPrompts includes the first prompt preceding the range for each active
// session. The existing correction detector must not mistake the first prompt
// of the report period for the first prompt of an older session.
func (s *Store) DigestPrompts(from, to time.Time) ([]PromptRow, error) {
	rows, err := s.db.Query(`SELECT p.agent,p.session,COALESCE(p.project,''),p.at,p.text FROM prompts p
 WHERE (p.at>=? AND p.at<?) OR (p.at<? AND p.key=(SELECT first.key FROM prompts first WHERE first.agent=p.agent AND first.session=p.session ORDER BY first.at,first.key LIMIT 1)
 AND EXISTS(SELECT 1 FROM prompts active WHERE active.agent=p.agent AND active.session=p.session AND active.at>=? AND active.at<?)) ORDER BY p.at,p.key`, from.UnixMilli(), to.UnixMilli(), from.UnixMilli(), from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, err
	}
	return scanPrompts(rows)
}
