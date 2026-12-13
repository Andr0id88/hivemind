// Package mcp lists the MCP servers each agent is configured with and copies
// one from an agent to another.
//
// Formats, read out of the installed binaries on 2026-09-30:
//
//   - Claude Code: ~/.claude.json, "mcpServers" at the top (user scope) and
//     under "projects"/<dir> (local scope); {type: stdio|http|sse, command,
//     args, env, url, headers}; a missing type is stdio.
//   - Codex: ~/.codex/config.toml, [mcp_servers.<name>] with command, args,
//     env, cwd, url, bearer_token_env_var, http_headers, env_http_headers.
//   - Copilot CLI: ~/.copilot/mcp-config.json, {"mcpServers": {name: {type:
//     local|http|sse, command, args, env, url, headers, tools}}}.
//   - Gemini (agy), its MCP guide read on 2026-11-15:
//     ~/.gemini/config/mcp_config.json, {"mcpServers": {name: {command, args,
//     env} or {url, headers}}}; url also under the legacy key serverUrl. The
//     transport follows from the fields; streamable HTTP only, no SSE. agy
//     accepts comments and trailing commas there; Hivemind reads strict JSON
//     and reports any other file as unreadable.
//   - opencode 2.5.0, as `opencode mcp add --global` wrote it on 2026-12-09:
//     <config>/opencode.json, {"mcp": {"servers": {name: {type: local,
//     command: [cmd, args...], environment} or {type: remote, url,
//     headers}}}}, no "enabled" key. goophy and the user write the same file
//     (provider, model), so a copy adds one key and keeps every other.
//
// Copies are narrow. To Codex, a new [mcp_servers.<name>] table is appended
// and nothing else in the hand-edited file changes; to Copilot, Gemini and
// opencode, one key is added; a backup is written first; a server name already there is refused.
// Claude's ~/.claude.json is rewritten by Claude Code while it runs, so a copy
// to Claude is a `claude mcp add-json` command for the user to run, not a
// write. Every write goes through Plan, whose preview masks secrets, and
// Apply, which refuses if the target changed since.
package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/shell"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	toml "github.com/pelletier/go-toml/v2"
)

// Homes are the agents' MCP config files.
type Homes struct {
	ClaudeJSON    string
	CodexConfig   string
	CopilotConfig string
	// GeminiConfig is "" when there is no Gemini home.
	GeminiConfig string
	// OpencodeConfig is opencode.json, "" when there is no opencode
	// config folder.
	OpencodeConfig string
}

// HomesOf is where each agent keeps its MCP servers.
func HomesOf(h agent.Homes) Homes {
	out := Homes{ClaudeJSON: h.ClaudeJSON, CodexConfig: filepath.Join(h.Codex, "config.toml"),
		CopilotConfig: filepath.Join(h.Copilot, "mcp-config.json")}
	if c := h.GeminiConfig(); c != "" {
		out.GeminiConfig = filepath.Join(c, "mcp_config.json")
	}
	if h.OpencodeConfig != "" {
		out.OpencodeConfig = filepath.Join(h.OpencodeConfig, "opencode.json")
	}
	return out
}

// Server is one configured MCP server, normalised.
type Server struct {
	Agent     string            `json:"agent"`
	Name      string            `json:"name"`
	Scope     string            `json:"scope"` // "user", or the project directory
	File      string            `json:"file"`
	Transport string            `json:"transport"` // stdio, http, sse
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	// Codex-only settings no other agent's format has a verified place for;
	// a server using them is not offered for copying.
	Cwd        string            `json:"cwd,omitempty"`
	BearerEnv  string            `json:"bearerEnv,omitempty"`
	EnvHeaders map[string]string `json:"envHeaders,omitempty"`
}

