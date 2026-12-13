package skills

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// opencode 2.5.0 (observed 2026-12-09) lists skills from <config>/skills,
// its own folder, and from ~/.agents/skills, shared with Codex and Copilot.
// It also reads ~/.claude/skills, which is Claude's and stays Claude's root.
func TestOpencodeSkillRoots(t *testing.T) {
	home := t.TempDir()
	h := agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"),
		Copilot: filepath.Join(home, ".copilot"), OpencodeConfig: filepath.Join(home, "xdg", "opencode")}
	r := RootsOf(h)
	want := []string{filepath.Join(h.OpencodeConfig, "skills"), filepath.Join(home, ".agents", "skills")}
	if !slices.Equal(r["opencode"], want) {
		t.Fatalf("opencode roots = %v, want %v", r["opencode"], want)
	}
	mk(t, filepath.Join(want[0], "deploy", "SKILL.md"), "---\nname: deploy\ndescription: Ship it\n---\n")
	found := false
	for _, s := range Read(r) {
		if s.Agent == "opencode" && s.Name == "deploy" && s.Dir == filepath.Join(want[0], "deploy") {
			found = true
		}
	}
	if !found {
		t.Fatal("opencode's skill not listed")
	}
	h.OpencodeConfig = ""
	if r := RootsOf(h); len(r["opencode"]) != 0 {
		t.Fatalf("roots without an opencode config folder = %v", r["opencode"])
	}
}
