package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/Andr0id88/hivemind/internal/prefs"
)

// store is a Store over a fresh prefs.json and the given config.toml text
// ("" for no file).
func store(t *testing.T, tomlText string) (*Store, *prefs.Prefs, string) {
	t.Helper()
	dir := t.TempDir()
	tp := filepath.Join(dir, "config.toml")
	if tomlText != "" {
		os.WriteFile(tp, []byte(tomlText), 0o600)
	}
	p := prefs.Open(filepath.Join(dir, "prefs.json"))
	return New(p, tp), p, tp
}

func TestMergeOrder(t *testing.T) {
	s, _, tp := store(t, "")
	if v := s.State().Values["ui.scale"]; v.Value != 1.0 || v.Source != "default" {
		t.Errorf("default = %+v", v)
	}
	if err := s.Set("ui.scale", 1.2); err != nil {
		t.Fatal(err)
	}
	if v := s.State().Values["ui.scale"]; v.Value != 1.2 || v.Source != "ui" {
		t.Errorf("after Set = %+v", v)
	}
	os.WriteFile(tp, []byte("[ui]\nscale = 1.4\n"), 0o600)
	if v := s.State().Values["ui.scale"]; v.Value != 1.4 || v.Source != "toml" {
		t.Errorf("toml should win, got %+v", v)
	}
}

