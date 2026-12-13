package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// opencode 2.5.0 keeps MCP servers in <config>/opencode.json under
// "mcp" -> "servers", as `opencode mcp add --global` wrote them on
// 2026-12-09: {"type":"local","command":[cmd, args...],"environment":{...}}
// or {"type":"remote","url":...,"headers":{...}}, no "enabled" key.
func opencodeHomes(t *testing.T) Homes {
	h := homes(t)
	h.OpencodeConfig = filepath.Join(filepath.Dir(h.ClaudeJSON), "xdg", "opencode", "opencode.json")
	os.MkdirAll(filepath.Dir(h.OpencodeConfig), 0o700)
	return h
}

// goophy and the user write this file too: provider and model.
const opencodeJSON = `{
  "$schema": "https://opencode.ai/config.json",
  "provider": {"local": {"options": {"baseURL": "http://127.0.0.1:9/v1"}, "models": {"model-a": {}}}},
  "model": "local/model-a"
}
`

func TestOpencodeConfigPath(t *testing.T) {
	h := HomesOf(agent.Homes{OpencodeConfig: filepath.Join("/h", "xdg", "opencode")})
	if h.OpencodeConfig != filepath.Join("/h", "xdg", "opencode", "opencode.json") {
		t.Fatalf("OpencodeConfig = %q", h.OpencodeConfig)
	}
	if h := HomesOf(agent.Homes{}); h.OpencodeConfig != "" {
		t.Fatalf("no opencode config folder: OpencodeConfig = %q", h.OpencodeConfig)
	}
}

func TestReadOpencode(t *testing.T) {
	h := opencodeHomes(t)
	os.WriteFile(h.OpencodeConfig, []byte(`{"model": "local/model-a", "mcp": {"servers": {
  "db": {"type": "local", "command": ["db-mcp", "--ro"], "environment": {"DB_READONLY": "true"}},
  "remote": {"type": "remote", "url": "https://mcp.example/mcp", "headers": {"Authorization": "Bearer ${X}"}}
}}}`), 0o600)
	ss, errs := Read(h)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if s := find(ss, "opencode", "db"); s == nil || s.Transport != "stdio" || s.Command != "db-mcp" || !slices.Equal(s.Args, []string{"--ro"}) || s.Env["DB_READONLY"] != "true" || s.File != h.OpencodeConfig || s.Scope != "user" {
		t.Errorf("db = %+v", s)
	}
	if s := find(ss, "opencode", "remote"); s == nil || s.Transport != "http" || s.URL != "https://mcp.example/mcp" || s.Headers["Authorization"] != "Bearer ${X}" {
		t.Errorf("remote = %+v", s)
	}
	// A config without servers, or none at all, is no servers.
	os.WriteFile(h.OpencodeConfig, []byte(opencodeJSON), 0o600)
	if ss, errs := Read(h); len(errs) != 0 || find(ss, "opencode", "db") != nil {
		t.Fatalf("no servers: %v %v", ss, errs)
	}
	// One Hivemind cannot parse is an error naming the file, never an empty list.
	os.WriteFile(h.OpencodeConfig, []byte("{\n  // mine\n  \"mcp\": {}\n}\n"), 0o600)
	_, errs = Read(h)
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "opencode") || !strings.Contains(errs[0].Error(), h.OpencodeConfig) {
		t.Fatalf("errors = %v", errs)
	}
	ss, _ = Read(h)
	if _, err := Plan(h, *find(ss, "claude", "gh"), "opencode"); err == nil {
		t.Error("planned an addition to a config Hivemind cannot read")
	}
}

// topKeys are the keys of a JSON object, in order, and their values.
func topKeys(t *testing.T, b []byte) ([]string, map[string]json.RawMessage) {
	t.Helper()
	m := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.Token()
	var order []string
	for dec.More() {
		k, _ := dec.Token()
		order = append(order, k.(string))
		var skip json.RawMessage
		dec.Decode(&skip)
	}
	return order, m
}

