package settings

import (
	"os"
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

func TestSidebarThemeCatalog(t *testing.T) {
	s, _, _ := store(t, "")
	want := []string{"leaves", "orion", "industrial", "aurora", "circuit", "wall", "living", "iris", "vault", "tidal", "scale"}
	choices := s.byKey["sidebar.theme"].Choices
	if len(choices) != len(want) {
		t.Fatalf("got %d themes, want %d", len(choices), len(want))
	}
	for i, theme := range want {
		if choices[i].Value != theme {
			t.Fatalf("choice %d = %q, want %q", i, choices[i].Value, theme)
		}
	}
}

func TestRetiredSidebarThemesOnlyMigrateOnRead(t *testing.T) {
	const key = "sidebar.theme"
	for old, replacement := range map[string]string{"core": "leaves", "motion": "circuit", "spine": "living", "prism": "tidal"} {
		t.Run(old, func(t *testing.T) {
			s, p, _ := store(t, "")
			if err := s.Set(key, old); err == nil {
				t.Fatal("retired theme accepted as a new selection")
			}
			encoded := `"` + old + `"`
			if err := p.Set(prefix+key, encoded); err != nil {
				t.Fatal(err)
			}
			if got := s.State().Values[key]; got.Source != "ui" || got.Value != replacement {
				t.Fatalf("legacy selection resolved to %+v", got)
			}
			if p.All()[prefix+key] != encoded {
				t.Fatal("reading changed the saved preference")
			}
			config := "[sidebar]\ntheme = '" + old + "'\n"
			pinned, saved, path := store(t, config)
			if err := saved.Set(prefix+key, `"orion"`); err != nil {
				t.Fatal(err)
			}
			state := pinned.State()
			if got := state.Values[key]; got.Source != "toml" || got.Value != replacement || len(state.Problems) > 0 {
				t.Fatalf("legacy pin resolved to %+v, problems %v", got, state.Problems)
			}
			if err := pinned.Set(key, "wall"); err == nil {
				t.Fatal("pin did not block a new selection")
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != config {
				t.Fatalf("configuration changed or unreadable: %v", err)
			}
		})
	}
}