func TestRecoveryModesPreserveLegacyPreference(t *testing.T) {
	for _, config := range []string{"", "[startup]\nrestore = true\n"} {
		s, _, tp := store(t, config)
		if config == "" {
			if got := s.Get("startup.recovery"); got != "ask" {
				t.Fatalf("new installation: %v", got)
			}
			if err := s.Set("startup.restore", true); err != nil {
				t.Fatal(err)
			}
		}
		if got := s.Get("startup.recovery"); got != "automatic" {
			t.Fatalf("legacy automatic resume lost: %v", got)
		}
		for _, mode := range []string{"ask", "fresh", "automatic"} {
			if err := s.Set("startup.recovery", mode); err != nil {
				t.Fatal(err)
			}
			if got := s.Get("startup.recovery"); got != mode {
				t.Fatalf("explicit mode: %v, want %s", got, mode)
			}
		}
		if err := s.Set("startup.recovery", "unknown"); err == nil {
			t.Fatal("accepted unknown recovery mode")
		}
		if err := os.WriteFile(tp, []byte("[startup]\nrecovery = \"fresh\"\nrestore = true\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if got := s.State().Values["startup.recovery"]; got.Value != "fresh" || got.Source != "toml" {
			t.Fatalf("explicit config must win: %+v", got)
		}
	}
}

func TestExistingTOMLPathsStillApply(t *testing.T) {
	s, _, _ := store(t, "[terminal]\nfont_size = 14\n[notify]\nquota = true\n")
	if s.Float("terminal.font_size") != 14 {
		t.Errorf("terminal.font_size = %v", s.Get("terminal.font_size"))
	}
	if !s.Bool("notify.quota") {
		t.Error("notify.quota from toml not applied")
	}
}

func TestBadTOMLValueFallsBack(t *testing.T) {
	s, _, _ := store(t, "[ui]\nscale = \"big\"\ndensity = \"compact\"\n")
	st := s.State()
	if v := st.Values["ui.scale"]; v.Value != 1.0 || v.Source != "default" {
		t.Errorf("bad scale should fall back, got %+v", v)
	}
	if st.Values["ui.density"].Value != "compact" {
		t.Error("a good key next to a bad one must still apply")
	}
	if len(st.Problems) != 1 || !strings.HasPrefix(st.Problems[0], "ui.scale:") {
		t.Errorf("problems = %q", st.Problems)
	}
}

func TestBrokenTOMLIsOneProblem(t *testing.T) {
	s, _, _ := store(t, "[ui\nscale = 1.2\n")
	s.Set("ui.density", "roomy")
	st := s.State()
	if len(st.Problems) != 1 {
		t.Errorf("problems = %q", st.Problems)
	}
	if st.Values["ui.density"].Value != "roomy" {
		t.Error("prefs layer must still apply with a broken config.toml")
	}
}

func TestIntFromJSONFloat(t *testing.T) {
	s, _, _ := store(t, "")
	if err := s.Set("sidebar.width", float64(260)); err != nil {
		t.Fatalf("whole float refused for Int: %v", err)
	}
	if s.Int("sidebar.width") != 260 {
		t.Errorf("width = %v", s.Get("sidebar.width"))
	}
	if err := s.Set("sidebar.width", 260.5); err == nil {
		t.Error("fractional Int accepted")
	}
	if err := s.Set("sidebar.width", float64(5000)); err == nil {
		t.Error("out of range accepted")
	}
}

func TestValidationPerKind(t *testing.T) {
	s, _, _ := store(t, "")
	bad := map[string]any{
		"ui.density":         "huge",
		"ui.reduce_motion":   true,
		"notify.quota":       "yes",
		"views.order":        []any{"overview", 3},
		"notify.quiet_start": "25:00",
		"nope.nothing":       1,
	}
	for k, v := range bad {
		if err := s.Set(k, v); err == nil {
			t.Errorf("Set(%s, %v) accepted", k, v)
		}
	}
	if err := s.Set("views.order", []any{"hive", "overview"}); err != nil {
		t.Errorf("list refused: %v", err)
	}
	if got := s.List("views.order"); len(got) != 2 || got[0] != "hive" {
		t.Errorf("list = %v", got)
	}
	if err := s.Set("notify.quiet_start", "22:30"); err != nil {
		t.Errorf("HH:MM refused: %v", err)
	}
}

func TestSetRefusedWhenTOMLPins(t *testing.T) {
	s, _, _ := store(t, "[ui]\nscale = 1.3\n")
	err := s.Set("ui.scale", 1.1)
	if err == nil || !strings.Contains(err.Error(), "config.toml") {
		t.Errorf("err = %v", err)
	}
}

func TestAgentChoiceRequiresString(t *testing.T) {
	s, _, config := store(t, "[defaults]\nagent = false\n")
	if err := s.Set("defaults.agent", "codex"); err != nil {
		t.Fatal(err)
	}
	state := s.State()
	if v := state.Values["defaults.agent"]; v.Source != "ui" || v.Value != "codex" || len(state.Problems) != 1 {
		t.Fatalf("invalid agent pin replaced the saved choice: %+v, problems %v", v, state.Problems)
	}
	if err := os.WriteFile(config, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("defaults.agent", nil); err == nil {
		t.Error("null selected the first installed agent")
	}
	if err := s.Set("defaults.agent", ""); err != nil {
		t.Fatalf("explicit first installed choice failed: %v", err)
	}
}

func TestResetRespectsNewTOMLPin(t *testing.T) {
	s, p, config := store(t, "")
	if err := p.Set("inbox.notify", "off"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte("[notify]\nwaiting = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Reset("notify.waiting"); err == nil || !strings.Contains(err.Error(), "config.toml") {
		t.Errorf("reset of newly pinned setting returned %v", err)
	}
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	if v := s.State().Values["notify.waiting"]; v.Source != "ui" || v.Value != false {
		t.Fatalf("reset deleted the saved choice behind a pin: %+v", v)
	}
}

func TestReset(t *testing.T) {
	s, p, _ := store(t, "")
	s.Set("ui.density", "compact")
	if err := s.Reset("ui.density"); err != nil {
		t.Fatal(err)
	}
	if v := s.State().Values["ui.density"]; v.Source != "default" {
		t.Errorf("after reset = %+v", v)
	}
	if _, ok := p.All()["set.ui.density"]; ok {
		t.Error("reset left the pref behind")
	}
}

func TestLegacyTheme(t *testing.T) {
	s, p, _ := store(t, "")
	p.Set("theme", "one-dark")
	if v := s.State().Values["ui.theme"]; v.Value != "one-dark" || v.Source != "ui" {
		t.Errorf("legacy theme = %+v", v)
	}
	s.Set("ui.theme", "light")
	if s.String("ui.theme") != "light" {
		t.Error("new theme setting must win over the legacy key")
	}
}

func TestTOMLSnippetReadsBack(t *testing.T) {
	s, _, _ := store(t, "")
	s.Set("ui.scale", 1.2)
	s.Set("sidebar.mode", "rail")
	s.Set("views.hidden", []any{"brain"})
	s.Set("terminal.font_size", float64(13))
	snip := s.TOMLSnippet()
	s2, _, _ := store(t, snip)
	for _, k := range []string{"ui.scale", "sidebar.mode", "views.hidden", "terminal.font_size"} {
		a, b := s.State().Values[k], s2.State().Values[k]
		if b.Source != "toml" || toml2str(a.Value) != toml2str(b.Value) {
			t.Errorf("%s: ui %v, read back %+v\n%s", k, a.Value, b, snip)
		}
	}
	if len(s2.State().Problems) != 0 {
		t.Errorf("snippet has problems: %v", s2.State().Problems)
	}
}

func toml2str(v any) string {
	b, _ := toml.Marshal(map[string]any{"v": v})
	return string(b)
}

func TestLegacyInboxSwitch(t *testing.T) {
	s, p, _ := store(t, "")
	p.Set("inbox.notify", "on")
	if v := s.State().Values["notify.waiting"]; v.Value != true || v.Source != "ui" {
		t.Errorf("legacy inbox switch = %+v", v)
	}
	s.Reset("notify.waiting")
	if _, ok := p.All()["inbox.notify"]; ok {
		t.Error("reset must forget the legacy switch too")
	}
	p.Set("inbox.notify", "off")
	if v := s.State().Values["notify.waiting"]; v.Value != false || v.Source != "ui" {
		t.Errorf("legacy inbox switch off = %+v; it must still win over the default", v)
	}
}

func TestNaNInTOMLFallsBack(t *testing.T) {
	s, _, _ := store(t, "[ui]\nscale = nan\n[terminal]\nfont_size = inf\n")
	st := s.State()
	if v := st.Values["ui.scale"]; v.Source != "default" {
		t.Errorf("nan accepted: %+v", v)
	}
	if len(st.Problems) != 2 {
		t.Errorf("problems = %q", st.Problems)
	}
	if _, err := json.Marshal(st); err != nil {
		t.Errorf("state cannot reach the window: %v", err)
	}
}

func TestBackgroundFollowsTheOldSettingsUntilChosen(t *testing.T) {
	s, _, _ := store(t, "")
	if got := s.String("terminal.background"); got != "live" {
		t.Errorf("default = %q, want live", got)
	}
	if err := s.Set("terminal.wallpaper_image", "wallpaper-1.png"); err != nil {
		t.Fatal(err)
	}
	if got := s.String("terminal.background"); got != "image" {
		t.Errorf("with a chosen image = %q, want image", got)
	}
	if err := s.Set("terminal.wallpaper", false); err != nil {
		t.Fatal(err)
	}
	if got := s.String("terminal.background"); got != "none" {
		t.Errorf("with the illustration off = %q, want none", got)
	}
	if err := s.Set("terminal.background", "live"); err != nil {
		t.Fatal(err)
	}
	if got := s.String("terminal.background"); got != "live" {
		t.Errorf("a chosen background = %q, want live: it wins over the old settings", got)
	}
	if v := s.State().Values["terminal.background"]; v.Source != "ui" {
		t.Errorf("chosen background source = %q", v.Source)
	}
	old, _, _ := store(t, "[terminal]\nwallpaper = false\n")
	if got := old.String("terminal.background"); got != "none" {
		t.Errorf("config.toml wallpaper = false gives %q, want none", got)
	}
	pinned, _, _ := store(t, "[terminal]\nwallpaper = false\nbackground = \"picture\"\n")
	if got := pinned.String("terminal.background"); got != "picture" {
		t.Errorf("config.toml background = %q, want picture", got)
	}
}

func TestLiveHiveSettings(t *testing.T) {
	s, _, _ := store(t, "")
	if got := s.String("terminal.motion"); got != "calm" {
		t.Errorf("motion default = %q, want calm", got)
	}
	for _, k := range []string{"terminal.hive_names", "terminal.hive_logo", "terminal.hive_heartbeat"} {
		if !s.Bool(k) {
			t.Errorf("%s default is off, want on", k)
		}
	}
	for k, v := range map[string]any{"terminal.background": "network", "terminal.motion": "wild"} {
		if err := s.Set(k, v); err == nil {
			t.Errorf("Set(%s, %v) accepted", k, v)
		}
	}
	whens := map[string]string{}
	for _, d := range s.Defs() {
		whens[d.Key] = d.When
	}
	for _, k := range []string{"terminal.motion", "terminal.hive_names", "terminal.hive_logo", "terminal.hive_heartbeat"} {
		if whens[k] != "terminal.background=live" {
			t.Errorf("%s shows when %q", k, whens[k])
		}
	}
	if whens["terminal.wallpaper_image"] != "terminal.background=image" {
		t.Errorf("the image row shows when %q", whens["terminal.wallpaper_image"])
	}
}

func TestObsoleteWordmarkPreferenceIsIgnoredWithoutRewriting(t *testing.T) {
	const key = "terminal.hive_wordmark_swap"
	text := "[terminal]\nhive_wordmark_swap = true\nmotion = \"lively\"\nhive_logo = true\n[ui]\nscale = 1.4\n"
	s, p, tp := store(t, text)
	if err := p.Set("set."+key, "true"); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("unrelated.preference", "keep me"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(filepath.Dir(tp), "prefs.json"))
	if err != nil {
		t.Fatal(err)
	}
	state := s.State()
	if _, ok := state.Values[key]; ok {
		t.Fatal("obsolete option remains effective")
	}
	if len(state.Problems) != 0 {
		t.Fatalf("old config no longer loads: %v", state.Problems)
	}
	for _, def := range s.Defs() {
		if def.Key == key {
			t.Fatal("obsolete control remains in Settings")
		}
	}
	if s.String("terminal.motion") != "lively" || !s.Bool("terminal.hive_logo") || s.Float("ui.scale") != 1.4 {
		t.Fatal("unrelated preferences changed")
	}
	if strings.Contains(s.TOMLSnippet(), "hive_wordmark_swap") {
		t.Fatal("obsolete option exported")
	}
	after, err := os.ReadFile(filepath.Join(filepath.Dir(tp), "prefs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("reading preferences rewrote them")
	}
	config, err := os.ReadFile(tp)
	if err != nil || string(config) != text {
		t.Fatal("configuration rewritten")
	}
}

func TestBackgroundFocusPreservesOpacity(t *testing.T) {
	s, p, tp := store(t, "")
	if s.Bool("terminal.background_focus") {
		t.Fatal("background focus should be optional")
	}
	if err := s.Set("terminal.wallpaper_opacity", 0.55); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("terminal.background_focus", true); err != nil {
		t.Fatal(err)
	}
	reopened := New(p, tp)
	if !reopened.Bool("terminal.background_focus") || reopened.Float("terminal.wallpaper_opacity") != 0.55 {
		t.Fatal("focus must persist independently of the chosen opacity")
	}
	if err := reopened.Set("terminal.background_focus", false); err != nil {
		t.Fatal(err)
	}
	if reopened.Float("terminal.wallpaper_opacity") != 0.55 {
		t.Fatal("leaving focus must preserve the chosen opacity")
	}
	pinned, _, _ := store(t, "[terminal]\nbackground_focus = true\n")
	if v := pinned.State().Values["terminal.background_focus"]; v.Value != true || v.Source != "toml" {
		t.Fatalf("focus is not configurable from TOML: %+v", v)
	}
}

func TestAgentAndKeyboardSettings(t *testing.T) {
	s, _, _ := store(t, "")
	for key, want := range map[string]any{"pair.opens": "right", "keyboard.leader": "ctrl+space"} {
		if v := s.State().Values[key]; v.Value != want || v.Source != "default" {
			t.Errorf("%s default = %+v; want %v", key, v, want)
		}
	}
	if l := s.List("council.leave_out"); len(l) != 0 {
		t.Errorf("council.leave_out default = %v; want everyone on the council", l)
	}
	for key, v := range map[string]any{"pair.opens": "down", "keyboard.leader": "alt+space", "council.leave_out": []string{"copilot"}} {
		if err := s.Set(key, v); err != nil {
			t.Errorf("Set(%s, %v): %v", key, v, err)
		}
	}
	if err := s.Set("pair.opens", "left"); err == nil {
		t.Error("pair.opens took a direction the workspace has no split for")
	}
	if err := s.Set("keyboard.leader", "q"); err == nil {
		t.Error("keyboard.leader took a plain letter, which would eat typing")
	}
}

func TestLegacyThemesRemainReadableWithoutASelector(t *testing.T) {
	s, _, _ := store(t, "")
	if v := s.State().Values["ui.theme"]; v.Value != "obsidian" || v.Source != "default" {
		t.Fatalf("new install theme = %+v", v)
	}
	for _, d := range s.Defs() {
		if d.Key == "ui.theme" && !d.NoRow {
			t.Fatal("legacy theme selector must stay hidden")
		}
		if d.Key == "ui.workspace_background" && d.When != "" {
			t.Fatal("atmosphere must not depend on a legacy theme value")
		}
	}

	for _, theme := range []string{"dark", "light", "one-dark", "catppuccin-mocha", "system", "obsidian"} {
		if err := s.Set("ui.theme", theme); err != nil {
			t.Fatal(err)
		}
		if s.String("ui.theme") != theme {
			t.Fatalf("explicit %s was replaced", theme)
		}
	}
	if err := s.Reset("ui.theme"); err != nil {
		t.Fatal(err)
	}
	if s.String("ui.theme") != "obsidian" {
		t.Fatal("reset must restore Obsidian")
	}
	pinned, _, _ := store(t, "[ui]\ntheme = \"dark\"\n")
	if v := pinned.State().Values["ui.theme"]; v.Value != "dark" || v.Source != "toml" {
		t.Fatalf("pinned theme = %+v", v)
	}
}

// The sweep writes on its own (one commit per note, with undo): its help
// must not promise that nothing is written until an accept.
func TestBrainSweepHelpSaysItWrites(t *testing.T) {
	const want = "Runs Claude Code in the background on each finished session; this uses your Claude quota or API credit. It adds what is worth keeping to the vault on its own, one git commit per note. Uncommitted changes in a file it writes (an agent's MEMORY.md, say) are committed first, in a commit of their own. Knowledge → Memories → Learning lists what was added, with undo."
	for _, d := range defs {
		if d.Key == "brain.sweep" {
			if d.Help != want {
				t.Fatalf("brain.sweep help = %q, want %q", d.Help, want)
			}
			return
		}
	}
	t.Fatal("no brain.sweep setting")
}

func TestSidebarAppearancePersistsIndependently(t *testing.T) {
	s, _, config := store(t, "")
	for key, value := range map[string]string{"sidebar.theme": "circuit", "sidebar.accent": "green", "sidebar.glow": "subtle"} {
		if err := s.Set(key, value); err != nil {
			t.Fatal(err)
		}
	}
	reopened := New(prefs.Open(filepath.Join(filepath.Dir(config), "prefs.json")), config)
	if reopened.String("sidebar.theme") != "circuit" || reopened.String("sidebar.accent") != "green" || reopened.String("sidebar.glow") != "subtle" {
		t.Fatal("sidebar preferences did not survive reopening")
	}
	for _, value := range []string{"leaves", "orion", "industrial", "aurora", "circuit", "wall", "living", "iris", "vault", "tidal", "scale"} {
		if err := reopened.Set("sidebar.theme", value); err != nil {
			t.Fatal(err)
		}
	}
	if err := reopened.Set("sidebar.theme", "unknown"); err == nil {
		t.Fatal("unknown theme accepted")
	}
	if err := reopened.Reset("sidebar.theme"); err != nil {
		t.Fatal(err)
	}
	if reopened.String("sidebar.theme") != "leaves" || reopened.String("sidebar.accent") != "green" {
		t.Fatal("reset should preserve independent accent")
	}
	if err := os.WriteFile(config, []byte("[sidebar]\ntheme = 'circuit'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Set("sidebar.theme", "wall"); err == nil {
		t.Fatal("config-owned theme must be read-only")
	}
	if reopened.String("sidebar.theme") != "circuit" {
		t.Fatal("config theme was not applied")
	}
}

func TestBugHuntModelReadFailures(t *testing.T) {
	const key = "bug_hunt.model"
	// Exercise the wire format. An explicit automatic choice and an unreadable
	// preference both have the value "", but only one authorizes a default.
	check := func(t *testing.T, s *Store, badConfig, badPreference bool) {
		t.Helper()
		b, err := json.Marshal(s.State())
		if err != nil {
			t.Fatal(err)
		}
		var st struct {
			ConfigError string
			Values      map[string]struct{ Invalid bool }
		}
		if err := json.Unmarshal(b, &st); err != nil {
			t.Fatal(err)
		}
		if (st.ConfigError != "") != badConfig || st.Values[key].Invalid != badPreference {
			t.Errorf("config error %q, invalid preference %v, want %v, %v", st.ConfigError, st.Values[key].Invalid, badConfig, badPreference)
		}
	}
	s, p, config := store(t, "[bug_hunt\nmodel = \"local/first\"")
	check(t, s, true, false)
	check(t, New(p, filepath.Dir(config)), true, false)
	if err := os.WriteFile(config, []byte("[ui]\nscale = \"invalid\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	check(t, s, false, false)
	for _, raw := range []string{"{", "\"bad model\"", "null"} {
		if err := p.Set(prefix+key, raw); err != nil {
			t.Fatal(err)
		}
		check(t, s, false, true)
	}
	_, _, pin := store(t, "[bug_hunt]\nmodel = \"local/first\"")
	check(t, New(p, pin), false, false)
	if err := s.Set(key, ""); err != nil {
		t.Fatal(err)
	}
	check(t, s, false, false)
	// Corrupt prefs.json is also different from first launch, even if the
	// app saves its current view before the user opens Bug hunt.
	path := filepath.Join(t.TempDir(), "prefs.json")
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := prefs.Open(path)
	s = New(broken, config)
	check(t, s, false, true)
	if err := broken.Set("set.startup.last", "\"sessions\""); err != nil {
		t.Fatal(err)
	}
	check(t, s, false, true)
	check(t, New(broken, pin), false, false)
	if err := s.Set(key, "local/second"); err != nil {
		t.Fatal(err)
	}
	check(t, s, false, false)
}

func TestBugHuntModelPreference(t *testing.T) {
	s, _, _ := store(t, "")
	const key = "bug_hunt.model"
	if v, ok := s.State().Values[key]; !ok || v.Value != "" || v.Source != "default" {
		t.Fatalf("expected automatic choice by default, got %+v", v)
	}
	const model = "local/coder:7b"
	if err := s.Set(key, model); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(key, "not a model"); err == nil {
		t.Fatal("accepted invalid model name")
	}
	pinned, _, _ := store(t, s.TOMLSnippet())
	if v := pinned.State().Values[key]; v.Value != model || v.Source != "toml" {
		t.Fatalf("bad exported model preference %+v", v)
	}
	if err := pinned.Set(key, ""); err == nil {
		t.Error("overwrote pinned model preference")
	}
	if err := s.Reset(key); err != nil || s.String(key) != "" {
		t.Fatalf("reset model: %v", err)
	}
}

func TestBugHuntMalformedSectionReportsModelProblem(t *testing.T) {
	for _, bad := range []string{`bug_hunt = "local/coder"`, "[[bug_hunt]]\nmodel = 'local/coder'"} {
		s, _, _ := store(t, bad+"\n[ui]\nscale = 1.2\n")
		st := s.State()
		// Leader B checks for a problem on this key before assuming that
		// the first eligible model was requested.
		if len(st.Problems) != 1 || !strings.HasPrefix(st.Problems[0], "bug_hunt.model:") {
			t.Errorf("%q had no model warning: %v", bad, st.Problems)
		}
		if st.ConfigError != "" || st.Values["ui.scale"].Value != 1.2 {
			t.Errorf("%q invalidated an unrelated setting: %+v", bad, st.Values["ui.scale"])
		}
	}
}

func TestBugHuntUsesLatestSharedPreference(t *testing.T) {
	desktop, _, config := store(t, "")
	const key = "bug_hunt.model"
	path := filepath.Join(filepath.Dir(config), "prefs.json")
	if err := desktop.Set(key, "local/first"); err != nil {
		t.Fatal(err)
	}
	server := New(prefs.Open(path), config)
	if err := desktop.Set(key, "local/second"); err != nil {
		t.Fatal(err)
	}
	if got := server.State().Values[key]; got.Invalid || got.Value != "local/second" {
		t.Errorf("other window still offers a previous model: %+v", got)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := server.State().Values[key]; !got.Invalid {
		t.Errorf("unreadable preferences authorized a model: %+v", got)
	}
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := server.State().Values[key]; got.Invalid || got.Value != "" {
		t.Errorf("did not pick up repaired and reset preferences: %+v", got)
	}
}
