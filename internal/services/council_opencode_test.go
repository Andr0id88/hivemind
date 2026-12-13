package services

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
)

func TestOpencodeCouncilUsesSettings(t *testing.T) {
	hub, h := modelsHub(t)
	s := NewCouncilService(hub, &hive.Runner{Store: h.Home, Bin: map[string]string{"claude": "/bin/true", "codex": "/bin/true", "copilot": "/bin/true", "opencode": "/bin/true"}})
	s.settings = settings.New(prefs.Open(filepath.Join(h.Home, "prefs.json")), filepath.Join(h.Home, "config.toml"))
	for _, key := range []string{"", "council.include", "council.leave_out"} {
		if key != "" {
			if err := s.settings.Set(key, []string{"opencode"}); err != nil {
				t.Fatal(err)
			}
		}
		plan, err := s.Plan()
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(plan.Agents, "opencode") != (key == "council.include") || plan.Synth == "opencode" {
			t.Fatalf("after %s: %+v", key, plan)
		}
	}
}
