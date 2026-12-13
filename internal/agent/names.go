package agent

import (
	"os"
	"path/filepath"
)

// Info is one supported agent: the plain data the rest of the app reads
// instead of keeping its own list. Per-agent behaviour stays in each
// package's own switch; capabilities.go says what an agent cannot do.
type Info struct {
	ID   string // the id stored everywhere: "claude"
	Name string // shown in windows, settings and the CLI: "Claude Code"
	// Short is the name where the UI is narrow: "Claude".
	Short string
	// Binary is the command that starts it; not always its id ("agy").
	Binary string
	// HomeEnv is the environment variable that moves its configuration
	// home, "" when it reads none.
	HomeEnv string
	// DefaultHome is its configuration home relative to the user's home.
	DefaultHome string
	Letter      string // in a tmux status line
	Colour      string // in a tmux status line
	// Manual agents are never chosen automatically (routing, defaults):
	// only an explicit choice starts them.
	Manual bool
	// NoCost agents report tokens only; their usage is never priced.
	NoCost bool
}

// Registry is every supported agent, in the order they are shown.
var Registry = []Info{
	{ID: "claude", Name: "Claude Code", Short: "Claude", Binary: "claude", HomeEnv: "CLAUDE_CONFIG_DIR", DefaultHome: ".claude", Letter: "C", Colour: "#d95926"},
	{ID: "codex", Name: "Codex", Short: "Codex", Binary: "codex", HomeEnv: "CODEX_HOME", DefaultHome: ".codex", Letter: "X", Colour: "#199e70"},
	{ID: "copilot", Name: "Copilot CLI", Short: "Copilot", Binary: "copilot", HomeEnv: "COPILOT_HOME", DefaultHome: ".copilot", Letter: "P", Colour: "#9085e9"},
	{ID: "gemini", Name: "Gemini", Short: "Gemini", Binary: "agy", DefaultHome: filepath.Join(".gemini", "antigravity-cli"), Letter: "G", Colour: "#4285f4"},
	{ID: "opencode", Name: "opencode", Short: "opencode", Binary: "opencode", DefaultHome: filepath.Join(".local", "share", "opencode"), Letter: "O", Colour: "#e6b422", Manual: true, NoCost: true},
}

// IDs are the supported agents, in the order they are shown.
var IDs = func() []string {
	ids := make([]string, len(Registry))
	for i, a := range Registry {
		ids[i] = a.ID
	}
	return ids
}()

// Lookup is the registry entry for id.
func Lookup(id string) (Info, bool) {
	for _, a := range Registry {
		if a.ID == id {
			return a, true
		}
	}
	return Info{}, false
}

// DisplayName is an agent's name as the app shows it, or the id itself for
// one it does not know.
func DisplayName(id string) string {
	if a, ok := Lookup(id); ok {
		return a.Name
	}
	return id
}

// Binary is the command that starts an agent, "" for one it does not know.
func Binary(id string) string {
	a, _ := Lookup(id)
	return a.Binary
}

// Homes is where each agent keeps its own configuration, honouring the
// environment variables each CLI reads.
type Homes struct {
	Home, Claude, Codex, Copilot, Antigravity string
	// OpencodeData is opencode's data folder (its database and storage),
	// OpencodeConfig its configuration folder; both follow the XDG variables.
	OpencodeData, OpencodeConfig string
	// ClaudeJSON is Claude Code's .claude.json: in CLAUDE_CONFIG_DIR when
	// that is set, beside ~/.claude otherwise.
	ClaudeJSON string
}

// ConfigHomes resolves Homes from the environment.
func ConfigHomes() Homes {
	home, _ := os.UserHomeDir()
	dir := func(id string) string {
		a, _ := Lookup(id)
		if a.HomeEnv != "" {
			if v := os.Getenv(a.HomeEnv); v != "" {
				return v
			}
		}
		return filepath.Join(home, a.DefaultHome)
	}
	h := Homes{Home: home, Claude: dir("claude"), Codex: dir("codex"), Copilot: dir("copilot"), Antigravity: dir("gemini"),
		OpencodeData: OpencodeDataDir(), OpencodeConfig: OpencodeConfigDir(),
		ClaudeJSON: filepath.Join(home, ".claude.json")}
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		h.ClaudeJSON = filepath.Join(d, ".claude.json")
	}
	return h
}

// OpencodeDataDir is $XDG_DATA_HOME/opencode, ~/.local/share/opencode when
// that variable is unset.
func OpencodeDataDir() string {
	return xdgDir("XDG_DATA_HOME", filepath.Join(".local", "share"), "opencode")
}

// OpencodeConfigDir is $XDG_CONFIG_HOME/opencode, ~/.config/opencode when
// that variable is unset.
func OpencodeConfigDir() string { return xdgDir("XDG_CONFIG_HOME", ".config", "opencode") }

func xdgDir(env, def, name string) string {
	if v := os.Getenv(env); v != "" {
		return filepath.Join(v, name)
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, def, name)
}

// GeminiDir is ~/.gemini, the parent of Gemini's own home: agy reads its
// global rules (GEMINI.md, AGENTS.md), skills and MCP servers from there and
// from its config folder, not from ~/.gemini/antigravity-cli. "" when there
// is no Gemini home, so a caller never gets a relative path.
func (h Homes) GeminiDir() string {
	if h.Antigravity == "" {
		return ""
	}
	return filepath.Dir(h.Antigravity)
}

// GeminiConfig is ~/.gemini/config, agy's global customization folder
// (rules, skills/, mcp_config.json); "" when there is no Gemini home.
func (h Homes) GeminiConfig() string {
	if d := h.GeminiDir(); d != "" {
		return filepath.Join(d, "config")
	}
	return ""
}