// Masked is the server with env and header values hidden, for display.
func (s Server) Masked() Server {
	mask := func(m map[string]string) map[string]string {
		if len(m) == 0 {
			return m
		}
		out := map[string]string{}
		for k, v := range m {
			out[k] = maskValue(v)
		}
		return out
	}
	s.Env, s.Headers = mask(s.Env), mask(s.Headers)
	s.Args, _ = maskArgs(s.Args)
	s.URL, _ = maskURL(s.URL)
	return s
}

// secretWord matches the names of flags and query keys that carry secrets.
var secretWord = regexp.MustCompile(`(?i)(token|key|secret|password|passwd|auth|credential|bearer)`)

// maskArgs hides the value of --token x, --api-key=x and the like.
func maskArgs(args []string) ([]string, bool) {
	out := append([]string(nil), args...)
	found := false
	for i := 0; i < len(out); i++ {
		a := out[i]
		if !strings.HasPrefix(a, "-") || !secretWord.MatchString(a) {
			continue
		}
		if k, v, ok := strings.Cut(a, "="); ok && v != "" {
			out[i], found = k+"="+maskValue(v), true
		} else if i+1 < len(out) && !strings.HasPrefix(out[i+1], "-") {
			out[i+1], found = maskValue(out[i+1]), true
			i++
		}
	}
	return out, found
}

// maskURL hides query values whose keys look like secrets, and userinfo.
func maskURL(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || raw == "" {
		return raw, false
	}
	found := false
	if u.User != nil {
		u.User, found = url.User("••••••"), true
	}
	q := u.Query()
	for k := range q {
		if secretWord.MatchString(k) {
			q.Set(k, "••••••")
			found = true
		}
	}
	if found {
		u.RawQuery = q.Encode()
		return u.String(), true
	}
	return raw, false
}

func maskValue(v string) string {
	if strings.HasPrefix(v, "${") || v == "" {
		return v // a reference, not a secret
	}
	return "••••••" + fmt.Sprintf(" (%d chars)", len(v))
}

func hasSecrets(s Server) bool {
	if _, a := maskArgs(s.Args); a {
		return true
	}
	if _, u := maskURL(s.URL); u {
		return true
	}
	for _, m := range []map[string]string{s.Env, s.Headers} {
		for _, v := range m {
			if v != "" && !strings.HasPrefix(v, "${") {
				return true
			}
		}
	}
	return false
}

