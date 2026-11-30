package store

import "fmt"

// AnswerRow includes the preceding user prompt from the same agent/session.
type AnswerRow struct {
	PromptRow
	Prompt string
}

func (s *Store) AllAnswers() ([]AnswerRow, error) { return s.answers("", "") }
func (s *Store) SessionAnswers(who, session string) ([]AnswerRow, error) {
	return s.answers(who, session)
}
func (s *Store) answers(who, session string) ([]AnswerRow, error) {
	rows, err := s.db.Query(`SELECT a.agent,a.session,COALESCE(a.project,''),a.at,a.text,
 COALESCE((SELECT p.text FROM prompts p WHERE p.agent=a.agent AND p.session=a.session AND p.at<=a.at ORDER BY p.at DESC LIMIT 1),'')
 FROM answers a WHERE (?='' OR a.agent=?) AND (?='' OR a.session=?) ORDER BY a.at DESC`, who, who, session, session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AnswerRow{}
	for rows.Next() {
		var a AnswerRow
		var at int64
		if err = rows.Scan(&a.Agent, &a.Session, &a.Project, &at, &a.Text, &a.Prompt); err != nil {
			return nil, err
		}
		a.At = fromMilli(at)
		out = append(out, a)
	}
	return out, rows.Err()
}

// SearchStamp includes SQLite's connection change counter and data version, so
// same-length answer revisions and changes from other scanner processes refresh
// the in-memory search, not only new messages with later timestamps.
func (s *Store) SearchStamp() (string, error) {
	var changes, version int64
	if err := s.db.QueryRow(`SELECT total_changes()`).Scan(&changes); err != nil {
		return "", err
	}
	if err := s.db.QueryRow(`PRAGMA data_version`).Scan(&version); err != nil {
		return "", err
	}
	return fmt.Sprintf("%d/%d", changes, version), nil
}
