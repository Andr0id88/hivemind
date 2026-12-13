package services

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/overview"
)

func modelsHub(t *testing.T) (*overview.Hub, agent.Homes) {
	t.Helper()
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	return hub, agent.Homes{Home: dir, Claude: filepath.Join(dir, ".claude"), Codex: filepath.Join(dir, ".codex"), Copilot: filepath.Join(dir, ".copilot")}
}

func TestChoicesAreRecentFirstThenTheCatalog(t *testing.T) {
	hub, h := modelsHub(t)
	os.MkdirAll(h.Claude, 0o755)
	os.WriteFile(filepath.Join(h.Claude, "settings.json"), []byte(`{"model": "opus"}`), 0o600)
	t0 := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	hub.Store.Apply("f", storeState(), []agent.Event{
		agent.Usage{Agent: "claude", Key: "1", Model: "claude-sonnet-5-5", At: t0, Output: 1},
		agent.Usage{Agent: "claude", Key: "2", Model: "claude-opus-5-5", At: t0.Add(time.Minute), Output: 1},
	})
	s := NewModelService(hub)
	s.homes = h
	got, err := s.Choices("claude", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := (models.Current{Model: "opus", Source: filepath.Join(h.Claude, "settings.json")}); got.Current != want {
		t.Errorf("current = %+v", got.Current)
	}
	want := []ModelChoice{{Name: "claude-opus-5-5", Recent: true}, {Name: "claude-sonnet-5-5", Recent: true}, {Name: "fable"}, {Name: "opus"}, {Name: "sonnet"}, {Name: "haiku"}}
	if !reflect.DeepEqual(got.Models, want) {
		t.Errorf("models = %+v", got.Models)
	}
}

func TestCopilotsHelpIsReadOnceItWorks(t *testing.T) {
	hub, h := modelsHub(t)
	s := NewModelService(hub)
	s.homes = h
	calls := 0
	s.copilotHelp = func() (string, error) {
		calls++
		if calls == 1 {
			return "", errors.New("not on PATH yet")
		}
		return "  `model`: AI model.\n    - \"gpt-5.4\"\n\n", nil
	}
	if got, err := s.Choices("copilot", ""); err != nil || len(got.Models) != 0 || got.Models == nil {
		t.Errorf("failed help: %#v, %v", got.Models, err)
	}
	s.Choices("copilot", "")
	got, _ := s.Choices("copilot", "")
	if !reflect.DeepEqual(got.Models, []ModelChoice{{Name: "gpt-5.4"}}) || calls != 2 {
		t.Errorf("models = %+v after %d calls", got.Models, calls)
	}
}

func TestChoicesForAShellOrAnUnknownAgentAreEmpty(t *testing.T) {
	hub, h := modelsHub(t)
	s := NewModelService(hub)
	s.homes = h
	for _, a := range []string{"shell", "rm -rf"} {
		if _, err := s.Choices(a, ""); err == nil {
			t.Errorf("%q accepted", a)
		}
	}
}

func TestOpencodeChoicesAreTheConfiguredModelsAndAnInvalidFileIsReported(t *testing.T) {
	hub, h := modelsHub(t)
	h.OpencodeConfig = filepath.Join(h.Home, "oc")
	os.MkdirAll(h.OpencodeConfig, 0o755)
	cfg := filepath.Join(h.OpencodeConfig, "opencode.json")
	os.WriteFile(cfg, []byte(`{"model":"goophy/local-coder","provider":{"goophy":{"models":{"local-large":{"name":"x"},"local-coder":{}}}}}`), 0o600)
	s := NewModelService(hub)
	s.homes = h
	got, err := s.Choices("opencode", "")
	if err != nil {
		t.Fatal(err)
	}
	if want := (models.Current{Model: "goophy/local-coder", Source: cfg}); got.Current != want {
		t.Errorf("current = %+v", got.Current)
	}
	if want := []ModelChoice{{Name: "goophy/local-coder", Details: &models.Model{ID: "goophy/local-coder", Name: "goophy/local-coder"}}, {Name: "goophy/local-large", Details: &models.Model{ID: "goophy/local-large", Name: "x"}}}; !reflect.DeepEqual(got.Models, want) {
		t.Errorf("models = %+v", got.Models)
	}
	os.WriteFile(cfg, []byte("{nope"), 0o600)
	got, err = s.Choices("opencode", "")
	if err != nil || got.CatalogError == "" || len(got.Models) != 0 {
		t.Errorf("invalid = %+v, %v", got, err)
	}
}

func TestOpencodeRecentModelsNeedProvider(t *testing.T) {
	hub, h := modelsHub(t)
	h.OpencodeConfig = h.Home
	if err := os.WriteFile(filepath.Join(h.Home, "opencode.json"), []byte(`{"model":"local/a","provider":{"local":{"models":{"a":{},"b":{}}},"other":{"models":{"a":{}}}},"enabled_providers":["local"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := hub.Store.Apply("f", storeState(), []agent.Event{agent.Usage{Agent: "opencode", Key: "k", Model: "b", At: time.Now(), Output: 1}}); err != nil {
		t.Fatal(err)
	}
	s := NewModelService(hub)
	s.homes = h
	got, err := s.Choices("opencode", "")
	want := []ModelChoice{{Name: "local/b", Recent: true, Details: &models.Model{ID: "local/b", Name: "local/b"}}, {Name: "local/a", Details: &models.Model{ID: "local/a", Name: "local/a"}}}
	if err != nil || !reflect.DeepEqual(got.Models, want) {
		t.Fatalf("choices %+v, want %+v, error %v", got, want, err)
	}
}

func TestOpencodeProviderDetailsFollowRecentModels(t *testing.T) {
	hub, h := modelsHub(t)
	h.OpencodeConfig = h.Home
	cfg := `{"model":"local/a","provider":{"local":{"name":"Local proxy","models":{"a":{"name":"Default","description":"Small and quick"},"b":{"name":"Vision","reasoning":true,"tool_call":true,"modalities":{"input":["text","image"]},"limit":{"context":131072,"output":8192}}}},"other":{"models":{"a":{"name":"Another"}}}}}`
	if err := os.WriteFile(filepath.Join(h.Home, "opencode.json"), []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	if err := hub.Store.Apply("f", storeState(), []agent.Event{agent.Usage{Agent: "opencode", Key: "k", Model: "b", At: time.Now(), Output: 1}}); err != nil {
		t.Fatal(err)
	}
	s := NewModelService(hub)
	s.homes = h
	got, err := s.Choices("opencode", "")
	if err != nil || len(got.Models) != 3 {
		t.Fatalf("choices: %+v, %v", got, err)
	}
	first := got.Models[0]
	d := first.Details
	if !first.Recent || first.Name != "local/b" || d == nil || d.Name != "Vision" || d.Provider != "Local proxy" || d.Context != 131072 || d.Output != 8192 || d.Description != "Reasoning · Tools · Image input" {
		t.Fatalf("first: %+v, details: %+v", first, d)
	}
	if got.Models[1].Details.Description != "Small and quick" || got.Models[2].Details.Name != "Another" {
		t.Errorf("wrong provider metadata: %+v", got.Models)
	}
}
