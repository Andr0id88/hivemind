// Package prefs keeps the window's preferences (the theme, and what later
// views remember) in a small JSON file in the data directory. It is app
// state, not configuration: Hivemind writes it, so nothing in it is a
// person's hand-edited text.
package prefs

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"syscall"
	"time"

	"github.com/Andr0id88/hivemind/internal/atomicfile"
)

const maxValue = 256

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

var errInvalid = errors.New("invalid prefs.json")

type Prefs struct {
	path       string
	mu         sync.Mutex
	m          map[string]string
	loadFailed bool
}

// Open reads path. A missing or unreadable file is an empty set, never an
// error: losing a theme choice must not stop the app.
func Open(path string) *Prefs {
	m, _, err := read(path)
	if err != nil {
		m = map[string]string{}
	}
	return &Prefs{path: path, m: m, loadFailed: err != nil}
}

// Return the original bytes only for invalid JSON, so a first save can
// preserve exactly the file it read under the writer lock.
func read(path string) (map[string]string, []byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var m map[string]string
	if json.Unmarshal(b, &m) != nil || m == nil {
		return nil, b, errInvalid
	}
	return m, nil, nil
}

// LoadFailed distinguishes an unreadable initial file from a first launch.
// Saving an unrelated preference cannot recover the missing values.
func (p *Prefs) LoadFailed() bool { return p.loadFailed }

// Snapshot sees changes from other windows. Atomic renames give readers
// a complete file. Keep the last good display values on failure and let
// callers distinguish those from an authoritative selection.
func (p *Prefs) Snapshot() (map[string]string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	next, _, err := read(p.path)
	if err == nil {
		p.m = next
	}
	return maps.Clone(p.m), err
}

// All is a copy of the most recently loaded preferences.
func (p *Prefs) All() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return maps.Clone(p.m)
}

// Set stores one preference and writes the file (0600, replaced whole).
func (p *Prefs) Set(key, value string) error {
	if !keyRe.MatchString(key) {
		return errors.New("not a preference name")
	}
	if len(value) > maxValue {
		return errors.New("preference value too long")
	}
	return p.update(func(next map[string]string) bool {
		next[key] = value
		return true
	})
}

// Delete forgets one preference and writes the file.
func (p *Prefs) Delete(key string) error {
	return p.update(func(next map[string]string) bool {
		_, exists := next[key]
		delete(next, key)
		return exists
	})
}

// The desktop and loopback server can share a data directory. Lock a
// sibling across read, change and rename so a stale window cannot overwrite
// preferences saved by the other process.
func (p *Prefs) update(change func(map[string]string) bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(p.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	next, invalid, err := read(p.path)
	if err == errInvalid && p.loadFailed && len(p.m) == 0 {
		// Allow a first save after opening broken JSON, as before.
		next = map[string]string{}
	} else if err != nil {
		return err
	}
	if change(next) {
		b, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return err
		}
		if invalid != nil {
			// Even switching views can trigger a save. Never replace the only
			// copy of recoverable settings, and leave it in place on failure.
			backup := fmt.Sprintf("%s.invalid-%d", p.path, time.Now().UnixNano())
			if err := atomicfile.Write(backup, invalid, 0o600); err != nil {
				return fmt.Errorf("preserve invalid preferences: %w", err)
			}
		}
		if err := atomicfile.Write(p.path, b, 0o600); err != nil {
			return err
		}
	}
	p.m = next
	return nil
}
