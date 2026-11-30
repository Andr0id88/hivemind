package knowledgebundle

import (
	"archive/zip"
	"bytes"
	"maps"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// A new bundle names every registered agent's adapter.
func TestBuildNamesEveryRegisteredAgent(t *testing.T) {
	b, err := Build("global", []File{{Path: "vault/MEMORY.md", Data: []byte("x")}}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{}
	for _, id := range agent.IDs {
		want[id] = 1
	}
	if !maps.Equal(b.Manifest.Adapters, want) {
		t.Fatalf("adapters = %v, want %v", b.Manifest.Adapters, want)
	}
	raw, err := Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(raw); err != nil {
		t.Fatal(err)
	}
}

// A bundle exported before Gemini existed (three adapters, byte for byte as
// those versions wrote the manifest) still imports.
func TestDecodesBundleFromThreeAgentVersions(t *testing.T) {
	body := []byte("# Shared memory\n")
	manifest := `{
  "version": 1,
  "created": "2026-11-02T10:00:00Z",
  "scope": "global",
  "selections": [
    "vault"
  ],
  "adapters": {
    "claude": 1,
    "codex": 1,
    "copilot": 1
  },
  "syncRequested": false,
  "entries": [
    {
      "path": "vault/MEMORY.md",
      "size": 16,
      "sha256": "` + Hash(body) + `"
    }
  ],
  "omissions": []
}`
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("manifest.json")
	f.Write([]byte(manifest))
	f, _ = w.Create("vault/MEMORY.md")
	f.Write(body)
	w.Close()
	b, err := Decode(buf.Bytes())
	if err != nil {
		t.Fatalf("old bundle rejected: %v", err)
	}
	if len(b.Manifest.Adapters) != 3 || len(b.Files) != 1 || string(b.Files[0].Data) != string(body) {
		t.Fatalf("decoded %+v", b.Manifest)
	}
}

// Adapter metadata still refuses what it does not know: an unregistered
// agent, another adapter version, or one of the original three missing.
func TestAdapterMetadataRefusesUnknown(t *testing.T) {
	b, err := Build("global", []File{{Path: "vault/MEMORY.md", Data: []byte("safe")}}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, adapters := range map[string]map[string]int{
		"unknown agent":   {"claude": 1, "codex": 1, "copilot": 1, "not-an-agent": 1},
		"future version":  {"claude": 1, "codex": 1, "copilot": 1, "gemini": 2},
		"missing copilot": {"claude": 1, "codex": 1, "gemini": 1},
		"empty":           {},
	} {
		m := b.Manifest
		m.Adapters = adapters
		if _, err := Decode(malicious(t, m, "vault/MEMORY.md", []byte("safe"), false)); err == nil {
			t.Errorf("%s: accepted adapters %v", name, adapters)
		}
	}
}
