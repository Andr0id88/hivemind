package models

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func homes(t *testing.T) agent.Homes {
	d := t.TempDir()
	return agent.Homes{Home: d, Claude: filepath.Join(d, ".claude"), Codex: filepath.Join(d, ".codex"), Copilot: filepath.Join(d, ".copilot")}
}

func TestClaudesDefaultIsTheNearestSettingsFile(t *testing.T) {
	h := homes(t)
	repo := filepath.Join(h.Home, "repo")
	if got := Default("claude", repo, h); got != (Current{}) {
		t.Errorf("nothing set: %+v", got)
	}
	user := filepath.Join(h.Claude, "settings.json")
	write(t, user, `{"theme": "dark", "model": "opus"}`)
	if got := Default("claude", repo, h); got != (Current{"opus", user}) {
		t.Errorf("user settings: %+v", got)
	}
	project := filepath.Join(repo, ".claude", "settings.json")
	write(t, project, `{"model": "sonnet"}`)
	if got := Default("claude", repo, h); got != (Current{"sonnet", project}) {
		t.Errorf("project settings: %+v", got)
	}
	local := filepath.Join(repo, ".claude", "settings.local.json")
	write(t, local, `{"permissions": {}}`) // no model here: the project's holds
	if got := Default("claude", repo, h); got != (Current{"sonnet", project}) {
		t.Errorf("local without a model: %+v", got)
	}
	write(t, local, `{"model": "haiku"}`)
	if got := Default("claude", repo, h); got != (Current{"haiku", local}) {
		t.Errorf("local settings: %+v", got)
	}
	write(t, local, `{not json`)
	if got := Default("claude", repo, h); got != (Current{"sonnet", project}) {
		t.Errorf("broken local settings: %+v", got)
	}
}

func TestCodexDefaultIsTheTopLevelModel(t *testing.T) {
	h := homes(t)
	if got := Default("codex", "", h); got != (Current{}) {
		t.Errorf("no config: %+v", got)
	}
	cfg := filepath.Join(h.Codex, "config.toml")
	write(t, cfg, "model = \"gpt-6.1-sol\"\n\n[profiles.fast]\nmodel = \"gpt-5.4-mini\"\n")
	if got := Default("codex", "", h); got != (Current{"gpt-6.1-sol", cfg}) {
		t.Errorf("config: %+v", got)
	}
	write(t, cfg, "[profiles.fast]\nmodel = \"gpt-5.4-mini\"\n")
	if got := Default("codex", "", h); got != (Current{}) {
		t.Errorf("only a profile's model: %+v", got)
	}
}

func TestCopilotDefaultIsItsSettingsModel(t *testing.T) {
	h := homes(t)
	s := filepath.Join(h.Copilot, "settings.json")
	write(t, s, `{"theme": "auto"}`)
	if got := Default("copilot", "", h); got != (Current{}) {
		t.Errorf("unset: %+v", got)
	}
	write(t, s, "// User settings.\n{\"model\": \"gpt-5.4\"}")
	if got := Default("copilot", "", h); got != (Current{"gpt-5.4", s}) {
		t.Errorf("set: %+v", got)
	}
}

func TestCodexCatalogIsItsListedModelsByPriority(t *testing.T) {
	h := homes(t)
	if got := CodexCatalog(h); len(got) != 0 {
		t.Errorf("no cache: %q", got)
	}
	write(t, filepath.Join(h.Codex, "models_cache.json"), `{"models": [
		{"slug": "gpt-6-astra", "visibility": "list", "priority": 2},
		{"slug": "codex-auto-review", "visibility": "hide", "priority": 1},
		{"slug": "gpt-6.1-sol", "visibility": "list", "priority": 1},
		{"slug": "", "visibility": "list", "priority": 0}]}`)
	if got := CodexCatalog(h); !reflect.DeepEqual(got, []string{"gpt-6.1-sol", "gpt-6-astra"}) {
		t.Errorf("catalog: %q", got)
	}
}

func TestCopilotCatalogIsTheModelListInItsHelp(t *testing.T) {
	help := "  `theme`: the look.\n    - \"auto\"\n\n" +
		"  `model`: AI model to use for Copilot CLI; can be changed with /model command or --model flag option.\n" +
		"    - \"claude-sonnet-5\"\n    - \"gpt-5.4\"\n\n" +
		"  `contextTier`: context window tier.\n    - \"default\"\n"
	if got := CopilotCatalog(help); !reflect.DeepEqual(got, []string{"claude-sonnet-5", "gpt-5.4"}) {
		t.Errorf("catalog: %q", got)
	}
	if got := CopilotCatalog("no models here"); len(got) != 0 {
		t.Errorf("no list: %q", got)
	}
}

func TestClaudeCatalogIsItsAliases(t *testing.T) {
	if got := ClaudeCatalog(); !reflect.DeepEqual(got, []string{"fable", "opus", "sonnet", "haiku"}) {
		t.Errorf("catalog: %q", got)
	}
}