type claudeServer struct {
	Type    string            `json:"type,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

func fromClaude(name, scope, file string, c claudeServer) Server {
	t := c.Type
	if t == "" {
		t = "stdio"
	}
	return Server{Agent: "claude", Name: name, Scope: scope, File: file, Transport: t, Command: c.Command,
		Args: c.Args, Env: c.Env, URL: c.URL, Headers: c.Headers}
}

// Read lists every server of every agent. A file that is missing is no
// servers; a file that cannot be parsed is an error for that agent alone.
func Read(h Homes) ([]Server, []error) {
	var out []Server
	var errs []error
	if b, err := os.ReadFile(h.ClaudeJSON); err == nil {
		var d struct {
			MCP      map[string]claudeServer `json:"mcpServers"`
			Projects map[string]struct {
				MCP map[string]claudeServer `json:"mcpServers"`
			} `json:"projects"`
		}
		if err := json.Unmarshal(b, &d); err != nil {
			errs = append(errs, fmt.Errorf("claude: %s: %w", h.ClaudeJSON, err))
		}
		for n, c := range d.MCP {
			out = append(out, fromClaude(n, "user", h.ClaudeJSON, c))
		}
		for dir, p := range d.Projects {
			for n, c := range p.MCP {
				out = append(out, fromClaude(n, dir, h.ClaudeJSON, c))
			}
		}
	}
	if b, err := os.ReadFile(h.CodexConfig); err == nil {
		ss, err := readCodex(b, h.CodexConfig)
		if err != nil {
			errs = append(errs, err)
		}
		out = append(out, ss...)
	}
	if b, err := os.ReadFile(h.CopilotConfig); err == nil {
		var d struct {
			MCP map[string]claudeServer `json:"mcpServers"`
		}
		if err := json.Unmarshal(b, &d); err != nil {
			errs = append(errs, fmt.Errorf("copilot: %s: %w", h.CopilotConfig, err))
		}
		for n, c := range d.MCP {
			s := fromClaude(n, "user", h.CopilotConfig, c)
			s.Agent = "copilot"
			if s.Transport == "local" {
				s.Transport = "stdio"
			}
			out = append(out, s)
		}
	}
	if h.GeminiConfig != "" {
		if b, err := os.ReadFile(h.GeminiConfig); err == nil {
			ss, err := readGemini(b, h.GeminiConfig)
			if err != nil {
				errs = append(errs, err)
			}
			out = append(out, ss...)
		} else if !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("gemini: %s: %w", h.GeminiConfig, err))
		}
	}
	if h.OpencodeConfig != "" {
		if b, err := os.ReadFile(h.OpencodeConfig); err == nil {
			ss, err := readOpencode(b, h.OpencodeConfig)
			if err != nil {
				errs = append(errs, err)
			}
			out = append(out, ss...)
		} else if !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, fmt.Errorf("opencode: %s: %w", h.OpencodeConfig, err))
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Agent < out[j].Agent
	})
	return out, errs
}

type codexServer struct {
	Command     string            `toml:"command"`
	Args        []string          `toml:"args"`
	Env         map[string]string `toml:"env"`
	URL         string            `toml:"url"`
	HTTPHeaders map[string]string `toml:"http_headers"`
	Cwd         string            `toml:"cwd,omitempty"`
	BearerEnv   string            `toml:"bearer_token_env_var,omitempty"`
	EnvHeaders  map[string]string `toml:"env_http_headers,omitempty"`
}

func readCodex(b []byte, file string) ([]Server, error) {
	var d struct {
		MCP map[string]codexServer `toml:"mcp_servers"`
	}
	if err := toml.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("codex: %s: %w", file, err)
	}
	var out []Server
	for n, c := range d.MCP {
		t := "stdio"
		if c.URL != "" {
			t = "http"
		}
		out = append(out, Server{Agent: "codex", Name: n, Scope: "user", File: file, Transport: t, Command: c.Command,
			Args: c.Args, Env: c.Env, URL: c.URL, Headers: c.HTTPHeaders, Cwd: c.Cwd, BearerEnv: c.BearerEnv, EnvHeaders: c.EnvHeaders})
	}
	return out, nil
}

type geminiServer struct {
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	URL       string            `json:"url,omitempty"`
	ServerURL string            `json:"serverUrl,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
}

// readGemini reads agy's mcp_config.json. agy leaves it empty until a
// server is added: that is no servers.
func readGemini(b []byte, file string) ([]Server, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var d struct {
		MCP map[string]geminiServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("gemini: %s: %w (Hivemind reads strict JSON, without comments or trailing commas)", file, err)
	}
	var out []Server
	for n, g := range d.MCP {
		s := Server{Agent: "gemini", Name: n, Scope: "user", File: file, Transport: "stdio", Command: g.Command, Args: g.Args, Env: g.Env, Headers: g.Headers}
		if s.URL = g.URL; s.URL == "" {
			s.URL = g.ServerURL
		}
		if s.URL != "" {
			s.Transport = "http"
		}
		out = append(out, s)
	}
	return out, nil
}

