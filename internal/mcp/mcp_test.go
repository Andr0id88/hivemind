package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	toml "github.com/pelletier/go-toml/v2"
)

const claudeJSON = `{"numStartups": 5, "mcpServers": {
  "docs-server": {"type": "http", "url": "https://docs.example/mcp"},
  "gh": {"command": "npx", "args": ["-y", "server-github"], "env": {"GITHUB_TOKEN": "ghp_secretsecret"}}
}, "projects": {"/home/u/p": {"mcpServers": {"local-db": {"type": "stdio", "command": "db-mcp"}}}}}`

const codexTOML = `# my codex config
model = "gpt-5.5-codex"

[mcp_servers.existing]
command = "foo"
args = ["--bar"]
`

func homes(t *testing.T) Homes {
	t.Helper()
	d := t.TempDir()
	h := Homes{ClaudeJSON: filepath.Join(d, ".claude.json"), CodexConfig: filepath.Join(d, ".codex", "config.toml"),
		CopilotConfig: filepath.Join(d, ".copilot", "mcp-config.json")}
	os.MkdirAll(filepath.Dir(h.CodexConfig), 0o700)
	os.MkdirAll(filepath.Dir(h.CopilotConfig), 0o700)
	os.WriteFile(h.ClaudeJSON, []byte(claudeJSON), 0o600)
	os.WriteFile(h.CodexConfig, []byte(codexTOML), 0o600)
	return h
}

func find(ss []Server, agent, name string) *Server {
	for i := range ss {
		if ss[i].Agent == agent && ss[i].Name == name {
			return &ss[i]
		}
	}
	return nil
}

func TestReadAll(t *testing.T) {
	h := homes(t)
	ss, errs := Read(h)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	sd := find(ss, "claude", "docs-server")
	if sd == nil || sd.Transport != "http" || sd.URL != "https://docs.example/mcp" || sd.Scope != "user" {
		t.Errorf("docs-server = %+v", sd)
	}
	gh := find(ss, "claude", "gh")
	if gh == nil || gh.Transport != "stdio" || gh.Command != "npx" || gh.Env["GITHUB_TOKEN"] != "ghp_secretsecret" {
		t.Errorf("gh = %+v", gh)
	}
	if db := find(ss, "claude", "local-db"); db == nil || db.Scope != "/home/u/p" {
		t.Errorf("project server = %+v", db)
	}
	if ex := find(ss, "codex", "existing"); ex == nil || ex.Command != "foo" || len(ex.Args) != 1 {
		t.Errorf("codex server = %+v", ex)
	}
}

func TestMaskedHidesSecrets(t *testing.T) {
	h := homes(t)
	ss, _ := Read(h)
	m := find(ss, "claude", "gh").Masked()
	if m.Env["GITHUB_TOKEN"] == "ghp_secretsecret" || !strings.Contains(m.Env["GITHUB_TOKEN"], "•") {
		t.Errorf("masked env = %v", m.Env)
	}
}

func TestCopyToCodexAppendsOnly(t *testing.T) {
	h := homes(t)
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "gh"), "codex")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Secrets || strings.Contains(plan.Preview, "ghp_secretsecret") {
		t.Errorf("plan should warn about and mask the secret: %+v", plan)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(h.CodexConfig)
	if !strings.HasPrefix(string(after), codexTOML) {
		t.Errorf("existing text changed:\n%s", after)
	}
	var cfg struct {
		Model   string                    `toml:"model"`
		Servers map[string]map[string]any `toml:"mcp_servers"`
	}
	if err := toml.Unmarshal(after, &cfg); err != nil {
		t.Fatalf("result is not TOML: %v\n%s", err, after)
	}
	if cfg.Model != "gpt-5.5-codex" || cfg.Servers["existing"]["command"] != "foo" || cfg.Servers["gh"]["command"] != "npx" {
		t.Errorf("parsed = %+v", cfg)
	}
	if env, _ := cfg.Servers["gh"]["env"].(map[string]any); env["GITHUB_TOKEN"] != "ghp_secretsecret" {
		t.Errorf("env not copied: %v", cfg.Servers["gh"])
	}
	if baks, _ := filepath.Glob(h.CodexConfig + ".hivemind-*"); len(baks) != 1 {
		t.Errorf("backups = %v, want one", baks)
	}
}

func TestCopyToCopilotCreatesFile(t *testing.T) {
	h := homes(t)
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "docs-server"), "copilot")
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	after, _ := Read(h)
	c := find(after, "copilot", "docs-server")
	if c == nil || c.Transport != "http" || c.URL != "https://docs.example/mcp" {
		t.Errorf("copilot server = %+v", c)
	}
	raw, _ := os.ReadFile(h.CopilotConfig)
	if !strings.Contains(string(raw), `"tools"`) {
		t.Errorf("copilot entry lacks tools: %s", raw)
	}
}

func TestNameClashRefused(t *testing.T) {
	h := homes(t)
	ss, _ := Read(h)
	src := *find(ss, "codex", "existing")
	src.Agent = "claude" // pretend Claude has one with the same name
	if _, err := Plan(h, src, "codex"); err == nil {
		t.Error("plan to overwrite an existing Codex server accepted")
	}
}

