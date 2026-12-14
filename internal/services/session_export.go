package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Andr0id88/hivemind/internal/sessionexport"
)

type SessionExportPreview struct {
	sessionexport.Preview
	Token    string `json:"token"`
	Filename string `json:"filename"`
}

type exportSnapshot struct {
	token, markdown string
	saving          bool
}

// PreviewExport builds an immutable, masked snapshot. SaveExport accepts only
// a snapshot returned here, so transcript changes cannot bypass the review.
func (s *SessionsService) PreviewExport(agentID, id string) (SessionExportPreview, error) {
	if agentID == "" || id == "" {
		return SessionExportPreview{}, errors.New("select a session to export")
	}
	doc, err := sessionexport.Read(agentID, id, s.hub.Store.SessionFile(agentID, id))
	if err != nil {
		return SessionExportPreview{}, err
	}
	titles, err := s.hub.Store.Titles()
	if err != nil {
		return SessionExportPreview{}, err
	}
	doc.Title = titles[agentID+"/"+id]
	preview, err := sessionexport.Render(doc)
	if err != nil {
		return SessionExportPreview{}, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return SessionExportPreview{}, err
	}
	token := hex.EncodeToString(nonce[:])
	s.mu.Lock()
	if len(s.exports) >= 4 {
		s.exports = slices.Delete(s.exports, 0, 1)
	}
	s.exports = append(s.exports, &exportSnapshot{token: token, markdown: preview.Markdown})
	s.mu.Unlock()
	return SessionExportPreview{Preview: preview, Token: token, Filename: "session-export.md"}, nil
}

// SaveExport writes exactly the preview, locally only. Existing files are never
// overwritten. No directories are created and no path is passed to a shell.
func (s *SessionsService) SaveExport(token, path string) (string, error) {
	s.mu.Lock()
	index := slices.IndexFunc(s.exports, func(p *exportSnapshot) bool { return p.token == token })
	if index < 0 {
		s.mu.Unlock()
		return "", errors.New("export preview expired; preview this session again")
	}
	p := s.exports[index]
	if p.saving {
		s.mu.Unlock()
		return "", errors.New("this preview is already being saved")
	}
	// Reserve just this preview. A failed save can be retried at another
	// destination without holding the shared service lock during disk I/O.
	p.saving = true
	s.mu.Unlock()
	saved := false
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		p.saving = false
		if saved {
			s.exports = slices.DeleteFunc(s.exports, func(other *exportSnapshot) bool { return other == p })
		}
	}()
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || strings.ToLower(filepath.Ext(path)) != ".md" {
		return "", errors.New("choose an absolute local path ending in .md")
	}
	path = filepath.Clean(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", fmt.Errorf("save export: %w", err)
	}
	_, writeErr := f.WriteString(p.markdown)
	if writeErr == nil {
		writeErr = f.Sync()
	}
	closeErr := f.Close()
	if writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("save export: %w", writeErr)
	}
	saved = true
	return path, nil
}