// opencodeServer is a server as opencode.json holds it under mcp.servers.
type opencodeServer struct {
	Type        string            `json:"type"`
	Command     []string          `json:"command,omitempty"`
	Environment map[string]string `json:"environment,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
}

// readOpencode reads the servers in opencode.json; a file without "mcp" or
// "servers" is no servers.
func readOpencode(b []byte, file string) ([]Server, error) {
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, nil
	}
	var d struct {
		MCP struct {
			Servers map[string]opencodeServer `json:"servers"`
		} `json:"mcp"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("opencode: %s: %w (Hivemind reads strict JSON, without comments or trailing commas)", file, err)
	}
	var out []Server
	var errs []error
	for n, o := range d.MCP.Servers {
		s := Server{Agent: "opencode", Name: n, Scope: "user", File: file}
		switch {
		case o.Type == "local" && len(o.Command) > 0 && strings.TrimSpace(o.Command[0]) != "":
			s.Transport, s.Command, s.Env = "stdio", o.Command[0], o.Environment
			if len(o.Command) > 1 {
				s.Args = o.Command[1:]
			}
		case o.Type == "remote" && strings.TrimSpace(o.URL) != "":
			s.Transport, s.URL, s.Headers = "http", o.URL, o.Headers
		default:
			errs = append(errs, fmt.Errorf("opencode: %s: server %q needs a local command or remote URL", file, n))
			continue
		}
		out = append(out, s)
	}
	return out, errors.Join(errs...)
}

// opencodeEntry is a server as opencode.json holds it.
func opencodeEntry(s Server) opencodeServer {
	if s.Transport == "stdio" {
		return opencodeServer{Type: "local", Command: append([]string{s.Command}, s.Args...), Environment: s.Env}
	}
	return opencodeServer{Type: "remote", URL: s.URL, Headers: s.Headers}
}

// opencodeAdd is opencode.json with one server added under mcp.servers.
func opencodeAdd(before []byte, s Server) ([]byte, error) {
	entry, err := json.Marshal(opencodeEntry(s))
	if err != nil {
		return nil, err
	}
	return jsonAddAt(before, "mcp.servers", s.Name, entry)
}

// Copy is a planned copy of a server to another agent.
type Copy struct {
	Target  string `json:"target"`
	File    string `json:"file,omitempty"`
	Preview string `json:"preview,omitempty"` // what will be written, secrets masked
	Command string `json:"command,omitempty"` // for Claude: what to run instead
	Secrets bool   `json:"secrets"`           // the copy carries literal secret values
	Creates bool   `json:"creates"`           // the target file does not exist yet
	Token   string `json:"token,omitempty"`   // hands the plan to Apply
}

// plans holds computed writes by token. The window gets a masked preview and
// the token; the unmasked text never leaves the backend.
var plans = struct {
	sync.Mutex
	m map[string]pending
}{m: map[string]pending{}}

type pending struct {
	file    string
	before  []byte // the file as it was planned against; nil when absent
	after   []byte
	created time.Time
}

// Plan computes a copy of src to target without writing anything.
// copyableName is what a server may be called to be copied: a TOML bare
// key, a JSON key and a shell word all at once.
var copyableName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func Plan(h Homes, src Server, target string) (Copy, error) {
	if src.Agent == target {
		return Copy{}, errors.New("that server is already this agent's")
	}
	if !copyableName.MatchString(src.Name) {
		return Copy{}, fmt.Errorf("%q has characters Hivemind does not carry across formats; copy it by hand", src.Name)
	}
	if src.Cwd != "" || src.BearerEnv != "" || len(src.EnvHeaders) > 0 {
		return Copy{}, errors.New("this server uses Codex's cwd, bearer_token_env_var or env_http_headers, which the other agents' formats have no verified place for; copy it by hand")
	}
	if target == "codex" && src.Transport == "sse" {
		return Copy{}, errors.New("Codex speaks streamable HTTP, not SSE, so an SSE server would not connect there")
	}
	if target == "gemini" && src.Transport == "sse" {
		return Copy{}, errors.New("Gemini speaks streamable HTTP, not the legacy SSE transport, so an SSE server would not connect there")
	}
	if target == "opencode" && src.Transport == "sse" {
		return Copy{}, errors.New("opencode's remote servers were verified with streamable HTTP, not SSE; copy an SSE server by hand")
	}
	existing, _ := Read(h)
	for _, s := range existing {
		if s.Agent == target && s.Name == src.Name {
			return Copy{}, fmt.Errorf("%s already has an MCP server named %q; Hivemind does not overwrite", target, src.Name)
		}
	}
	switch target {
	case "claude":
		return planClaude(src)
	case "codex":
		return planFile(h.CodexConfig, target, src, codexAppend)
	case "copilot":
		return planFile(h.CopilotConfig, target, src, copilotAdd)
	case "gemini":
		if h.GeminiConfig == "" {
			return Copy{}, errors.New("no Gemini configuration folder is known")
		}
		if b, err := os.ReadFile(h.GeminiConfig); err == nil {
			if _, err := readGemini(b, h.GeminiConfig); err != nil {
				return Copy{}, fmt.Errorf("%w; Hivemind only adds to a config it can read", err)
			}
		}
		return planFile(h.GeminiConfig, target, src, geminiAdd)
	case "opencode":
		if h.OpencodeConfig == "" {
			return Copy{}, errors.New("no opencode configuration folder is known")
		}
		if b, err := os.ReadFile(h.OpencodeConfig); err == nil {
			if _, err := readOpencode(b, h.OpencodeConfig); err != nil {
				return Copy{}, fmt.Errorf("%w; Hivemind only adds to a config it can read", err)
			}
		}
		return planFile(h.OpencodeConfig, target, src, opencodeAdd)
	}
	return Copy{}, fmt.Errorf("unknown agent %q", target)
}

