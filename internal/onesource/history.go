package onesource

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// History exposes the existing bounded backup store. Entries are snapshots
// captured BEFORE a replacement, not evidence that the replacement succeeded.
// No author is inferred from a filesystem timestamp.
type HistoryEntry struct {
	ID       string    `json:"id"`
	Captured time.Time `json:"captured"`
	Bytes    int64     `json:"bytes"`
}
type History struct {
	Entries []HistoryEntry `json:"entries"`
	Limit   int            `json:"limit"`
	Note    string         `json:"note"`
}

func (e *Engine) History(path string) (History, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, err := e.processLock()
	if err != nil {
		return History{}, err
	}
	defer unlock()
	return e.history(path)
}
func (e *Engine) history(path string) (History, error) {
	out := History{Entries: []HistoryEntry{}, Limit: keepBackups, Note: "Previous file contents captured before an overwrite. The newest 30 backups are retained across all edited files. This is not a complete activity log; author and successful application are not recorded."}
	entries, err := os.ReadDir(e.backupDir())
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	suffix := "-" + hash(path)[:8] + "-" + filepath.Base(path)
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), suffix) || !entry.Type().IsRegular() {
			continue
		}
		prefix := strings.TrimSuffix(entry.Name(), suffix)
		if _, err := time.Parse("20060102-150405.000000000", prefix); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return out, err
		}
		out.Entries = append(out.Entries, HistoryEntry{entry.Name(), info.ModTime().UTC(), info.Size()})
	}
	slices.Reverse(out.Entries)
	return out, nil
}
func (e *Engine) HistoryVersion(path, id string) (Document, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, err := e.processLock()
	if err != nil {
		return Document{}, err
	}
	defer unlock()
	h, err := e.history(path)
	if err != nil {
		return Document{}, err
	}
	for _, entry := range h.Entries {
		if entry.ID == id {
			d, err := ReadDocument(filepath.Join(e.backupDir(), id))
			if err == nil && d.Revision == "" {
				return Document{}, errors.New("this version was removed; refresh history")
			}
			return d, err
		}
	}
	return Document{}, errors.New("this version is no longer available for this file; refresh history")
}
