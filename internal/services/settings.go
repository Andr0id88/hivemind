package services

import (
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

// SettingsEvent tells the window that a setting changed.
const SettingsEvent = "settings:changed"

// SettingsService is the Settings view's backend: the registry, layered
// under config.toml (see internal/settings).
type SettingsService struct {
	st           *settings.Store
	wallpaperDir string
	wallpaperMu  sync.Mutex
}

// windowFocused is whether the window has focus, as the page last said:
// the notifications may wait for it to lose it.
var windowFocused atomic.Bool

// NewSettingsService writes through p, the process's one prefs.json.
func NewSettingsService(p *prefs.Prefs, dataDir string) *SettingsService {
	return &SettingsService{st: settings.New(p, userconfig.DefaultPath()), wallpaperDir: filepath.Join(dataDir, "wallpapers")}
}

func (s *SettingsService) Schema() []settings.Def { return s.st.Defs() }
func (s *SettingsService) All() settings.State    { return s.st.State() }

func (s *SettingsService) Set(key string, value any) error {
	if key == wallpaperKey {
		s.wallpaperMu.Lock()
		defer s.wallpaperMu.Unlock()
		if err := s.validateWallpaperValue(value); err != nil {
			return err
		}
	}
	if err := s.st.Set(key, value); err != nil {
		return err
	}
	s.changed(key)
	return nil
}

func (s *SettingsService) Reset(key string) error {
	if key == wallpaperKey {
		s.wallpaperMu.Lock()
		defer s.wallpaperMu.Unlock()
	}
	if err := s.st.Reset(key); err != nil {
		return err
	}
	s.changed(key)
	return nil
}

func (s *SettingsService) changed(key string) {
	if app := application.Get(); app != nil {
		app.Event.Emit(SettingsEvent, key)
	}
}

// Views is the sidebar's views: views.order first (unknown ids dropped),
// then any view it does not name in the built-in order (one added in a
// later release shows up), less views.hidden.
func (s *SettingsService) Views() []string {
	order, hidden := s.st.List("views.order"), s.st.List("views.hidden")
	out := []string{}
	for _, id := range append(slices.Clone(order), settings.ViewIDs...) {
		id = settings.CanonicalView(id)
		hide := slices.Contains(hidden, id)
		switch id {
		case "hive":
			hide = hide && (slices.Contains(hidden, "tasks") || slices.Contains(hidden, "board"))
		case "overview":
			hide = hide && slices.Contains(hidden, "analytics")
		case "sessions":
			hide = hide && slices.Contains(hidden, "commands")
		case "brain":
			hide = hide && slices.Contains(hidden, "config")
		}
		if slices.Contains(settings.ViewIDs, id) && !slices.Contains(out, id) && !hide {
			out = append(out, id)
		}
	}
	return out
}

// TOML is what the Settings view saved, as config.toml text.
func (s *SettingsService) TOML() string { return s.st.TOMLSnippet() }

// Focus is told by the page when its window gains or loses focus.
func (s *SettingsService) Focus(on bool) { windowFocused.Store(on) }
func (s *SettingsService) Focused() bool { return windowFocused.Load() }
