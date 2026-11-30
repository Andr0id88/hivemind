package services

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/preview"
	"github.com/Andr0id88/hivemind/internal/team"
)

type TeamService struct {
	launcher team.Launcher
	mu       sync.Mutex
}

func (s *TeamService) Roles() []team.Role { return team.Roles }

func (s *TeamService) Start(r team.Request) (team.Team, error) {
	if !s.mu.TryLock() {
		return team.Team{}, errors.New("a team launch is already in progress")
	}
	defer s.mu.Unlock()
	return s.launcher.Start(r)
}

// History is durable; a stopped or missing pane never removes the record.
func (s *TeamService) History() (team.HistoryList, error) {
	return s.launcher.History()
}
func (s *TeamService) Presets() ([]team.Preset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launcher.Presets()
}
func (s *TeamService) SavePreset(p team.Preset) (team.Preset, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launcher.SavePreset(p)
}
func (s *TeamService) DeletePreset(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launcher.DeletePreset(id)
}

type TeamDocument struct {
	Text string `json:"text"`
	Hash string `json:"hash"`
}

func (s *TeamService) Report(id, name string) (TeamDocument, error) {
	text, hash, err := s.launcher.Report(id, name)
	return TeamDocument{Text: text, Hash: hash}, err
}
func (s *TeamService) MarkReviewed(id, name, seen string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.launcher.MarkReviewed(id, name, seen)
}

// Resolve a recorded pane only in the server that created it. A new tmux
// server may reuse %0; it must never receive a stale team's Open action.
func (s *TeamService) OpenPane(id, role string) (string, error) {
	t, err := s.launcher.Load(id)
	if err != nil {
		return "", err
	}
	if t.Server == "" || t.Server != s.launcher.WS.ServerID() {
		return "", errors.New("this team's tmux server has stopped; its reports remain available")
	}
	for _, m := range t.Members {
		if m.Role == role {
			return t.Dir, s.launcher.WS.Select(m.Pane)
		}
	}
	return "", errors.New("unknown team role")
}
func (s *TeamService) Server() string { return s.launcher.WS.ServerID() }

// PreviewReport publishes a bounded snapshot, using the same safe Markdown
// renderer and fullscreen keyboard viewer as other Hivemind documents.
type TeamPreview struct {
	preview.Set
	Hash string `json:"hash"`
}

func (s *TeamService) PreviewReport(id, name string) (TeamPreview, error) {
	text, hash, err := s.launcher.Report(id, name)
	if err != nil {
		return TeamPreview{}, err
	}
	dir, err := os.MkdirTemp(s.launcher.Data, ".team-report-")
	if err != nil {
		return TeamPreview{}, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, name)
	if err = os.WriteFile(file, []byte(text), 0600); err != nil {
		return TeamPreview{}, err
	}
	set, err := preview.PublishSet(filepath.Join(s.launcher.Data, "previews"), []string{file}, id+" · "+name, false, time.Now())
	return TeamPreview{Set: set, Hash: hash}, err
}
