// Package approvals inspects configuration and supports explicitly reviewed edits.
// It deliberately does not calculate effective permissions for an agent session.
package approvals

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/agent"
)

const maxBytes = 256 << 10
const maxFiles = 100

type Rule struct {
	Pattern        string `json:"pattern"`
	Decision       string `json:"decision"`
	NativeDecision string `json:"nativeDecision"`
	Explanation    string `json:"explanation"`
	Locator        string `json:"locator"`
	Project        string `json:"project,omitempty"`
}
type Context struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
type Source struct {
	Agent    string    `json:"agent"`
	Scope    string    `json:"scope"`
	Path     string    `json:"path"`
	Resolved string    `json:"resolved,omitempty"`
	Format   string    `json:"format"`
	Status   string    `json:"status"`
	Message  string    `json:"message"`
	Reload   string    `json:"reload"`
	Text     string    `json:"text"`
	Revision string    `json:"revision"`
	Rules    []Rule    `json:"rules"`
	Context  []Context `json:"context"`
}
type Inventory struct {
	Scope       string   `json:"scope"`
	Checked     string   `json:"checked"`
	Sources     []Source `json:"sources"`
	Limitations []string `json:"limitations"`
}
type Inspector struct {
	Homes agent.Homes
	// Explicit paths make tests independent of the machine's policies.
	Managed []Source
}

func ManagedSources() []Source {
	switch runtime.GOOS {
	case "linux":
		return []Source{
			{Agent: "codex", Path: "/etc/codex/requirements.toml", Format: "requirements"},
			{Agent: "codex", Path: "/etc/codex/managed_config.toml", Format: "requirements"},
			{Agent: "claude", Path: "/etc/claude-code/managed-settings.json", Format: "claude"},
			{Agent: "copilot", Path: "/etc/github-copilot/managed-settings.json", Format: "copilot-managed"},
		}
	case "darwin":
		return []Source{
			{Agent: "codex", Path: "/etc/codex/requirements.toml", Format: "requirements"},
			{Agent: "claude", Path: "/Library/Application Support/ClaudeCode/managed-settings.json", Format: "claude"},
			{Agent: "copilot", Path: "/Library/Application Support/GitHubCopilot/managed-settings.json", Format: "copilot-managed"},
		}
	}
	return nil
}

