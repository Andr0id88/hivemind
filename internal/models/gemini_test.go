package models

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// What `agy models` writes to stdout (agy 1.5.9): one model per line, its
// id and its display name separated by a tab. The spinner goes to stderr.
const agyModels = "gemini-4-alpha-medium\tGemini 4 Alpha (Medium)\n" +
	"gemini-4-alpha-high\tGemini 4 Alpha (High)\n" +
	"\n" +
	"other-vendor-5-5-low\tOther Vendor 5.5 (Low)\n"

func TestGeminiCatalogIsTheIdsAgyModelsLists(t *testing.T) {
	got, err := GeminiCatalog(agyModels)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"gemini-4-alpha-medium", "gemini-4-alpha-high", "other-vendor-5-5-low"}; !slices.Equal(got, want) {
		t.Errorf("catalog = %v", got)
	}
	// A spinner line that reached stdout, carriage returns and duplicates
	// are not models.
	got, err = GeminiCatalog("\r⠋ Fetching available models...\r\x1b[K" + "gemini-4-alpha-medium\tGemini 4 Alpha (Medium)\r\n" + "gemini-4-alpha-high\tGemini 4 Alpha (High)\n" + "gemini-4-alpha-high\tGemini 4 Alpha (High)\n")
	if err != nil || !slices.Equal(got, []string{"gemini-4-alpha-medium", "gemini-4-alpha-high"}) {
		t.Errorf("catalog = %v, %v", got, err)
	}
}

// A listing with no model in it is an error that says what agy wrote, never
// an empty catalog.
func TestGeminiCatalogWithoutModelsIsAnError(t *testing.T) {
	for _, out := range []string{"", "\n\n", "Error: you are not signed in. Run agy to sign in.\n"} {
		got, err := GeminiCatalog(out)
		if err == nil || got != nil {
			t.Errorf("%q: %v, %v", out, got, err)
		}
	}
	_, err := GeminiCatalog("Error: you are not signed in.\n")
	if err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Errorf("error does not say what agy wrote: %v", err)
	}
}

// agy keeps no model in a settings file (none was found in its data root or
// ~/.gemini): it starts with its own default.
func TestGeminiDefaultIsItsOwn(t *testing.T) {
	home := t.TempDir()
	h := agent.Homes{Home: home, Antigravity: filepath.Join(home, ".gemini", "antigravity-cli")}
	if got := Default("gemini", "", h); got != (Current{}) {
		t.Errorf("default = %+v", got)
	}
	if !Supports("gemini") {
		t.Error("Supports does not name gemini")
	}
}
