package services

import (
	"github.com/Andr0id88/hivemind/internal/prefs"
)

// PrefsService is what the window remembers between runs.
type PrefsService struct{ p *prefs.Prefs }

func (s *PrefsService) All() map[string]string { return s.p.All() }

func (s *PrefsService) Set(key, value string) error {
	return s.p.Set(key, value)
}
