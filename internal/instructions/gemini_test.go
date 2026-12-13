package instructions

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func geminiHomes(home string) agent.Homes {
	return agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"),
		Copilot: filepath.Join(home, ".copilot"), Antigravity: filepath.Join(home, ".gemini", "antigravity-cli"),
		ClaudeJSON: filepath.Join(home, ".claude.json")}
}

func readers(m Matrix, name string) []string {
	for _, f := range m.Files {
		if f.Name == name {
			return f.ReadBy
		}
	}
	return nil
}

// agy walks from the working directory to the repository root loading
// GEMINI.md and AGENTS.md (its rules guide, read out of the binary on
// 2026-11-15). Copilot's own GEMINI.md credit stays.
func TestGeminiReadsProjectAgentsAndGeminiMD(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	write(t, filepath.Join(dir, "GEMINI.md"), "g\n")
	write(t, filepath.Join(dir, "AGENTS.md"), "a\n")
	m := ProjectWithHomes(dir, geminiHomes(home))
	if r := readers(m, "GEMINI.md"); !slices.Contains(r, "gemini") || !slices.Contains(r, "copilot") {
		t.Errorf("GEMINI.md read by %v", r)
	}
	if r := readers(m, "AGENTS.md"); !slices.Equal(r, []string{"claude", "codex", "copilot", "gemini", "opencode"}) {
		t.Errorf("AGENTS.md read by %v", r)
	}
	for _, f := range []string{"CLAUDE.md", "CLAUDE.local.md", ".claude/CLAUDE.md", "AGENTS.override.md", ".github/copilot-instructions.md"} {
		if slices.Contains(readers(m, f), "gemini") {
			t.Errorf("%s credited to Gemini", f)
		}
	}
	var reads []string
	for _, a := range m.Agents {
		if a.Agent == "gemini" {
			for _, f := range a.Reads {
				reads = append(reads, f.Name)
			}
		}
	}
	if !slices.Equal(reads, []string{"AGENTS.md", "GEMINI.md"}) {
		t.Errorf("Gemini reads %v", reads)
	}
}

// Global rules: ~/.gemini/GEMINI.md, ~/.gemini/AGENTS.md and their
// ~/.gemini/config/ counterparts (agy's changelog and rules guide), never
// inside its own home ~/.gemini/antigravity-cli.
func TestGeminiGlobalRules(t *testing.T) {
	home := t.TempDir()
	h := geminiHomes(home)
	write(t, filepath.Join(home, ".gemini", "config", "GEMINI.md"), "global\n")
	m := Global(h)
	want := map[string]string{
		"~/.gemini/GEMINI.md":        filepath.Join(home, ".gemini", "GEMINI.md"),
		"~/.gemini/AGENTS.md":        filepath.Join(home, ".gemini", "AGENTS.md"),
		"~/.gemini/config/GEMINI.md": filepath.Join(home, ".gemini", "config", "GEMINI.md"),
		"~/.gemini/config/AGENTS.md": filepath.Join(home, ".gemini", "config", "AGENTS.md"),
	}
	got := map[string]string{}
	for _, f := range m.Files {
		if slices.Contains(f.ReadBy, "gemini") {
			if !slices.Equal(f.ReadBy, []string{"gemini"}) {
				t.Errorf("%s read by %v", f.Name, f.ReadBy)
			}
			got[f.Name] = f.Path
		}
	}
	if len(got) != len(want) {
		t.Fatalf("Gemini global files = %v", got)
	}
	for n, p := range want {
		if got[n] != p {
			t.Errorf("%s at %q, want %q", n, got[n], p)
		}
	}
	for _, a := range m.Agents {
		if a.Agent == "gemini" && (len(a.Reads) != 1 || a.Reads[0].Name != "~/.gemini/config/GEMINI.md") {
			t.Errorf("Gemini global reads %+v", a.Reads)
		}
	}
	// A Homes without a Gemini home lists no Gemini files, rather than
	// paths relative to the working directory.
	h.Antigravity = ""
	for _, f := range Global(h).Files {
		if slices.Contains(f.ReadBy, "gemini") {
			t.Errorf("listed %s without a Gemini home", f.Path)
		}
	}
}

func TestInScopeAcceptsGeminiGlobalRulesOnly(t *testing.T) {
	home := t.TempDir()
	h := geminiHomes(home)
	dirs := GlobalDirs(h)
	for _, p := range []string{filepath.Join(home, ".gemini", "GEMINI.md"), filepath.Join(home, ".gemini", "config", "AGENTS.md")} {
		if !InScope(p, dirs) {
			t.Errorf("%s rejected", p)
		}
	}
	for _, p := range []string{filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"), filepath.Join(home, ".gemini", "config", "mcp_config.json"), filepath.Join(home, ".gemini", "oauth_creds.json")} {
		if InScope(p, dirs) {
			t.Errorf("%s accepted", p)
		}
	}
}
