package store

import (
	"database/sql"
	"github.com/Andr0id88/hivemind/internal/agent"
)

const formatSchema = `CREATE TABLE file_diagnostics (
 file TEXT PRIMARY KEY, agent TEXT NOT NULL,
 lines INTEGER NOT NULL, parsed INTEGER NOT NULL, malformed INTEGER NOT NULL,
 oversized INTEGER NOT NULL, unknown INTEGER NOT NULL, unreadable_shape INTEGER NOT NULL,
 had_activity INTEGER NOT NULL, zero_after_prior INTEGER NOT NULL,
 usage_records INTEGER NOT NULL DEFAULT 0, supplementary_records INTEGER NOT NULL DEFAULT 0,
 missing_accounting INTEGER NOT NULL DEFAULT 0, unread INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX file_diagnostics_agent ON file_diagnostics(agent);`

// Preserve the baseline from the previous schema instead of rebuilding and
// losing evidence that a file used to yield events. No transcript text is copied.
func (s *Store) migrateFormat() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`ALTER TABLE files ADD COLUMN modified INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	if _, err = tx.Exec(`ALTER TABLE files ADD COLUMN parser_revision INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	if _, err = tx.Exec(formatSchema); err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO file_diagnostics
 SELECT file,MIN(agent),0,COUNT(*),0,0,0,0,1,0,0,0,0,0 FROM (
 SELECT file,agent FROM usage UNION ALL SELECT file,agent FROM quota
 UNION ALL SELECT file,agent FROM prompts UNION ALL SELECT file,agent FROM answers
 UNION ALL SELECT file,agent FROM titles UNION ALL SELECT file,agent FROM commands
 UNION ALL SELECT file,agent FROM file_writes) GROUP BY file`); err != nil {
		return err
	}
	if _, err = tx.Exec(`PRAGMA user_version = 12`); err != nil {
		return err
	}
	return tx.Commit()
}
func applyFormat(tx *sql.Tx, path string, s agent.FormatStats) error {
	if s.Agent == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT OR REPLACE INTO file_diagnostics(file,agent,lines,parsed,malformed,oversized,unknown,unreadable_shape,had_activity,zero_after_prior,usage_records,supplementary_records,missing_accounting,unread) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, path, s.Agent, s.Lines, s.Parsed, s.Malformed, s.Oversized, s.Unknown, s.UnreadableShape, s.HadActivity, s.ZeroAfterPrior, s.UsageRecords, s.SupplementaryRecords, s.MissingAccounting, s.Unread)
	return err
}
func (s *Store) FormatStats() (map[string]agent.FormatStats, error) {
	rows, err := s.db.Query(`SELECT agent,SUM(lines),SUM(parsed),SUM(malformed),SUM(oversized),SUM(unknown),SUM(unreadable_shape),MAX(had_activity),MAX(zero_after_prior),SUM(usage_records),SUM(supplementary_records),MAX(missing_accounting),SUM(unread) FROM file_diagnostics GROUP BY agent`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]agent.FormatStats{}
	for rows.Next() {
		var d agent.FormatStats
		if err = rows.Scan(&d.Agent, &d.Lines, &d.Parsed, &d.Malformed, &d.Oversized, &d.Unknown, &d.UnreadableShape, &d.HadActivity, &d.ZeroAfterPrior, &d.UsageRecords, &d.SupplementaryRecords, &d.MissingAccounting, &d.Unread); err != nil {
			return nil, err
		}
		result[d.Agent] = d
	}
	return result, rows.Err()
}
func deleteFileRows(tx *sql.Tx, path string) error {
	for _, q := range []string{`DELETE FROM usage WHERE file=?`, `DELETE FROM quota WHERE file=?`, `DELETE FROM prompts WHERE file=?`, `DELETE FROM answers WHERE file=?`, `DELETE FROM titles WHERE file=?`, `DELETE FROM commands WHERE file=?`, `DELETE FROM file_writes WHERE file=?`, `DELETE FROM file_diagnostics WHERE file=?`, `DELETE FROM files WHERE path=?`} {
		if _, err := tx.Exec(q, path); err != nil {
			return err
		}
	}
	return nil
}

// Keep cached history and warnings readable until each source has been reparsed.
// A failed or interrupted scan must not mark that source's new parser revision.
func (s *Store) migrateParserRevision() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`ALTER TABLE files ADD COLUMN parser_revision INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE file_diagnostics ADD COLUMN usage_records INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE file_diagnostics ADD COLUMN supplementary_records INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE file_diagnostics ADD COLUMN missing_accounting INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE file_diagnostics ADD COLUMN unread INTEGER NOT NULL DEFAULT 0`,
		`PRAGMA user_version = 12`,
	} {
		if _, err = tx.Exec(statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// migrateUnread adds the count of known records left unread (12).
func (s *Store) migrateUnread() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`ALTER TABLE file_diagnostics ADD COLUMN unread INTEGER NOT NULL DEFAULT 0`,
		`PRAGMA user_version = 12`,
	} {
		if _, err = tx.Exec(statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}
