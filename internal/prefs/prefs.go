// Package prefs keeps the window's preferences (the theme, and what later
// views remember) in a small JSON file in the data directory. It is app
// state, not configuration: Hivemind writes it, so nothing in it is a
// person's hand-edited text.
package prefs

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

const maxValue = 256

var keyRe = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

type Prefs struct {
	path       string
	mu         sync.Mutex
	m          map[string]string
	loadFailed bool
}

// Open reads path. A missing or unreadable file is an empty set, never an
// error: losing a theme choice must not stop the app.
func Open(path string) *Prefs {
	p := &Prefs{path: path, m: map[string]string{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return p
	}
	var m map[string]string
	if err != nil || json.Unmarshal(b, &m) != nil || m == nil {
		p.loadFailed = true
	} else {
		p.m = m
	}
	return p
}

// LoadFailed distinguishes an unreadable initial file from a first launch.
// Saving an unrelated preference cannot recover the missing values.
func (p *Prefs) LoadFailed() bool { return p.loadFailed }

// All is a copy of every preference.
func (p *Prefs) All() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make(map[string]string, len(p.m))
	for k, v := range p.m {
		out[k] = v
	}
	return out
}

// Set stores one preference and writes the file (0600, replaced whole).
func (p *Prefs) Set(key, value string) error {
	if !keyRe.MatchString(key) {
		return errors.New("not a preference name")
	}
	if len(value) > maxValue {
		return errors.New("preference value too long")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	next := p.copyLocked()
	next[key] = value
	return p.writeLocked(next)
}

// Delete forgets one preference and writes the file.
func (p *Prefs) Delete(key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.m[key]; !ok {
		return nil
	}
	next := p.copyLocked()
	delete(next, key)
	return p.writeLocked(next)
}

func (p *Prefs) copyLocked() map[string]string {
	next := make(map[string]string, len(p.m)+1)
	for k, v := range p.m {
		next[k] = v
	}
	return next
}

// writeLocked writes next (0600, replaced whole) and only then keeps it, so
// memory never claims a preference the next start will not find.
func (p *Prefs) writeLocked(next map[string]string) error {
	b, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
		return err
	}
	tmp := p.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p.path); err != nil {
		os.Remove(tmp)
		return err
	}
	p.m = next
	return nil
}
