package models

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// The shape `goophy configure` writes for opencode, models neutralised.
const opencodeJSON = `{
  "$schema": "https://opencode.ai/config.json",
  "enabled_providers": ["goophy"],
  "model": "goophy/local-coder",
  "provider": {
    "goophy": {
      "models": {
        "local-large": {"name": "Local Large", "limit": {"context": 128000, "output": 32000}, "reasoning": true,
          "variants": {"low": {"reasoningEffort": "low"}}},
        "local-coder": {"name": "local-coder", "limit": {"context": 1048576, "output": 32768}, "reasoning": true},
        "local-bare": {}
      }
    }
  }
}`

func opencodeHomes(t *testing.T, body string) agent.Homes {
	t.Helper()
	d := t.TempDir()
	if body != "" {
		if err := os.WriteFile(filepath.Join(d, "opencode.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return agent.Homes{OpencodeConfig: d}
}

func TestOpencodeDefaultIsTheModelKey(t *testing.T) {
	h := opencodeHomes(t, opencodeJSON)
	got := Default("opencode", "", h)
	if got.Model != "goophy/local-coder" || got.Source != filepath.Join(h.OpencodeConfig, "opencode.json") {
		t.Errorf("default = %+v", got)
	}
	for _, h := range []agent.Homes{opencodeHomes(t, ""), opencodeHomes(t, "{not json"), opencodeHomes(t, `{"provider":{}}`)} {
		if got := Default("opencode", "", h); got != (Current{}) {
			t.Errorf("default = %+v, want none", got)
		}
	}
	if !Supports("opencode") {
		t.Error("opencode is not supported")
	}
}

func TestOpencodeCatalogListsProviderModelsDefaultFirst(t *testing.T) {
	got, err := OpencodeCatalog(opencodeHomes(t, opencodeJSON))
	if err != nil {
		t.Fatal(err)
	}
	want := []Model{
		{ID: "goophy/local-coder", Name: "local-coder", Description: "Reasoning", Context: 1048576, Output: 32768},
		{ID: "goophy/local-bare", Name: "goophy/local-bare"},
		{ID: "goophy/local-large", Name: "Local Large", Description: "Reasoning", Context: 128000, Output: 32000},
	}
	if !slices.Equal(got, want) {
		t.Errorf("catalog = %v, want %v", got, want)
	}
}

func TestOpencodeCatalogWithoutFileIsEmptyAndInvalidJSONNamesIt(t *testing.T) {
	got, err := OpencodeCatalog(opencodeHomes(t, ""))
	if err != nil || len(got) != 0 {
		t.Errorf("absent file = %v, %v", got, err)
	}
	got, err = OpencodeCatalog(opencodeHomes(t, "{not json"))
	if err == nil || got != nil || !strings.Contains(err.Error(), "opencode.json") {
		t.Errorf("invalid file = %v, %v", got, err)
	}
}

func TestLocalOpencodeModelsUsesExactProviderSettings(t *testing.T) {
	// The runner pins the exact "provider" object in opencode.json. A
	// differently cased key must never make a remote provider look local.
	const local = `{"p":{"options":{"baseURL":"http://localhost:8080"},"models":{"m":{}}}}`
	const remote = `{"p":{"options":{"baseURL":"https://example.org"},"models":{"m":{}}}}`
	for _, data := range []string{
		`{"provider":` + remote + `,"Provider":` + local + `}`,
		`{"provider":` + local + `,"disabled_providers":["p"],"Disabled_providers":[]}`,
		`{"provider":{"p":{"options":{"baseURL":"https://example.org"},"Options":{"baseURL":"http://localhost:8080"},"models":{"m":{}}}}}`,
		`{"provider":{"p":{"options":{"baseURL":"http://localhost:8080"},"options":{},"models":{"m":{}}}}}`,
	} {
		ids, err := LocalOpencodeModels([]byte(data))
		if err != nil || len(ids) != 0 {
			t.Errorf("got %v, %v for %s", ids, err, data)
		}
	}
}

func TestOpencodeCatalogRejectsNullConfig(t *testing.T) {
	h := opencodeHomes(t, "null")
	if _, err := OpencodeCatalog(h); err == nil || !strings.Contains(err.Error(), "opencode.json") {
		t.Errorf("catalog error = %v", err)
	}
	if _, err := LocalOpencodeModels([]byte("null")); err == nil || !strings.Contains(err.Error(), "opencode.json") {
		t.Errorf("local model error = %v", err)
	}
}
