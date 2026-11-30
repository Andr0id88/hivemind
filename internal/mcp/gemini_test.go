package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// agy's MCP servers: ~/.gemini/config/mcp_config.json, {"mcpServers": {name:
// {command, args, env} or {url, headers}}}, url also under the legacy key
// serverUrl; streamable HTTP only, no SSE (its MCP guide, read out of the
// binary on 2026-11-15).
func geminiHomes(t *testing.T) Homes {
	h := homes(t)
	h.GeminiConfig = filepath.Join(filepath.Dir(h.ClaudeJSON), ".gemini", "config", "mcp_config.json")
	os.MkdirAll(filepath.Dir(h.GeminiConfig), 0o700)
	return h
}

func TestGeminiConfigPath(t *testing.T) {
	h := HomesOf(agent.Homes{Antigravity: filepath.Join("/h", ".gemini", "antigravity-cli")})
	if h.GeminiConfig != filepath.Join("/h", ".gemini", "config", "mcp_config.json") {
		t.Fatalf("GeminiConfig = %q", h.GeminiConfig)
	}
	if h := HomesOf(agent.Homes{}); h.GeminiConfig != "" {
		t.Fatalf("no Gemini home: GeminiConfig = %q", h.GeminiConfig)
	}
}

func TestReadGemini(t *testing.T) {
	h := geminiHomes(t)
	os.WriteFile(h.GeminiConfig, []byte(`{"mcpServers": {
  "db": {"command": "db-mcp", "args": ["--ro"], "env": {"DB_READONLY": "true"}},
  "remote": {"url": "https://mcp.example/mcp", "headers": {"Authorization": "Bearer ${X}"}},
  "old": {"serverUrl": "https://old.example/mcp"}
}}`), 0o600)
	ss, errs := Read(h)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if s := find(ss, "gemini", "db"); s == nil || s.Transport != "stdio" || s.Command != "db-mcp" || s.Args[0] != "--ro" || s.Env["DB_READONLY"] != "true" || s.File != h.GeminiConfig || s.Scope != "user" {
		t.Errorf("db = %+v", s)
	}
	if s := find(ss, "gemini", "remote"); s == nil || s.Transport != "http" || s.URL != "https://mcp.example/mcp" || s.Headers["Authorization"] != "Bearer ${X}" {
		t.Errorf("remote = %+v", s)
	}
	if s := find(ss, "gemini", "old"); s == nil || s.Transport != "http" || s.URL != "https://old.example/mcp" {
		t.Errorf("legacy serverUrl = %+v", s)
	}
}

// agy creates mcp_config.json empty; that is no servers, not an error. A
// file Hivemind cannot parse (agy accepts comments) is an error, never an
// empty list.
func TestReadGeminiEmptyAndUnreadable(t *testing.T) {
	h := geminiHomes(t)
	os.WriteFile(h.GeminiConfig, nil, 0o600)
	if ss, errs := Read(h); len(errs) != 0 || find(ss, "gemini", "db") != nil {
		t.Fatalf("empty file: %v %v", ss, errs)
	}
	os.WriteFile(h.GeminiConfig, []byte("{\n  // mine\n  \"mcpServers\": {}\n}\n"), 0o600)
	_, errs := Read(h)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "gemini") || !strings.Contains(errs[0].Error(), h.GeminiConfig) {
		t.Fatalf("errors = %v", errs)
	}
	ss, _ := Read(h)
	if _, err := Plan(h, *find(ss, "claude", "gh"), "gemini"); err == nil {
		t.Error("planned an addition to a config Hivemind cannot read")
	}
}

func TestCopyToGemini(t *testing.T) {
	h := geminiHomes(t)
	os.WriteFile(h.GeminiConfig, nil, 0o600) // as agy leaves it
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "gh"), "gemini")
	if err != nil {
		t.Fatal(err)
	}
	if plan.File != h.GeminiConfig || !plan.Secrets || strings.Contains(plan.Preview, "ghp_secretsecret") {
		t.Errorf("plan = %+v", plan)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(h.GeminiConfig)
	var d struct {
		MCP map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	gh := d.MCP["gh"]
	if gh["command"] != "npx" || gh["type"] != nil || gh["tools"] != nil {
		t.Errorf("gemini entry = %v (no type or tools: agy derives the transport from the fields)", gh)
	}
	ss, _ = Read(h)
	if s := find(ss, "gemini", "gh"); s == nil || s.Env["GITHUB_TOKEN"] != "ghp_secretsecret" {
		t.Errorf("read back = %+v", s)
	}
	// An HTTP server is a url; the existing server and other keys stay.
	plan, err = Plan(h, *find(ss, "claude", "docs-server"), "gemini")
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	ss, _ = Read(h)
	if s := find(ss, "gemini", "docs-server"); s == nil || s.Transport != "http" || s.URL != "https://docs.example/mcp" {
		t.Errorf("http copy = %+v", s)
	}
	if find(ss, "gemini", "gh") == nil {
		t.Error("the earlier server was lost")
	}
	if baks, _ := filepath.Glob(h.GeminiConfig + ".hivemind-*"); len(baks) < 1 {
		t.Error("no backup of the existing file")
	}
	// And from Gemini to another agent.
	if _, err := Plan(h, *find(ss, "gemini", "gh"), "copilot"); err != nil {
		t.Errorf("copy from Gemini: %v", err)
	}
}

func TestGeminiRefusals(t *testing.T) {
	h := geminiHomes(t)
	os.WriteFile(h.CopilotConfig, []byte(`{"mcpServers": {"events": {"type": "sse", "url": "https://s.example/sse", "tools": ["*"]}}}`), 0o600)
	ss, _ := Read(h)
	if _, err := Plan(h, *find(ss, "copilot", "events"), "gemini"); err == nil {
		t.Error("copied an SSE server to Gemini, which speaks streamable HTTP only")
	}
	h.GeminiConfig = ""
	if _, err := Plan(h, *find(ss, "claude", "gh"), "gemini"); err == nil {
		t.Error("planned a copy with no Gemini config path")
	}
}