func planClaude(src Server) (Copy, error) {
	m := src.Masked()
	mc := claudeServer{Type: src.Transport, Command: src.Command, Args: m.Args, Env: m.Env, URL: m.URL, Headers: m.Headers}
	mb, _ := json.Marshal(mc)
	return Copy{Target: "claude", Secrets: hasSecrets(src),
		Command: fmt.Sprintf("claude mcp add-json %s %s --scope user", shell.QuoteAll(src.Name), shell.QuoteAll(string(mb))),
		Preview: "Claude Code rewrites ~/.claude.json while it runs, so Hivemind does not write it. Run the command above; " +
			"where it shows ••••••, put the real value from " + src.File + "."}, nil
}

func planFile(file, target string, src Server, render func(before []byte, s Server) ([]byte, error)) (Copy, error) {
	before, err := os.ReadFile(file)
	creates := errors.Is(err, os.ErrNotExist)
	if err != nil && !creates {
		return Copy{}, err
	}
	after, err := render(before, src)
	if err != nil {
		return Copy{}, err
	}
	masked, err := render(before, src.Masked())
	if err != nil {
		return Copy{}, err
	}
	sum := sha256.Sum256(append(append([]byte(file), before...), after...))
	tok := hex.EncodeToString(sum[:16])
	plans.Lock()
	for t, old := range plans.m {
		if time.Since(old.created) > planTTL {
			delete(plans.m, t) // an abandoned preview
		}
	}
	var keep []byte
	if !creates {
		keep = before
	}
	plans.m[tok] = pending{file: file, before: keep, after: after, created: time.Now()}
	plans.Unlock()
	// A preview shows only what is added -- never the rest of the file,
	// which holds other servers' secrets.
	var preview string
	switch {
	case creates:
		preview = string(masked)
	case bytes.HasPrefix(masked, before):
		n := bytes.Count(before, []byte("\n"))
		preview = fmt.Sprintf("… the existing %d lines of %s, unchanged …\n%s", n, file, masked[len(before):])
	default:
		entry, err := addedEntry(src.Masked(), target)
		if err != nil {
			return Copy{}, err
		}
		under := `"mcpServers"`
		if target == "opencode" {
			under = `"mcp" → "servers"`
		}
		preview = fmt.Sprintf("… everything already in %s, unchanged, plus under %s:\n%s", file, under, entry)
	}
	return Copy{Target: target, File: file, Preview: preview, Secrets: hasSecrets(src), Creates: creates, Token: tok}, nil
}

