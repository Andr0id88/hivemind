package skills

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// agy's personal skills are ~/.gemini/config/skills/<name>/SKILL.md (its
// customization guide, read out of the binary on 2026-11-15); its own home
// ~/.gemini/antigravity-cli holds none.
func TestGeminiSkillRoot(t *testing.T) {
	home := t.TempDir()
	h := agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"),
		Copilot: filepath.Join(home, ".copilot"), Antigravity: filepath.Join(home, ".gemini", "antigravity-cli")}
	r := RootsOf(h)
	want := []string{filepath.Join(home, ".gemini", "config", "skills")}
	if !slices.Equal(r["gemini"], want) {
		t.Fatalf("gemini roots = %v, want %v", r["gemini"], want)
	}
	mk(t, filepath.Join(home, ".claude", "skills", "review", "SKILL.md"), "---\nname: review\ndescription: Review a diff\n---\n")
	mk(t, filepath.Join(want[0], "deploy", "SKILL.md"), "---\nname: deploy\ndescription: Ship it\n---\n")
	var src Skill
	found := false
	for _, s := range Read(r) {
		if s.Agent == "gemini" && s.Name == "deploy" && s.Description == "Ship it" {
			found = true
		}
		if s.Agent == "claude" && s.Name == "review" {
			src = s
		}
	}
	if !found {
		t.Fatal("Gemini's skill not listed")
	}
	dst, err := Copy(r, src, "gemini")
	if err != nil || dst != filepath.Join(want[0], "review") {
		t.Fatalf("copy to Gemini = %q, %v", dst, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	// No Gemini home: no root, never a relative path.
	h.Antigravity = ""
	if r := RootsOf(h); len(r["gemini"]) != 0 {
		t.Fatalf("roots without a Gemini home = %v", r["gemini"])
	}
}
