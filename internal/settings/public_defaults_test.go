package settings

import (
	"slices"
	"testing"
)

func def(t *testing.T, key string) Def {
	t.Helper()
	for _, d := range defs {
		if d.Key == key {
			return d
		}
	}
	t.Fatalf("no setting %s", key)
	return Def{}
}

// Defaults chosen for the public release (decisions of 2026-11-28).
func TestPublicReleaseDefaults(t *testing.T) {
	s, _, _ := store(t, "")
	for key, want := range map[string]any{
		"updates.check":        true,
		"projects.root":        "",
		"brain.vault":          "~/claude-memory",
		"notify.waiting":       true,
		"notify.task_done":     false,
		"notify.quota":         false,
		"defaults.agent":       "",
		"brain.sweep_model":    "",
		"terminal.font_family": `"Hack Nerd Font", "Hack Nerd Font Mono", "Hack", "JetBrains Mono", "DejaVu Sans Mono", monospace`,
	} {
		if v := s.State().Values[key]; v.Value != want || v.Source != "default" {
			t.Errorf("%s = %+v, want default %v", key, v, want)
		}
	}
	if !slices.Contains(def(t, "ui.font_family").Suggest, "Hack Nerd Font") {
		t.Error("ui.font_family must keep suggesting Hack Nerd Font")
	}
}

// Values saved before the defaults changed keep applying.
func TestSavedValuesSurviveTheNewDefaults(t *testing.T) {
	s, p, _ := store(t, "")
	p.Set("set.defaults.agent", `"claude"`)
	p.Set("set.brain.sweep_model", `"claude-sonnet-5-5"`)
	p.Set("set.notify.waiting", `false`)
	for key, want := range map[string]any{"defaults.agent": "claude", "brain.sweep_model": "claude-sonnet-5-5", "notify.waiting": false} {
		if v := s.State().Values[key]; v.Value != want || v.Source != "ui" {
			t.Errorf("%s = %+v, want saved %v", key, v, want)
		}
	}
	if err := s.Set("defaults.agent", ""); err != nil {
		t.Errorf("First installed refused: %v", err)
	}
	if err := s.Set("defaults.agent", "nosuch"); err == nil {
		t.Error("defaults.agent took an unknown agent")
	}
}

// The vault was a config.toml-only key; the setting reads the same path.
func TestExistingVaultConfigLoads(t *testing.T) {
	s, _, _ := store(t, "[brain]\nvault = \"~/notes/agent-memory\"\n")
	if v := s.State().Values["brain.vault"]; v.Value != "~/notes/agent-memory" || v.Source != "toml" {
		t.Fatalf("brain.vault = %+v", v)
	}
	if len(s.State().Problems) != 0 {
		t.Fatalf("problems %v", s.State().Problems)
	}
	if def(t, "brain.vault").Group != "Knowledge" || def(t, "brain.vault").NoRow {
		t.Fatal("the vault must be a row in Knowledge")
	}
}

// Any old theme value loads without a problem, and nothing offers a choice.
func TestOldThemeValuesLoadSilently(t *testing.T) {
	d := def(t, "ui.theme")
	if !d.NoRow || len(d.Choices) != 0 {
		t.Fatalf("ui.theme must have no row and no choices: %+v", d)
	}
	for _, theme := range []string{"light", "system", "catppuccin-mocha", "something-newer"} {
		s, _, _ := store(t, "[ui]\ntheme = \""+theme+"\"\n")
		st := s.State()
		if len(st.Problems) != 0 {
			t.Errorf("theme %q: problems %v", theme, st.Problems)
		}
		if v := st.Values["ui.theme"]; v.Value != theme || v.Source != "toml" {
			t.Errorf("theme %q = %+v", theme, v)
		}
	}
}

// Start views from before the hubs merged still load from prefs.json and
// config.toml, but the list offers only the current views.
func TestLegacyStartViewsAcceptedButHidden(t *testing.T) {
	d := def(t, "startup.view")
	var offered []string
	for _, c := range d.Choices {
		offered = append(offered, c.Value)
	}
	if want := []string{"last", "overview", "hive", "terminals", "sessions", "brain"}; !slices.Equal(offered, want) {
		t.Fatalf("startup.view offers %v, want %v", offered, want)
	}
	for _, old := range []string{"tasks", "board", "analytics", "commands", "config"} {
		s, p, _ := store(t, "")
		p.Set("set.startup.view", `"`+old+`"`)
		if v := s.State().Values["startup.view"]; v.Value != old || v.Source != "ui" {
			t.Errorf("saved %s = %+v", old, v)
		}
		pinned, _, _ := store(t, "[startup]\nview = \""+old+"\"\n")
		if st := pinned.State(); st.Values["startup.view"].Value != old || len(st.Problems) != 0 {
			t.Errorf("config.toml %s = %+v, problems %v", old, st.Values["startup.view"], st.Problems)
		}
	}
	s, _, _ := store(t, "")
	if err := s.Set("startup.view", "nosuch"); err == nil {
		t.Error("startup.view took an unknown view")
	}
}

func TestVoiceLanguages(t *testing.T) {
	d := def(t, "voice.language")
	if d.Choices[0] != (Choice{"auto", "Detect automatically"}) || d.Choices[1] != (Choice{"en", "English"}) {
		t.Fatalf("voice.language starts %v", d.Choices[:2])
	}
	if !slices.Contains(d.Choices, Choice{"no", "Norwegian"}) || len(d.Choices) < 15 {
		t.Fatalf("voice.language choices %v", d.Choices)
	}
	s, p, _ := store(t, "")
	if s.String("voice.language") != "en" {
		t.Fatalf("default %q", s.String("voice.language"))
	}
	for _, ok := range []string{"auto", "en", "no", "haw", "yue"} {
		if err := s.Set("voice.language", ok); err != nil {
			t.Errorf("Set(%q): %v", ok, err)
		}
	}
	for _, bad := range []string{"", "Norwegian", "EN", "en-US", "1"} {
		if err := s.Set("voice.language", bad); err == nil {
			t.Errorf("Set(%q) accepted", bad)
		}
	}
	p.Set("set.voice.language", `"no"`)
	if s.String("voice.language") != "no" {
		t.Error("a saved Norwegian choice must keep loading")
	}
	for _, d := range defs {
		if d.Key == "voice.echo_cancellation" || d.Key == "voice.noise_suppression" {
			t.Errorf("dead setting %s is back", d.Key)
		}
	}
}

// The schema has a stable group order. The Settings rail arranges groups by task.
func TestGroupsAreDisplayNames(t *testing.T) {
	order := []string{"Appearance", "Sidebar", "Terminals", "Agents", "Views", "Startup", "Notifications", "Keyboard", "Voice", "Knowledge", "About"}
	last := -1
	for _, d := range defs {
		at := slices.Index(order, d.Group)
		if at < 0 {
			t.Fatalf("%s is in unknown group %q", d.Key, d.Group)
		}
		if at < last {
			t.Errorf("%s (%s) is out of rail order", d.Key, d.Group)
		}
		last = at
	}
	for key, group := range map[string]string{"defaults.agent": "Agents", "defaults.codex_permissions": "Agents", "startup.recovery": "Startup", "views.order": "Views", "startup.view": "Startup"} {
		if g := def(t, key).Group; g != group {
			t.Errorf("%s in %s, want %s", key, g, group)
		}
	}
	if def(t, "notify.quota_min_pct").When != "notify.quota=true" {
		t.Error("the quota threshold applies only with quota warnings on")
	}
}
