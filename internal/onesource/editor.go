package onesource

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// Document carries a revision and resolved path so stale editors cannot
// silently replace another agent's changes or follow a retargeted link.
type Document struct {
	Path     string `json:"path"`
	Resolved string `json:"resolved"`
	Text     string `json:"text"`
	Revision string `json:"revision"`
}

const MaxDocument = 1 << 20

func ReadDocument(path string) (Document, error) {
	d := Document{Path: path, Resolved: resolved(path)}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return d, err
	}
	if !st.Mode().IsRegular() {
		return d, errors.New("not a regular text file")
	}
	b, err := io.ReadAll(io.LimitReader(f, MaxDocument+1))
	if err != nil {
		return d, err
	}
	if len(b) > MaxDocument || !utf8.Valid(b) {
		return d, errors.New("the editor supports UTF-8 text files up to 1 MiB")
	}
	d.Text, d.Revision = string(b), hash(string(b))
	return d, nil
}

// SaveDocument preserves file permissions and links, keeps a backup, and
// requires the exact revision originally opened. Callers authorize paths.
func (e *Engine) SaveDocument(d Document, text string) (Document, error) {
	if len(text) > MaxDocument || !utf8.ValidString(text) {
		return Document{}, errors.New("the editor supports UTF-8 text files up to 1 MiB")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, err := e.processLock()
	if err != nil {
		return Document{}, err
	}
	defer unlock()
	if resolved(d.Path) != d.Resolved {
		return Document{}, errors.New("the file's link changed; reopen it before saving")
	}
	if err := os.MkdirAll(filepath.Dir(d.Path), 0o755); err != nil {
		return Document{}, err
	}
	if err := replace(d.Path, d.Revision, text, e.backupDir()); err != nil {
		return Document{}, err
	}
	return ReadDocument(d.Path)
}