// addedEntry is the one entry a Copilot, Gemini or opencode copy adds, as it
// will be written.
func addedEntry(s Server, target string) (string, error) {
	if target == "opencode" {
		b, err := json.MarshalIndent(map[string]opencodeServer{s.Name: opencodeEntry(s)}, "", "  ")
		return string(b), err
	}
	if target == "gemini" {
		b, err := json.MarshalIndent(map[string]geminiServer{s.Name: geminiEntry(s)}, "", "  ")
		return string(b), err
	}
	if target != "copilot" {
		return "", errors.New("no entry preview for " + target)
	}
	t := s.Transport
	if t == "stdio" {
		t = "local"
	}
	b, err := json.MarshalIndent(map[string]copilotServer{s.Name: {Type: t, Command: s.Command, Args: s.Args, Env: s.Env,
		URL: s.URL, Headers: s.Headers, Tools: []string{"*"}}}, "", "  ")
	return string(b), err
}

// planTTL bounds how long a preview stays good.
const planTTL = 10 * time.Minute

// Apply writes a planned copy, if the target is still exactly as it was when
// planned. An existing file is backed up beside itself first.
func Apply(h Homes, token string) error {
	plans.Lock()
	p, ok := plans.m[token]
	delete(plans.m, token)
	plans.Unlock()
	if !ok || time.Since(p.created) > planTTL {
		return errors.New("that preview has expired; preview the copy again")
	}
	if p.file != h.CodexConfig && p.file != h.CopilotConfig && (h.GeminiConfig == "" || p.file != h.GeminiConfig) && (h.OpencodeConfig == "" || p.file != h.OpencodeConfig) {
		return errors.New("not an MCP config file")
	}
	now, err := os.ReadFile(p.file)
	switch {
	case p.before == nil && err == nil:
		return fmt.Errorf("%s appeared since the preview; preview the copy again", p.file)
	case p.before != nil && (err != nil || !bytes.Equal(now, p.before)):
		return fmt.Errorf("%s changed since the preview; preview the copy again", p.file)
	}
	if p.before != nil {
		bak := fmt.Sprintf("%s.hivemind-%s.bak", p.file, time.Now().Format("20060102-150405"))
		if err := os.WriteFile(bak, p.before, 0o600); err != nil {
			return fmt.Errorf("backing up %s: %w", p.file, err)
		}
	}
	// A config kept in dotfiles is a symlink; renaming over the link would
	// replace it with a plain file, so the write goes to what it points at.
	target := p.file
	if real, err := filepath.EvalSymlinks(p.file); err == nil {
		target = real
	}
	return atomicWrite(target, p.after)
}

