package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func TestModelReasoningReportsLocalCapabilitiesAndErrors(t *testing.T) {
	h := agent.Homes{Codex: t.TempDir()}
	s := &ModelService{homes: h}
	if _, err := s.Reasoning("codex", "fixture"); err == nil {
		t.Fatal("read failure hidden")
	}
	if _, err := s.Reasoning("claude", "fixture"); err == nil {
		t.Fatal("invented provider support")
	}
	if err := os.WriteFile(filepath.Join(h.Codex, "models_cache.json"), []byte(`{"models":[{"slug":"fixture","supported_reasoning_levels":[{"effort":"high","description":"More thought"}]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.Reasoning("codex", "fixture")
	if err != nil || len(got.Choices) != 1 || got.Choices[0].Effort != "high" {
		t.Fatal(got, err)
	}
}
