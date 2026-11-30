package onesource

import (
	"os"
	"path/filepath"
	"testing"
)

// The global source renders into ~/.gemini/config/GEMINI.md for Gemini,
// agy's own global rules file (not the old Gemini CLI's ~/.gemini/GEMINI.md),
// through the same previewed, revision-checked write as the others.
func TestGlobalScopeRendersIntoGeminiRules(t *testing.T) {
	v := setup(t)
	v.homes.Antigravity = filepath.Join(v.homes.Home, ".gemini", "antigravity-cli")
	sc := Global(v.cfg, v.homes)
	var gem *Target
	for i := range sc.Targets {
		if sc.Targets[i].Name == "~/.gemini/config/GEMINI.md" {
			gem = &sc.Targets[i]
		}
	}
	want := filepath.Join(v.homes.Home, ".gemini", "config", "GEMINI.md")
	if gem == nil || gem.Path != want || len(gem.ReadBy) != 1 || gem.ReadBy[0] != "gemini" {
		t.Fatalf("Gemini target = %+v in %+v", gem, sc.Targets)
	}
	if len(sc.Targets) != 4 || sc.Targets[3].Name != gem.Name {
		t.Fatalf("Gemini is not appended after the other three: %+v", sc.Targets)
	}
	os.MkdirAll(filepath.Dir(sc.Source), 0o755)
	os.WriteFile(sc.Source, []byte("be careful\n"), 0o644)
	os.MkdirAll(filepath.Dir(want), 0o755)
	if got := state(t, v.e.Status(sc), gem.Name); got != string(Missing) {
		t.Fatalf("state = %s", got)
	}
	p, err := v.e.Preview(sc, want)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.e.Write(sc, p); err != nil {
		t.Fatal(err)
	}
	if got := state(t, v.e.Status(sc), gem.Name); got != string(InSync) {
		t.Fatalf("after write: %s", got)
	}
	// No Gemini home: no Gemini target.
	v.homes.Antigravity = ""
	if sc := Global(v.cfg, v.homes); len(sc.Targets) != 3 {
		t.Fatalf("targets without a Gemini home = %+v", sc.Targets)
	}
}

// agy also loads ~/.gemini/GEMINI.md beside the managed target. When that
// file is there, the Gemini row says so in plain words; it is never written.
func TestGeminiTargetNotesTheOtherGlobalRulesFile(t *testing.T) {
	v := setup(t)
	v.homes.Antigravity = filepath.Join(v.homes.Home, ".gemini", "antigravity-cli")
	sc := Global(v.cfg, v.homes)
	also := func() map[string]string {
		m := map[string]string{}
		for _, x := range v.e.Status(sc).Targets {
			m[x.Name] = x.Also
		}
		return m
	}
	for name, a := range also() {
		if a != "" {
			t.Fatalf("%s notes %q while ~/.gemini/GEMINI.md is absent", name, a)
		}
	}
	old := filepath.Join(v.homes.Home, ".gemini", "GEMINI.md")
	os.MkdirAll(filepath.Dir(old), 0o755)
	os.WriteFile(old, []byte("old rules\n"), 0o644)
	got := also()
	if got["~/.gemini/config/GEMINI.md"] != "Gemini also loads ~/.gemini/GEMINI.md." {
		t.Fatalf("Gemini row note = %q", got["~/.gemini/config/GEMINI.md"])
	}
	for name, a := range got {
		if name != "~/.gemini/config/GEMINI.md" && a != "" {
			t.Fatalf("%s notes %q", name, a)
		}
	}
	if b, _ := os.ReadFile(old); string(b) != "old rules\n" {
		t.Fatalf("~/.gemini/GEMINI.md changed: %q", b)
	}
}