func (i Inspector) Inspect(scope string) (Inventory, error) {
	if scope != "global" {
		st, err := os.Stat(scope)
		if err != nil || !filepath.IsAbs(scope) || !st.IsDir() {
			return Inventory{}, errors.New("choose an existing absolute project directory")
		}
		scope = filepath.Clean(scope)
	}
	out := Inventory{Scope: scope, Checked: time.Now().UTC().Format(time.RFC3339), Sources: []Source{}, Limitations: []string{
		"Configured rules are not effective session permissions. A listed Allow never overrides host or administrator policy. Session flags, sandbox restrictions, trust, hooks and remote policy can still ask or deny.",
		"Inspection covers the selected folder, personal configuration and the listed managed files. Ancestor/team layers, alternate CLI config paths, managed drop-ins, MDM/registry and remote policies are not fully inspected. Missing files do not mean unrestricted access.",
		"Inspection is read-only. The separate editor requires Review changes and Apply to write a supported source. Its optional Codex evaluator checks a selected rule snapshot without running the sample command. Build and test commands execute repository code.",
	}}
	add := func(who, layer, path, format string) {
		out.Sources = append(out.Sources, read(Source{Agent: who, Scope: layer, Path: path, Format: format}, scope))
	}
	rules := func(layer, home string) {
		dir := filepath.Join(home, "rules")
		st, err := os.Stat(dir)
		if err == nil && !st.IsDir() {
			err = errors.New("not a rules directory; not read")
		}
		var f *os.File
		if err == nil {
			f, err = os.Open(dir)
		}
		if err != nil {
			s := base(Source{Agent: "codex", Scope: layer, Path: dir, Format: "rules-directory"})
			s.Status = "unreadable"
			s.Message = err.Error()
			if errors.Is(err, os.ErrNotExist) {
				s.Status = "missing"
				s.Message = "No rules directory exists here."
			}
			out.Sources = append(out.Sources, s)
			return
		}
		entries, err := f.ReadDir(maxFiles + 1)
		f.Close()
		if err != nil && !errors.Is(err, io.EOF) {
			s := base(Source{Agent: "codex", Scope: layer, Path: dir, Format: "rules-directory"})
			s.Status = "unreadable"
			s.Message = err.Error()
			out.Sources = append(out.Sources, s)
			return
		}
		if len(entries) > maxFiles {
			out.Limitations = append(out.Limitations, "Only the first 100 entries in "+dir+" were inspected.")
			entries = entries[:maxFiles]
		}
		sort.Slice(entries, func(a, b int) bool { return entries[a].Name() < entries[b].Name() })
		if len(entries) == 0 {
			s := base(Source{Agent: "codex", Scope: layer, Path: dir, Format: "rules-directory"})
			s.Status = "empty"
			s.Message = "This rules directory is empty."
			out.Sources = append(out.Sources, s)
		}
		for _, e := range entries {
			format := "unknown"
			if strings.HasSuffix(e.Name(), ".rules") {
				format = "codex"
			}
			add("codex", layer, filepath.Join(dir, e.Name()), format)
		}
	}
	if scope != "global" {
		add("opencode", "project", filepath.Join(scope, "opencode.json"), "opencode")
		add("codex", "project", filepath.Join(scope, ".codex", "config.toml"), "codex-config")
		rules("project", filepath.Join(scope, ".codex"))
		for _, name := range []string{"settings.json", "settings.local.json"} {
			add("claude", "project", filepath.Join(scope, ".claude", name), "claude")
		}
		for _, name := range []string{"settings.json", "settings.local.json"} {
			add("copilot", "project", filepath.Join(scope, ".github", "copilot", name), "copilot-settings")
		}
	}
	add("codex", "global", filepath.Join(i.Homes.Codex, "config.toml"), "codex-config")
	rules("global", i.Homes.Codex)
	add("claude", "global", filepath.Join(i.Homes.Claude, "settings.json"), "claude")
	add("copilot", "global", filepath.Join(i.Homes.Copilot, "settings.json"), "copilot-settings")
	path := filepath.Join(i.Homes.Copilot, "permissions-config.json")
	add("copilot", "project locations", path, "copilot")
	legacy := filepath.Join(i.Homes.Copilot, "permissions-config")
	if _, err := os.Lstat(legacy); !errors.Is(err, os.ErrNotExist) {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			add("copilot", "project locations", legacy, "copilot")
		} else {
			add("copilot", "inactive legacy", legacy, "unknown")
		}
	}
	// Gemini (agy): permission rules in its own settings.json; approvals it
	// saves itself in ~/.gemini/config/config.json, an undocumented format.
	// Both are personal files, listed for every scope.
	if i.Homes.Antigravity != "" {
		add("gemini", "global", filepath.Join(i.Homes.Antigravity, "settings.json"), "gemini")
		add("gemini", "saved approvals", filepath.Join(i.Homes.GeminiConfig(), "config.json"), "gemini-saved")
	}
	// opencode: the global "permission" key of its opencode.json, a
	// personal file listed for every scope. Read-only here.
	if i.Homes.OpencodeConfig != "" {
		add("opencode", "global", filepath.Join(i.Homes.OpencodeConfig, "opencode.json"), "opencode")
	}
	for _, s := range i.Managed {
		s.Scope = "managed"
		out.Sources = append(out.Sources, read(s, scope))
	}
	return out, nil
}
func base(s Source) Source {
	s.Rules = []Rule{}
	s.Context = []Context{}
	switch s.Agent {
	case "codex":
		s.Reload = "New session needed to load rule changes. Project rules also require a trusted project."
	case "claude":
		s.Reload = "Permission edits normally reload in a running Claude session. Confirm with /permissions; older versions or startup-only settings may need a new session."
	case "copilot":
		s.Reload = "Saved location approvals load at session start or when changing working directory. Start a new session after external edits; live reload is not verified."
	case "gemini":
		s.Reload = "agy reloads its permissions while it runs, but that is not verified for edits made outside it. Start a new session after external edits."
	case "opencode":
		s.Reload = "opencode reads opencode.json when it starts; live reload is not verified. Start a new session after external edits."
	}
	return s
}
func read(s Source, scope string) Source {
	s = base(s)
	data, err := readFile(s.Path)
	if err != nil {
		s.Status = "unreadable"
		s.Message = err.Error()
		if errors.Is(err, os.ErrNotExist) {
			s.Status = "missing"
			s.Message = "No file exists at this path."
		}
		return s
	}
	if p, err := filepath.EvalSymlinks(s.Path); err == nil && p != s.Path {
		s.Resolved = p
	}
	if !utf8.Valid(data) {
		s.Status = "unsupported"
		s.Message = "This file is not UTF-8 text; no decisions were inferred."
		return s
	}
	s.Text = string(data)
	s.Revision = fmt.Sprintf("%x", sha256.Sum256(data))
	if strings.TrimSpace(s.Text) == "" {
		s.Status = "empty"
		s.Message = "The file is empty; no rules were inferred."
		return s
	}
	s.Status = "readable"
	switch s.Format {
	case "codex":
		err = parseCodex(&s)
	case "claude", "copilot-managed":
		err = parsePermissions(&s)
	case "copilot":
		err = parseCopilot(&s, scope)
	case "codex-config", "requirements":
		err = parseTOML(&s)
	case "copilot-settings":
		err = parseCopilotSettings(&s)
	case "gemini":
		err = parseGemini(&s)
	case "opencode":
		err = parseOpencode(&s)
	case "gemini-saved":
		s.Status = "unsupported"
		s.Message = "agy saves some of its own approvals here, in a format it does not document, so no decisions were inferred; inspect the source. Change them in agy with /permissions."
	default:
		s.Status = "unsupported"
		s.Message = "Unknown or inactive format. Read the source; no permission decisions were inferred."
	}
	if err != nil {
		s.Status = "unsupported"
		s.Message = err.Error() + " No decisions were inferred from this file; inspect the source."
		s.Rules = []Rule{}
		s.Context = []Context{}
	}
	return s
}
func readFile(path string) ([]byte, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file; not read")
	}
	if st.Size() > maxBytes {
		return nil, errors.New("file exceeds the 256 KiB inspection limit; not read")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if len(b) > maxBytes {
		return nil, errors.New("file exceeds the 256 KiB inspection limit; not read")
	}
	return b, err
}
