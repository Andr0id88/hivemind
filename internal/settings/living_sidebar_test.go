package settings

import (
	"path/filepath"
	"testing"

	"github.com/Andr0id88/hivemind/internal/prefs"
)

func TestLivingSidebarThemesPersistWithoutChangingOtherPreferences(t *testing.T) {
	for _, theme := range []string{"living", "iris", "vault", "tidal", "scale"} {
		t.Run(theme, func(t *testing.T) {
			s, _, config := store(t, "")
			for key, value := range map[string]string{
				"sidebar.accent": "green", "sidebar.glow": "subtle",
				"ui.workspace_background": "still", "sidebar.selection_effect": "matrix",
			} {
				if err := s.Set(key, value); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Set("sidebar.theme", theme); err != nil {
				t.Fatal(err)
			}
			reopened := New(prefs.Open(filepath.Join(filepath.Dir(config), "prefs.json")), config)
			for key, want := range map[string]string{
				"sidebar.theme": theme, "sidebar.accent": "green", "sidebar.glow": "subtle",
				"ui.workspace_background": "still", "sidebar.selection_effect": "matrix",
			} {
				if got := reopened.String(key); got != want {
					t.Fatalf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestLivingSidebarThemeFromConfigIsReadOnly(t *testing.T) {
	for _, theme := range []string{"living", "iris", "vault", "tidal", "scale"} {
		t.Run(theme, func(t *testing.T) {
			s, _, _ := store(t, "[sidebar]\ntheme = '"+theme+"'\n")
			if got := s.String("sidebar.theme"); got != theme {
				t.Fatalf("theme = %q, want %q", got, theme)
			}
			if err := s.Set("sidebar.theme", "leaves"); err == nil {
				t.Fatal("config-owned theme accepted a UI write")
			}
		})
	}
}