func TestStaleTokenRefused(t *testing.T) {
	h := homes(t)
	ss, _ := Read(h)
	plan, _ := Plan(h, *find(ss, "claude", "gh"), "codex")
	os.WriteFile(h.CodexConfig, []byte(codexTOML+"\n# edited meanwhile\n"), 0o600)
	if err := Apply(h, plan.Token); err == nil {
		t.Error("applied a plan to a file that changed after the preview")
	}
}

func TestClaudeTargetIsACommand(t *testing.T) {
	h := homes(t)
	os.WriteFile(h.CodexConfig, []byte(codexTOML), 0o600)
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "codex", "existing"), "claude")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Token != "" || !strings.HasPrefix(plan.Command, "claude mcp add-json 'existing' ") {
		t.Errorf("claude plan = %+v; want a command to run, not a write", plan)
	}
}

func TestPreviewNeverShowsOtherServersSecrets(t *testing.T) {
	h := homes(t)
	os.WriteFile(h.CopilotConfig, []byte(`{"mcpServers": {"other": {"type": "local", "command": "x", "env": {"TOKEN": "supersecret"}, "tools": ["*"]}}}`), 0o600)
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "docs-server"), "copilot")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plan.Preview, "supersecret") {
		t.Errorf("preview leaks another server's secret:\n%s", plan.Preview)
	}
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(h.CopilotConfig)
	if !strings.Contains(string(raw), "supersecret") {
		t.Error("the existing server's secret was lost from the file")
	}
}

func TestNullServersDoesNotPanic(t *testing.T) {
	h := homes(t)
	os.WriteFile(h.CopilotConfig, []byte(`{"mcpServers": null}`), 0o600)
	ss, _ := Read(h)
	if _, err := Plan(h, *find(ss, "claude", "docs-server"), "copilot"); err != nil {
		t.Fatal(err)
	}
}

func TestSymlinkedConfigStaysALink(t *testing.T) {
	h := homes(t)
	real := filepath.Join(t.TempDir(), "dotfiles-config.toml")
	os.WriteFile(real, []byte(codexTOML), 0o600)
	os.Remove(h.CodexConfig)
	os.Symlink(real, h.CodexConfig)
	ss, _ := Read(h)
	plan, _ := Plan(h, *find(ss, "claude", "docs-server"), "codex")
	if err := Apply(h, plan.Token); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Lstat(h.CodexConfig); st.Mode()&os.ModeSymlink == 0 {
		t.Error("the symlink was replaced by a file")
	}
	if got, _ := os.ReadFile(real); !strings.Contains(string(got), "docs-server") {
		t.Error("the link's target did not get the server")
	}
}

func TestRefusesWhatCannotBeCarried(t *testing.T) {
	h := homes(t)
	os.WriteFile(h.CodexConfig, []byte(codexTOML+`
[mcp_servers.authed]
url = "https://x.example/mcp"
bearer_token_env_var = "X_TOKEN"
`), 0o600)
	os.WriteFile(h.CopilotConfig, []byte(`{"mcpServers": {"events": {"type": "sse", "url": "https://s.example/sse", "tools": ["*"]}}}`), 0o600)
	ss, _ := Read(h)
	if _, err := Plan(h, *find(ss, "codex", "authed"), "copilot"); err == nil {
		t.Error("copied a Codex server whose bearer token env var the target cannot express")
	}
	if _, err := Plan(h, *find(ss, "copilot", "events"), "codex"); err == nil {
		t.Error("copied an SSE server to Codex, which speaks streamable HTTP only")
	}
}

func TestOddNamesRefused(t *testing.T) {
	h := homes(t)
	s := Server{Agent: "codex", Name: "x; rm -rf ~", Transport: "stdio", Command: "c"}
	if _, err := Plan(h, s, "claude"); err == nil {
		t.Error("a name with shell metacharacters was accepted")
	}
}

func TestTokensInArgsAndURLAreMasked(t *testing.T) {
	s := Server{Agent: "claude", Name: "x", Transport: "stdio", Command: "c",
		Args: []string{"--api-key", "abc123", "--token=def456", "--verbose"}, URL: "https://h/mcp?api_key=ghi789&x=1"}
	m := s.Masked()
	joined := strings.Join(m.Args, " ") + " " + m.URL
	for _, secret := range []string{"abc123", "def456", "ghi789"} {
		if strings.Contains(joined, secret) {
			t.Errorf("%s not masked: %s", secret, joined)
		}
	}
	if !strings.Contains(joined, "--verbose") || !strings.Contains(joined, "x=1") {
		t.Errorf("masked too much: %s", joined)
	}
	if !hasSecrets(s) {
		t.Error("secrets in args/url not flagged")
	}
}

func TestApplyRefusesBrokenLinkThatAppearedAfterPreview(t *testing.T) {
	h := homes(t)
	ss, _ := Read(h)
	plan, err := Plan(h, *find(ss, "claude", "docs-server"), "copilot")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-config", h.CopilotConfig); err != nil {
		t.Fatal(err)
	}
	if err := Apply(h, plan.Token); err == nil {
		t.Fatal("applied a new config over a dangling link")
	}
	if link, err := os.Readlink(h.CopilotConfig); err != nil || link != "missing-config" {
		t.Fatalf("changed the link: %q, %v", link, err)
	}
}
