package instructions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/pelletier/go-toml/v2"
)

// Audit predicts file discovery from disk. It never claims a live session
// loaded a file, and never executes an agent or expands instruction imports.
type Audit struct {
	Agent string      `json:"agent"`
	Mode  string      `json:"mode"`
	Files []AuditFile `json:"files"`
	Notes []string    `json:"notes"`
}
type AuditFile struct {
	Path   string `json:"path"`
	State  string `json:"state"` // expected, ignored, missing, unknown
	Reason string `json:"reason"`
}

func ancestors(dir string) []string {
	var out []string
	for p := filepath.Clean(dir); ; p = filepath.Dir(p) {
		out = append(out, p)
		if filepath.Dir(p) == p {
			break
		}
	}
	slices.Reverse(out)
	return out
}
func (a *Audit) file(path, state, reason string) {
	f := stat(filepath.Base(path), path, nil)
	if f.Error != "" {
		state = "unknown"
		reason = f.Error
	} else if !f.Exists {
		state = "missing"
		reason = "File does not exist"
	} else if f.Size == 0 {
		state = "ignored"
		reason = "File is empty"
	}
	a.Files = append(a.Files, AuditFile{path, state, reason})
}

func AuditFiles(scope string, h agent.Homes) []Audit {
	claude := Audit{Agent: "claude", Mode: "claude-md-or-agents-md", Files: []AuditFile{}, Notes: []string{
		"Expected startup files, not evidence from a running session. Imports, path-scoped rules and native memory may add context.",
		"AGENTS.md discovery requires Claude Code 2.1.277 or later and its built-in instruction plugin. Launch flags and managed settings may change this result.",
	}}
	p := filepath.Join(h.Claude, "settings.json")
	var settings struct {
		PluginConfigs map[string]struct {
			Options struct {
				InstructionFiles string `json:"instructionFiles"`
			} `json:"options"`
		} `json:"pluginConfigs"`
		EnabledPlugins map[string]bool `json:"enabledPlugins"`
	}
	if b, err := os.ReadFile(p); err == nil {
		if err = json.Unmarshal(b, &settings); err != nil {
			claude.Notes = append(claude.Notes, "Cannot parse "+p+": "+err.Error())
			claude.Mode = "unknown"
		} else {
			for _, id := range []string{"agents-md@builtin", "cc-plugin-agents-md@builtin"} {
				if c, ok := settings.PluginConfigs[id]; ok && c.Options.InstructionFiles != "" {
					claude.Mode = c.Options.InstructionFiles
				}
				if enabled, ok := settings.EnabledPlugins[id]; ok && !enabled {
					claude.Mode = "claude-md"
				}
			}
		}
	} else if !os.IsNotExist(err) {
		claude.Mode = "unknown"
		claude.Notes = append(claude.Notes, "Cannot read "+p+": "+err.Error())
	}
	claude.Notes = append(claude.Notes, "Discovery setting: "+p+" (or CLI default when absent).")
	state, why := "expected", "Personal instructions"
	if claude.Mode == "managed-only" {
		state, why = "ignored", "Project instructions is set to managed-only"
	}
	if claude.Mode == "unknown" {
		state, why = "unknown", "Discovery settings could not be read"
	}
	claude.file(filepath.Join(h.Claude, "CLAUDE.md"), state, why)
	if scope != "global" {
		dirs := ancestors(scope)
		competing := false
		unreadable := false
		for _, dir := range dirs {
			for _, name := range []string{"CLAUDE.md", "CLAUDE.local.md", ".claude/CLAUDE.md"} {
				if filepath.Join(dir, name) == filepath.Join(h.Claude, "CLAUDE.md") {
					continue
				}
				f := stat(name, filepath.Join(dir, name), nil)
				competing = competing || f.Exists
				unreadable = unreadable || f.Error != ""
			}
		}
		for _, dir := range dirs {
			for _, name := range []string{"CLAUDE.md", "CLAUDE.local.md", ".claude/CLAUDE.md", "AGENTS.md", ".claude/AGENTS.md"} {
				path := filepath.Join(dir, name)
				if path == filepath.Join(h.Claude, "CLAUDE.md") {
					continue
				}
				f := stat(name, path, nil)
				if !f.Exists && f.Error == "" && dir != scope {
					continue
				}
				st, reason := "expected", "Project instructions inherited from "+dir
				switch claude.Mode {
				case "managed-only":
					st, reason = "ignored", "Project instructions is set to managed-only"
				case "claude-md", "claude-md-or-agents-md", "claude-md-and-agents-md":
					if strings.HasSuffix(name, "AGENTS.md") && (claude.Mode == "claude-md" || claude.Mode == "claude-md-or-agents-md" && competing) {
						st, reason = "ignored", "Claude instruction files take precedence; an explicit @ import may still include this file"
					}
				default:
					st, reason = "unknown", "Unrecognized discovery setting"
				}
				if unreadable {
					st, reason = "unknown", "An ancestor instruction file could not be read"
				}
				claude.file(path, st, reason)
			}
		}
	}
	codex := Audit{Agent: "codex", Mode: "AGENTS.override.md → AGENTS.md → configured fallbacks", Files: []AuditFile{}, Notes: []string{
		"Expected startup files, not evidence from a running session. Start a new session after syncing.",
		"Launch flags, configuration profiles and managed requirements are not resolved by this disk audit.",
	}}
	type config struct {
		Fallback     []string `toml:"project_doc_fallback_filenames"`
		MaxBytes     *int     `toml:"project_doc_max_bytes"`
		Instructions string   `toml:"model_instructions_file"`
	}
	cfg := config{}
	maxBytes := 32768
	configUnknown := false
	readConfig := func(path string) {
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			return
		}
		if err != nil {
			codex.Notes = append(codex.Notes, "Cannot read "+path+": "+err.Error())
			configUnknown = true
			return
		}
		var c config
		if err = toml.Unmarshal(b, &c); err != nil {
			codex.Notes = append(codex.Notes, "Cannot parse "+path+": "+err.Error())
			configUnknown = true
			return
		}
		if c.Fallback != nil {
			cfg.Fallback = c.Fallback
		}
		if c.MaxBytes != nil {
			maxBytes = *c.MaxBytes
		}
		if c.Instructions != "" {
			codex.Notes = append(codex.Notes, "Additional model instructions configured in "+path+": "+c.Instructions)
		}
	}
	readConfig(filepath.Join(h.Codex, "config.toml"))
	var dirs []string
	if scope != "global" {
		dirs = ancestors(scope)
		root := len(dirs) - 1
		for i := len(dirs) - 1; i >= 0; i-- {
			if _, err := os.Stat(filepath.Join(dirs[i], ".git")); err == nil {
				root = i
				break
			}
		}
		dirs = dirs[root:]
		for _, dir := range dirs {
			path := filepath.Join(dir, ".codex", "config.toml")
			if _, err := os.Stat(path); err == nil {
				codex.Notes = append(codex.Notes, "Project configuration found at "+path+"; loading depends on project trust.")
				var discovery map[string]any
				b, readErr := os.ReadFile(path)
				parseErr := toml.Unmarshal(b, &discovery)
				if readErr != nil || parseErr != nil {
					configUnknown = true
				} else {
					for _, key := range []string{"project_doc_fallback_filenames", "project_doc_max_bytes", "model_instructions_file", "profile", "profiles"} {
						if _, ok := discovery[key]; ok {
							configUnknown = true
						}
					}
				}
			}
		}
	}
	used := int64(0)
	choose := func(dir string, names []string) {
		picked := ""
		blocked := false
		for _, name := range names {
			if filepath.Base(name) != name || name == "." || name == ".." {
				codex.Notes = append(codex.Notes, "Ignoring invalid fallback filename: "+name)
				continue
			}
			path := filepath.Join(dir, name)
			f := stat(name, path, nil)
			st, reason := "expected", "First non-empty instruction file in this directory"
			if f.Error != "" {
				blocked = true
			}
			if picked != "" {
				st, reason = "ignored", "Replaced by "+picked
			} else if blocked || configUnknown {
				st, reason = "unknown", "Cannot establish effective discovery from the available configuration"
			}
			if f.Exists && f.Size > 0 && picked == "" {
				picked = path
				if used+f.Size > int64(maxBytes) {
					st, reason = "unknown", "Instruction size limit may truncate this file"
				}
				used += f.Size
			}
			codex.file(path, st, reason)
		}
	}
	choose(h.Codex, []string{"AGENTS.override.md", "AGENTS.md"})
	for _, dir := range dirs {
		choose(dir, append([]string{"AGENTS.override.md", "AGENTS.md"}, cfg.Fallback...))
	}
	codex.Notes = append(codex.Notes, fmt.Sprintf("Configured instruction budget: %d bytes. Codex home: %s", maxBytes, h.Codex))
	return []Audit{claude, codex}
}
