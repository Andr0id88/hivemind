package onesource

import "fmt"

// SyncManaged only forwards source edits to files with an unchanged recorded
// revision. Adoption, deletion, drift and conflicts always need a user action.
func (e *Engine) SyncManaged(sc Scope) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, err := e.processLock()
	if err != nil {
		return 0, err
	}
	defer unlock()
	last, err := e.load()
	if err != nil {
		return 0, err
	}
	src, ok := read(sc.Source)
	if !ok {
		return 0, fmt.Errorf("shared instructions are missing for %s", sc.Name)
	}
	n := 0
	for _, t := range sc.Targets {
		rec, managed := last[t.Path]
		old, exists := read(t.Path)
		if !managed || rec.Source != sc.Source || !exists || hash(old) != rec.Hash || outside(sc, t) {
			continue
		}
		expectedPath := rec.Resolved
		if expectedPath == "" {
			expectedPath = t.Path
		}
		if resolved(t.Path) != expectedPath {
			continue
		}
		text := Render(sc.Source, src)
		if text == old {
			continue
		}
		if err := replace(t.Path, rec.Hash, text, e.backupDir()); err != nil {
			return n, err
		}
		if err := e.remember(t.Path, text, sc, src); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
