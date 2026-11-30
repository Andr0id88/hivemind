package onesource

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// RestoreState captures adoption records for a reviewed restore. It is not
// portable configuration and must never be included in an exported bundle.
func (e *Engine) RestoreState() (Document, error) { return ReadDocument(e.State) }

// RestoreGuard serializes restore with editor saves, adoption and SyncManaged,
// including other processes. SyncManaged loads records inside this same lock,
// so a worker that already read enabled scopes cannot apply an old adoption.
// preflight must not change canonical files; apply may report a partial restore. Callers
// keep their own durable recovery journal before making canonical changes.
func (e *Engine) RestoreGuard(sc Scope, syncDoc, stateDoc Document, paused string, preflight, apply func() error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, err := e.processLock()
	if err != nil {
		return err
	}
	defer unlock()
	for _, d := range []Document{syncDoc, stateDoc} {
		current, err := ReadDocument(d.Path)
		if err != nil {
			return err
		}
		if current.Revision != d.Revision || current.Resolved != d.Resolved {
			return errors.New("synchronization or adoption changed; preview the restore again")
		}
	}
	records, err := e.load()
	if err != nil {
		return err
	}
	if err = preflight(); err != nil {
		return err
	}
	for _, d := range []Document{syncDoc, stateDoc} {
		if err = os.MkdirAll(filepath.Dir(d.Path), 0700); err != nil {
			return err
		}
	}
	for _, t := range sc.Targets {
		if r, ok := records[t.Path]; ok && r.Source == sc.Source {
			delete(records, t.Path)
		}
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	if err = replace(syncDoc.Path, syncDoc.Revision, paused, e.backupDir()); err != nil {
		return err
	}
	if err = replace(stateDoc.Path, stateDoc.Revision, string(data)+"\n", e.backupDir()); err != nil {
		return err
	}
	return apply()
}