func atomicWrite(path string, data []byte) error {
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".hivemind-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// codexAppend is the file with one [mcp_servers.<name>] table appended, and
// proven to parse with every server it had before still there.
func codexAppend(before []byte, s Server) ([]byte, error) {
	cs := codexServer{Command: s.Command, Args: s.Args, Env: s.Env, URL: s.URL, HTTPHeaders: s.Headers}
	body, err := toml.Marshal(map[string]map[string]codexServer{"mcp_servers": {s.Name: cs}})
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.Write(before)
	if len(before) > 0 && !bytes.HasSuffix(before, []byte("\n")) {
		b.WriteByte('\n')
	}
	fmt.Fprintf(&b, "\n# Added by Hivemind from %s (%s) on %s\n", agent.DisplayName(s.Agent), s.File, time.Now().Format(time.DateOnly))
	b.Write(stripEmpty(body))
	after := b.Bytes()
	old, err := readCodex(before, "before")
	if err != nil {
		return nil, fmt.Errorf("%w; Hivemind only appends to a config it can read", err)
	}
	now, err := readCodex(after, "after")
	if err != nil {
		return nil, fmt.Errorf("the appended table would not parse: %w", err)
	}
	if len(now) != len(old)+1 {
		return nil, errors.New("appending would change the existing servers")
	}
	return after, nil
}

// stripEmpty drops the bare [mcp_servers] header toml.Marshal writes before
// the server's own table, and empty keys, keeping the addition minimal.
func stripEmpty(b []byte) []byte {
	var out []string
	for l := range strings.SplitSeq(string(b), "\n") {
		t := strings.TrimSpace(l)
		if t == "[mcp_servers]" || strings.HasSuffix(t, "= ''") || strings.HasSuffix(t, `= ""`) || strings.HasSuffix(t, "= []") {
			continue
		}
		out = append(out, strings.TrimLeft(l, " \t"))
	}
	return []byte(strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n")
}

type copilotServer struct {
	Type    string            `json:"type"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Tools   []string          `json:"tools"`
}

// copilotAdd is the file with one server added under mcpServers; every other
// key is kept as it was, in its order.
func copilotAdd(before []byte, s Server) ([]byte, error) {
	t := s.Transport
	if t == "stdio" {
		t = "local"
	}
	entry, err := json.Marshal(copilotServer{Type: t, Command: s.Command, Args: s.Args, Env: s.Env, URL: s.URL, Headers: s.Headers, Tools: []string{"*"}})
	if err != nil {
		return nil, err
	}
	return jsonAddAt(before, "mcpServers", s.Name, entry)
}

// geminiEntry is a server as agy's mcp_config.json holds it: a command for
// stdio, a url for HTTP, and no type.
func geminiEntry(s Server) geminiServer {
	if s.Transport == "stdio" {
		return geminiServer{Command: s.Command, Args: s.Args, Env: s.Env}
	}
	return geminiServer{URL: s.URL, Headers: s.Headers}
}

// geminiAdd is agy's file with one server added under mcpServers.
func geminiAdd(before []byte, s Server) ([]byte, error) {
	entry, err := json.Marshal(geminiEntry(s))
	if err != nil {
		return nil, err
	}
	return jsonAddAt(before, "mcpServers", s.Name, entry)
}

// jsonAddAt is a JSON config with one entry added under key, a dotted path
// of objects ("mcpServers", or opencode's "mcp.servers"); a missing or null
// object on the way is created, and every other key at every level is kept
// as it was, in its order.
func jsonAddAt(before []byte, key, name string, entry []byte) ([]byte, error) {
	var top json.RawMessage
	if len(bytes.TrimSpace(before)) > 0 {
		if !json.Valid(before) {
			var v any
			err := json.Unmarshal(before, &v)
			return nil, fmt.Errorf("%w; Hivemind only adds to a config it can read", err)
		}
		top = before
	}
	path := append(strings.Split(key, "."), name)
	keys, values, err := setAt(top, path, entry)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		var v bytes.Buffer
		json.Indent(&v, values[k], "  ", "  ")
		fmt.Fprintf(&b, "  %s: %s", kb, v.Bytes())
		if i < len(keys)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("}\n")
	return b.Bytes(), nil
}

// setAt sets path in the JSON object raw (absent or null: a new object) to
// value, returning the object's keys in order and their values.
func setAt(raw json.RawMessage, path []string, value []byte) ([]string, map[string]json.RawMessage, error) {
	keys, values, err := ordered(raw)
	if err != nil {
		return nil, nil, err
	}
	k := path[0]
	if _, ok := values[k]; !ok {
		keys = append(keys, k)
	}
	if len(path) == 1 {
		values[k] = value
		return keys, values, nil
	}
	ck, cv, err := setAt(values[k], path[1:], value)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", k, err)
	}
	values[k] = encodeOrdered(ck, cv)
	return keys, values, nil
}

// ordered is a JSON object's keys in order and their raw values; absent or
// null is an empty object, anything else that is no object an error.
func ordered(raw json.RawMessage) ([]string, map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	keys := []string{}
	if t := bytes.TrimSpace(raw); len(t) == 0 || string(t) == "null" {
		return keys, values, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, errors.New("not a JSON object; Hivemind only adds to a config it can read")
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		k := tok.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, nil, err
		}
		if _, dup := values[k]; !dup {
			keys = append(keys, k)
		}
		values[k] = v
	}
	return keys, values, nil
}

func encodeOrdered(keys []string, values map[string]json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(values[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}
