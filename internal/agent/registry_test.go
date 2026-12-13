package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The display strings are what the window, settings and CLI show for the
// three existing agents; the registry must not change a letter of them.
func TestRegistryKeepsExistingAgentsAndAddsAntigravityFourth(t *testing.T) {
	if want := []string{"claude", "codex", "copilot", "gemini", "opencode"}; !slices.Equal(IDs, want) {
		t.Fatalf("IDs = %v, want %v", IDs, want)
	}
	for id, want := range map[string]string{"claude": "Claude Code", "codex": "Codex", "copilot": "Copilot CLI", "gemini": "Gemini", "not-an-agent": "not-an-agent"} {
		if got := DisplayName(id); got != want {
			t.Errorf("DisplayName(%q) = %q, want %q", id, got, want)
		}
	}
	for id, want := range map[string]string{"claude": "claude", "codex": "codex", "copilot": "copilot", "gemini": "agy", "not-an-agent": ""} {
		if got := Binary(id); got != want {
			t.Errorf("Binary(%q) = %q, want %q", id, got, want)
		}
	}
	a, ok := Lookup("gemini")
	if !ok || a.Short != "Gemini" || a.Letter != "G" || a.Colour != "#4285f4" || a.HomeEnv != "" {
		t.Fatalf("antigravity entry: %+v", a)
	}
	for i, a := range Registry {
		if a.ID == "" || a.Name == "" || a.Short == "" || a.Binary == "" || a.DefaultHome == "" || a.Letter == "" || a.Colour == "" {
			t.Errorf("registry entry %d is incomplete: %+v", i, a)
		}
	}
}

func TestConfigHomesFromRegistry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "COPILOT_HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(k, "")
	}
	h := ConfigHomes()
	want := Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), Copilot: filepath.Join(home, ".copilot"),
		Antigravity: filepath.Join(home, ".gemini", "antigravity-cli"), ClaudeJSON: filepath.Join(home, ".claude.json"),
		OpencodeData: filepath.Join(home, ".local", "share", "opencode"), OpencodeConfig: filepath.Join(home, ".config", "opencode")}
	if h != want {
		t.Fatalf("defaults:\n got %+v\nwant %+v", h, want)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "/x/claude")
	t.Setenv("CODEX_HOME", "/x/codex")
	t.Setenv("COPILOT_HOME", "/x/copilot")
	h = ConfigHomes()
	if h.Claude != "/x/claude" || h.Codex != "/x/codex" || h.Copilot != "/x/copilot" || h.ClaudeJSON != "/x/claude/.claude.json" || h.Antigravity != filepath.Join(home, ".gemini", "antigravity-cli") {
		t.Fatalf("environment overrides: %+v", h)
	}
}

// Every declaration names a registered agent, a known capability and a
// reason the UI can show.
func TestUnsupportedDeclarationsAreWellFormed(t *testing.T) {
	for id, caps := range Unsupported {
		if _, ok := Lookup(id); !ok {
			t.Errorf("Unsupported names %q, which is not in the registry", id)
		}
		for c, why := range caps {
			if !slices.Contains(Capabilities, c) {
				t.Errorf("Unsupported[%s] names unknown capability %q", id, c)
			}
			if why == "" {
				t.Errorf("Unsupported[%s][%s] has no reason", id, c)
			}
		}
	}
}

// agents.ts is the frontend's static copy of the registry: same ids, same
// names, same manual flag, same order.
func TestFrontendAgentsMatchRegistry(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "agents.ts"))
	if err != nil {
		t.Fatal(err)
	}
	entry := regexp.MustCompile(`\{\s*id:\s*"([^"]+)",\s*name:\s*"([^"]+)"(,\s*manual:\s*true)?\s*\}`)
	var got [][3]string
	for _, m := range entry.FindAllStringSubmatch(string(b), -1) {
		got = append(got, [3]string{m[1], m[2], fmt.Sprint(m[3] != "")})
	}
	var want [][3]string
	for _, a := range Registry {
		want = append(want, [3]string{a.ID, a.Name, fmt.Sprint(a.Manual)})
	}
	if !slices.Equal(got, want) {
		t.Fatalf("agents.ts lists %v, the registry %v", got, want)
	}
}

// Antigravity's headless run is declared unavailable with this exact reason
// (design capability 7, decided 2026-11-15); the frontend shows the same text.
func TestAntigravityHeadlessReason(t *testing.T) {
	const want = "Gemini cannot be limited to read-only runs (its MCP servers cannot be turned off per run)"
	if got := Unsupported["gemini"][CapHeadless]; got != want {
		t.Fatalf("reason = %q", got)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "agents.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), want) {
		t.Fatal("agents.ts does not carry the headless reason text")
	}
}

// agy keeps its global rules, skills and MCP servers in ~/.gemini/config,
// beside its own home (~/.gemini/antigravity-cli), not inside it. A Homes
// without that home has none: never a relative path.
func TestGeminiDirIsTheParentOfItsHome(t *testing.T) {
	h := Homes{Antigravity: filepath.Join("/h", ".gemini", "antigravity-cli")}
	if got := h.GeminiDir(); got != filepath.Join("/h", ".gemini") {
		t.Fatalf("GeminiDir = %q", got)
	}
	if got := h.GeminiConfig(); got != filepath.Join("/h", ".gemini", "config") {
		t.Fatalf("GeminiConfig = %q", got)
	}
	if got := (Homes{}).GeminiDir(); got != "" {
		t.Fatalf("empty Homes: GeminiDir = %q, want \"\"", got)
	}
	if got := (Homes{}).GeminiConfig(); got != "" {
		t.Fatalf("empty Homes: GeminiConfig = %q, want \"\"", got)
	}
}

func TestOpencodeHomesFollowXDG(t *testing.T) {
	t.Setenv("HOME", "/h")
	t.Setenv("XDG_DATA_HOME", "/x/data")
	t.Setenv("XDG_CONFIG_HOME", "/x/cfg")
	h := ConfigHomes()
	if h.OpencodeData != "/x/data/opencode" || h.OpencodeConfig != "/x/cfg/opencode" {
		t.Fatalf("with XDG set: %+v", h)
	}
	if OpencodeDataDir() != "/x/data/opencode" || OpencodeConfigDir() != "/x/cfg/opencode" {
		t.Fatalf("dir helpers with XDG set: %q %q", OpencodeDataDir(), OpencodeConfigDir())
	}
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	h = ConfigHomes()
	if h.OpencodeData != "/h/.local/share/opencode" || h.OpencodeConfig != "/h/.config/opencode" {
		t.Fatalf("with XDG unset: %+v", h)
	}
}

func TestOnlyOpencodeIsManualAndNoCost(t *testing.T) {
	for _, a := range Registry {
		want := a.ID == "opencode"
		if a.Manual != want || a.NoCost != want {
			t.Errorf("%s: Manual=%v NoCost=%v, want both %v", a.ID, a.Manual, a.NoCost, want)
		}
	}
}
