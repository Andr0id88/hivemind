// Package userconfig reads ~/.config/hivemind/config.toml: what the user
// chose to change, written by hand. The settings tables ([ui], [terminal],
// [notify], ...) are read by internal/settings, one value at a time. Hivemind only ever reads it, so their
// comments and layout are never rewritten.
package userconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

	"github.com/pelletier/go-toml/v2"
)

// Config is the parsed file. A file that cannot be read or parsed is an empty
// Config with Error set: a typo must not stop the app, but must be shown.
type Config struct {
	Path     string              `json:"path"`
	Error    string              `json:"error,omitempty"`
	Keys     map[string][]string `json:"keys"` // command id -> key sequences; empty unbinds
	Commands Commands            `json:"commands"`
	Brain    Brain               `json:"brain"`
	Editor   Editor              `json:"editor"`
	Checks   map[string]string   `json:"checks"`
	Budgets  map[string]Budget   `json:"budgets"`
}

// Editor is the explicitly configured local file editor and optional Nvim socket.
type Editor struct {
	Command string `json:"command" toml:"command"`
	Server  string `json:"server" toml:"server"`
}

// Brain is where the shared vault is.
type Brain struct {
	// Vault is the Obsidian vault the agents share; "" for the default,
	// ~/claude-memory when it is there.
	Vault string `json:"vault"`
}

// Commands is the command index's settings.
type Commands struct {
	// Risky are regular expressions for commands worth a second look; set,
	// they replace the built-in ones.
	Risky []string `json:"risky"`
}

func empty(path, err string) Config {
	return Config{Path: path, Error: err, Keys: map[string][]string{}}
}

// DefaultPath is $XDG_CONFIG_HOME/hivemind/config.toml.
func DefaultPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		h, _ := os.UserHomeDir()
		dir = filepath.Join(h, ".config")
	}
	return filepath.Join(dir, "hivemind", "config.toml")
}

func Load(path string) Config {
	c := empty(path, "")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c
	}
	if err != nil {
		c.Error = err.Error()
		return c
	}
	var raw struct {
		Checks   map[string]string `toml:"checks"`
		Budgets  map[string]Budget `toml:"budgets"`
		Editor   Editor            `toml:"editor"`
		Keys     map[string]any    `toml:"keys"`
		Commands struct {
			Risky []string `toml:"risky"`
		} `toml:"commands"`
		Brain struct {
			Vault string `toml:"vault"`
		} `toml:"brain"`
	}
	if err := toml.Unmarshal(b, &raw); err != nil {
		c.Error = err.Error()
		return c
	}
	for _, p := range raw.Commands.Risky {
		if _, err := regexp.Compile(p); err != nil {
			return empty(path, fmt.Sprintf("commands.risky: %q is not a regular expression: %v", p, err))
		}
	}
	c.Commands.Risky = raw.Commands.Risky
	c.Editor = raw.Editor
	c.Checks = raw.Checks
	c.Brain.Vault = raw.Brain.Vault
	c.Budgets, err = validateBudgets(raw.Budgets)
	if err != nil {
		c.Error = err.Error()
	}
	// An unquoted id (go.sessions = "g p") is TOML for a nested table; it
	// means the same command as the quoted one.
	flat := map[string]any{}
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for k, v := range m {
			if sub, ok := v.(map[string]any); ok {
				walk(prefix+k+".", sub)
			} else {
				flat[prefix+k] = v
			}
		}
	}
	walk("", raw.Keys)
	for id, v := range flat {
		switch x := v.(type) {
		case string:
			if x == "" {
				c.Keys[id] = []string{}
			} else {
				c.Keys[id] = []string{x}
			}
		case []any:
			seqs := []string{}
			for _, e := range x {
				s, ok := e.(string)
				if !ok {
					return empty(path, fmt.Sprintf("keys.%s: every binding is a string like \"g o\"", id))
				}
				if s != "" {
					seqs = append(seqs, s)
				}
			}
			c.Keys[id] = seqs
		default:
			return empty(path, fmt.Sprintf("keys.%s: a binding is a string like \"g o\", or a list of them", id))
		}
	}
	return c
}
