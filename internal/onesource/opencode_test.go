package onesource

import (
	"path/filepath"
	"slices"
	"testing"
)

// The global source renders into opencode's own <config>/AGENTS.md, and a
// repository's AGENTS.md is credited to opencode too (opencode 2.5.0,
// observed 2026-12-09).
func TestGlobalAndRepoScopesIncludeOpencode(t *testing.T) {
	v := setup(t)
	v.homes.OpencodeConfig = filepath.Join(v.homes.Home, "xdg", "opencode")
	sc := Global(v.cfg, v.homes)
	var oc *Target
	for i := range sc.Targets {
		if slices.Contains(sc.Targets[i].ReadBy, "opencode") {
			oc = &sc.Targets[i]
		}
	}
	want := filepath.Join(v.homes.OpencodeConfig, "AGENTS.md")
	if oc == nil || oc.Path != want || !slices.Equal(oc.ReadBy, []string{"opencode"}) || oc.Name != "~/.config/opencode/AGENTS.md" {
		t.Fatalf("opencode target = %+v in %+v", oc, sc.Targets)
	}
	v.homes.OpencodeConfig = ""
	for _, x := range Global(v.cfg, v.homes).Targets {
		if slices.Contains(x.ReadBy, "opencode") {
			t.Fatalf("opencode target without a config folder: %+v", x)
		}
	}
	repo := Repo(v.cfg, t.TempDir())
	if r := repo.Targets[0].ReadBy; !slices.Contains(r, "opencode") {
		t.Errorf("repo AGENTS.md read by %v", r)
	}
}
