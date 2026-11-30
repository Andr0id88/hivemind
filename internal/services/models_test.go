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
	want := []ModelChoice{{"claude-opus-5-5", true}, {"claude-sonnet-5-5", true}, {"fable", false}, {"opus", false}, {"sonnet", false}, {"haiku", false}}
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
	if !reflect.DeepEqual(got.Models, []ModelChoice{{"gpt-5.4", false}}) || calls != 2 {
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
