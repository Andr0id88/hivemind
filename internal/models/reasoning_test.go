package models

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func TestCodexReasoningUsesExactAdvertisedModelAndEffort(t *testing.T) {
	h := agent.Homes{Codex: t.TempDir()}
	cache := `{"fetched_at":"2026-11-04T10:00:00Z","client_version":"fixture","models":[{"slug":"fixture-model","default_reasoning_level":"medium","supported_reasoning_levels":[{"effort":"low","description":"Faster"},{"effort":"medium","description":"Balanced"},{"effort":"ultra","description":"More reasoning"}]}]}`
	if err := os.WriteFile(filepath.Join(h.Codex, "models_cache.json"), []byte(cache), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := CodexReasoning(h, "fixture-model")
	if err != nil || len(got.Choices) != 3 || got.Default != "medium" || got.ClientVersion != "fixture" || got.FetchedAt == "" {
		t.Fatal(got, err)
	}
	if err = ValidateCodexReasoning(h, "fixture-model", "ultra"); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"fixture-model", "max"}, {"other-model", "medium"}, {"", "medium"}} {
		if err = ValidateCodexReasoning(h, pair[0], pair[1]); err == nil {
			t.Fatal("unadvertised choice accepted", pair)
		}
	}
	if err = ValidateCodexReasoning(agent.Homes{}, "", ""); err != nil {
		t.Fatal("default should not require a cache", err)
	}
}

func TestCodexReasoningDoesNotReportFailedReadsAsUnsupported(t *testing.T) {
	h := agent.Homes{Codex: t.TempDir()}
	if _, err := CodexReasoning(h, "fixture-model"); err == nil {
		t.Fatal("missing cache became empty success")
	}
	for _, data := range []string{
		`{`,
		`{"models":[{"slug":"fixture-model","supported_reasoning_levels":[]}]}`,
		`{"models":[{"slug":"fixture-model","supported_reasoning_levels":[{"effort":"high\n-c unsafe=true"}]}]}`,
		`{"models":[{"slug":"fixture-model","supported_reasoning_levels":[{"effort":"high"}]},{"slug":"fixture-model","supported_reasoning_levels":[{"effort":"low"}]}]}`,
	} {
		if err := os.WriteFile(filepath.Join(h.Codex, "models_cache.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := CodexReasoning(h, "fixture-model"); err == nil {
			t.Fatal("ambiguous or unavailable metadata accepted", data)
		}
	}
}
