package store

import (
	"database/sql"

	"github.com/Andr0id88/hivemind/internal/agent"
)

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
	delW, err := tx.Prepare(`DELETE FROM file_writes WHERE agent = ? AND (key = ? OR instr(key, ?) = 1)`)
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
			// A command in this batch already has its result. Either way a
			// failed call must drop its writes, matching the exact call ID.
			if _, merged := b.results[rowKey{e.Agent, e.Key}]; !merged {
				if _, err := upR.Exec(e.Exit, e.Failed, e.Blocked, e.Agent, e.Key); err != nil {
					return err
				}
			}
			if e.Failed || e.Blocked {
				if _, err := delW.Exec(e.Agent, e.Key, e.Key+"@"); err != nil {
					return err
				}
			}
		}
	}
	if _, err := tx.Exec(`INSERT OR REPLACE INTO files (path, inode, size, offset, modified, parser_revision) VALUES (?,?,?,?,?,?)`,
		path, st.Inode, st.Size, st.Offset, st.Modified, st.ParserRevision); err != nil {
		return err
	}
	if st.ResumeHash != "" {
		if _, err := tx.Exec("INSERT OR REPLACE INTO file_resume(path,offset,hash) VALUES(?,?,?)", path, st.Offset, st.ResumeHash); err != nil {
			return err
		}
	}
	if err := applyFormat(tx, path, st.Diagnostics); err != nil {
		return err
	}
	return tx.Commit()
}

func deleteFileRows(tx *sql.Tx, path string) error {
	for _, q := range []string{`DELETE FROM usage WHERE file=?`, `DELETE FROM quota WHERE file=?`, `DELETE FROM prompts WHERE file=?`, `DELETE FROM answers WHERE file=?`, `DELETE FROM titles WHERE file=?`, `DELETE FROM commands WHERE file=?`, `DELETE FROM file_writes WHERE file=?`, `DELETE FROM file_diagnostics WHERE file=?`, `DELETE FROM file_resume WHERE path=?`, `DELETE FROM files WHERE path=?`} {
		if _, err := tx.Exec(q, path); err != nil {
			return err
		}
	}
	return nil
}
