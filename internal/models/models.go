// Package models says which model each agent CLI starts with when it is not
// given one, and which models it can be given: what the New terminal popup
// shows. It only reads the CLIs' own files.
package models

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// Current is the model an agent starts with and the file that says so.
// Empty when no file sets one: the CLI's own default.
type Current struct {
	Model  string `json:"model"`
	Source string `json:"source"`
}

// Supports reports whether an agent has a default model and a catalog here.
// Keep it beside Default's switch and the catalogs.
func Supports(agentID string) bool {
	switch agentID {
	case "claude", "codex", "copilot", "gemini", "opencode":
		return true
	}
	return false
}

// Default is the model agentID starts with in dir. Claude Code's nearest
// settings file wins: the project's local one, the project's, the user's.
// Codex's top-level model (a profile's is not followed), Copilot's
// settings.json, opencode's opencode.json model. Gemini (agy) keeps no model in a file: its own default.
func Default(agentID, dir string, h agent.Homes) Current {
	var files []string
	switch agentID {
	case "claude":
		if dir != "" {
			files = append(files, filepath.Join(dir, ".claude", "settings.local.json"), filepath.Join(dir, ".claude", "settings.json"))
		}
		files = append(files, filepath.Join(h.Claude, "settings.json"))
	case "codex":
		p := filepath.Join(h.Codex, "config.toml")
		b, err := os.ReadFile(p)
		if err != nil {
			return Current{}
		}
		var c struct {
			Model string `toml:"model"`
		}
		if toml.Unmarshal(b, &c) != nil || c.Model == "" {
			return Current{}
		}
		return Current{c.Model, p}
	case "copilot":
		files = []string{filepath.Join(h.Copilot, "settings.json")}
	case "opencode":
		return opencodeDefault(h)
	}
	for _, p := range files {
		if m := jsonModel(p); m != "" {
			return Current{m, p}
		}
	}
	return Current{}
}

// jsonModel is a settings file's "model", "" when it has none or cannot be
// read. Copilot's files start with // comment lines.
func jsonModel(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var lines [][]byte
	for l := range bytes.SplitSeq(b, []byte("\n")) {
		if !bytes.HasPrefix(bytes.TrimSpace(l), []byte("//")) {
			lines = append(lines, l)
		}
	}
	var s struct {
		Model string `json:"model"`
	}
	if json.Unmarshal(bytes.Join(lines, []byte("\n")), &s) != nil {
		return ""
	}
	return s.Model
}

// ClaudeCatalog is Claude Code's aliases for its latest models, per its
// --help; full names come from history.
func ClaudeCatalog() []string { return []string{"fable", "opus", "sonnet", "haiku"} }

// CodexCatalog is the models Codex lists in its own picker, from the cache it
// keeps of them, in its order.
func CodexCatalog(h agent.Homes) []string {
	b, err := os.ReadFile(filepath.Join(h.Codex, "models_cache.json"))
	if err != nil {
		return nil
	}
	var c struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
			Priority   int    `json:"priority"`
		} `json:"models"`
	}
	if json.Unmarshal(b, &c) != nil {
		return nil
	}
	ms := c.Models
	sort.SliceStable(ms, func(i, j int) bool { return ms[i].Priority < ms[j].Priority })
	var out []string
	for _, m := range ms {
		if m.Slug != "" && m.Visibility == "list" {
			out = append(out, m.Slug)
		}
	}
	return out
}

// CopilotCatalog is the values `copilot help config` lists under `model`.
func CopilotCatalog(help string) []string {
	var out []string
	in := false
	for l := range strings.SplitSeq(help, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "`model`:"):
			in = true
		case in && strings.HasPrefix(t, `- "`) && strings.HasSuffix(t, `"`):
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(t, `- "`), `"`))
		case in && t == "":
			if len(out) > 0 {
				return out
			}
		case in && strings.HasPrefix(t, "`"):
			return out
		}
	}
	return out
}

// terminalEscape is a terminal control sequence, as a spinner writes.
var terminalEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// geminiModelID is what agy calls a model: "gemini-4-argon-medium".
var geminiModelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)

// GeminiCatalog is the model ids `agy models` lists on stdout, one per line,
// the id and its display name separated by a tab, in agy's order. A line
// that is not that (a spinner, a message) is skipped; a listing with no
// model in it is an error naming what agy wrote, never an empty catalog.
func GeminiCatalog(out string) ([]string, error) {
	var ids []string
	other := ""
	for l := range strings.SplitSeq(out, "\n") {
		// A carriage return redraws the line: what follows the last is what shows.
		if i := strings.LastIndexByte(strings.TrimRight(l, "\r"), '\r'); i >= 0 {
			l = l[i+1:]
		}
		l = strings.TrimSpace(terminalEscape.ReplaceAllString(l, ""))
		if l == "" {
			continue
		}
		id, name, ok := strings.Cut(l, "\t")
		id = strings.TrimSpace(id)
		if !ok || strings.TrimSpace(name) == "" || !geminiModelID.MatchString(id) {
			if other == "" {
				other = l
			}
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		if other == "" {
			return nil, errors.New("agy models listed no models")
		}
		return nil, fmt.Errorf("agy models listed no models: %s", other)
	}
	return ids, nil
}