func compact(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestCopyToOpencode(t *testing.T) {
	h := opencodeHomes(t)
	os.WriteFile(h.OpencodeConfig, []byte(opencodeJSON), 0o600)
	_, before := topKeys(t, []byte(opencodeJSON))
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "gh"), "opencode")
	if err != nil {
		t.Fatal(err)
	}
	if plan.File != h.OpencodeConfig || !plan.Secrets || strings.Contains(plan.Preview, "ghp_secretsecret") || !strings.Contains(plan.Preview, `"servers"`) {
		t.Errorf("plan = %+v", plan)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(h.OpencodeConfig)
	order, after := topKeys(t, raw)
	if !slices.Equal(order, []string{"$schema", "provider", "model", "mcp"}) {
		t.Errorf("keys = %v\n%s", order, raw)
	}
	for _, k := range []string{"$schema", "provider", "model"} {
		if compact(t, after[k]) != compact(t, before[k]) {
			t.Errorf("%s changed: %s", k, after[k])
		}
	}
	var d struct {
		MCP struct {
			Servers map[string]map[string]any `json:"servers"`
		} `json:"mcp"`
	}
	json.Unmarshal(raw, &d)
	gh := d.MCP.Servers["gh"]
	if gh["type"] != "local" || gh["enabled"] != nil || gh["args"] != nil || gh["env"] != nil {
		t.Errorf("local entry = %v", gh)
	}
	if cmd, _ := json.Marshal(gh["command"]); string(cmd) != `["npx","-y","server-github"]` {
		t.Errorf("command = %s", cmd)
	}
	if env, _ := gh["environment"].(map[string]any); env["GITHUB_TOKEN"] != "ghp_secretsecret" {
		t.Errorf("environment = %v", gh["environment"])
	}
	ss, _ = Read(h)
	if s := find(ss, "opencode", "gh"); s == nil || s.Command != "npx" || s.Env["GITHUB_TOKEN"] != "ghp_secretsecret" {
		t.Errorf("read back = %+v", s)
	}
	if baks, _ := filepath.Glob(h.OpencodeConfig + ".hivemind-*"); len(baks) != 1 {
		t.Error("no backup of the existing file")
	}
	// A remote server: url, no headers key when it has none; the earlier
	// server and every other key stay.
	plan, err = Plan(h, *find(ss, "claude", "docs-server"), "opencode")
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(h.OpencodeConfig)
	d.MCP.Servers = nil
	json.Unmarshal(raw, &d)
	if r := d.MCP.Servers["docs-server"]; r["type"] != "remote" || r["url"] != "https://docs.example/mcp" || r["headers"] != nil || r["enabled"] != nil || len(r) != 2 {
		t.Errorf("remote entry = %v", r)
	}
	if d.MCP.Servers["gh"] == nil {
		t.Error("the earlier server was lost")
	}
	if order, after = topKeys(t, raw); !slices.Equal(order, []string{"$schema", "provider", "model", "mcp"}) || compact(t, after["provider"]) != compact(t, before["provider"]) {
		t.Errorf("second copy changed other keys: %s", raw)
	}
	// And from opencode to another agent.
	ss, _ = Read(h)
	if _, err := Plan(h, *find(ss, "opencode", "gh"), "copilot"); err != nil {
		t.Errorf("copy from opencode: %v", err)
	}
}

// A missing opencode.json is created holding just the server; an "mcp"
// object with other keys keeps them, in order.
func TestCopyToOpencodeCreatesAndKeepsNestedKeys(t *testing.T) {
	h := opencodeHomes(t)
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "gh"), "opencode")
	if err != nil || !plan.Creates {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	ss, _ = Read(h)
	if find(ss, "opencode", "gh") == nil {
		t.Fatal("created file holds no server")
	}
	os.WriteFile(h.OpencodeConfig, []byte(`{"mcp": {"zeta": 1, "servers": null, "alpha": {"b": 2, "a": 1}}, "model": "local/model-a"}`), 0o600)
	plan, err = Plan(h, *find(ss, "claude", "gh"), "opencode")
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(h.OpencodeConfig)
	order, top := topKeys(t, raw)
	inner, m := topKeys(t, top["mcp"])
	if !slices.Equal(order, []string{"mcp", "model"}) || !slices.Equal(inner, []string{"zeta", "servers", "alpha"}) || compact(t, m["alpha"]) != `{"b":2,"a":1}` {
		t.Errorf("nested keys not kept:\n%s", raw)
	}
	// "mcp" that is not an object is refused, not overwritten.
	os.WriteFile(h.OpencodeConfig, []byte(`{"mcp": "off"}`), 0o600)
	if _, err := Plan(h, *find(ss, "claude", "gh"), "opencode"); err == nil {
		t.Error("planned over a non-object mcp key")
	}
}

func TestOpencodeRefusals(t *testing.T) {
	h := opencodeHomes(t)
	os.WriteFile(h.CopilotConfig, []byte(`{"mcpServers": {"events": {"type": "sse", "url": "https://s.example/sse", "tools": ["*"]}}}`), 0o600)
	ss, _ := Read(h)
	if _, err := Plan(h, *find(ss, "copilot", "events"), "opencode"); err == nil {
		t.Error("copied an SSE server to opencode, whose SSE support is not verified")
	}
	h.OpencodeConfig = ""
	if _, err := Plan(h, *find(ss, "claude", "gh"), "opencode"); err == nil {
		t.Error("planned a copy with no opencode config path")
	}
}

func TestOpencodeReportsInvalidServersAndKeepsGoodOnes(t *testing.T) {
	ss, err := readOpencode([]byte(`{"mcp":{"servers":{"a":{"type":"local","command":[]},"b":{"type":"unexpected"},"c":{"type":"remote"},"good":{"type":"local","command":["demo"]}}}}`), "fixture")
	if err == nil || len(ss) != 1 || ss[0].Name != "good" {
		t.Fatalf("servers %+v, err %v", ss, err)
	}
}
