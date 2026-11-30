package instructions

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func auditFixture(t *testing.T) (agent.Homes, string) {
	t.Helper()
	home := t.TempDir()
	repo := filepath.Join(home, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	return agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"), Copilot: filepath.Join(home, ".copilot")}, repo
}
func auditState(t *testing.T, a []Audit, who, path string) string {
	t.Helper()
	for _, v := range a {
		if v.Agent == who {
			for _, f := range v.Files {
				if f.Path == path {
					return f.State
				}
			}
		}
	}
	t.Fatalf("no audit entry for %s %s", who, path)
	return ""
}
func TestAuditClaudeCoexistenceAndPersonalFile(t *testing.T) {
	h, repo := auditFixture(t)
	p := filepath.Join(repo, "AGENTS.md")
	write(t, filepath.Join(h.Claude, "CLAUDE.md"), "personal")
	write(t, p, "shared")
	if got := auditState(t, AuditFiles(repo, h), "claude", p); got != "expected" {
		t.Fatalf("personal file suppressed project: %s", got)
	}
	write(t, filepath.Join(repo, "CLAUDE.local.md"), "local")
	if got := auditState(t, AuditFiles(repo, h), "claude", p); got != "ignored" {
		t.Fatal(got)
	}
	write(t, filepath.Join(h.Claude, "settings.json"), `{"pluginConfigs":{"cc-plugin-agents-md@builtin":{"options":{"instructionFiles":"claude-md-and-agents-md"}}}}`)
	if got := auditState(t, AuditFiles(repo, h), "claude", p); got != "expected" {
		t.Fatal(got)
	}
}
func TestAuditAncestorAndCodexOverride(t *testing.T) {
	h, repo := auditFixture(t)
	sub := filepath.Join(repo, "nested")
	os.MkdirAll(sub, 0700)
	write(t, filepath.Join(h.Home, "CLAUDE.md"), "ancestor")
	write(t, filepath.Join(repo, "AGENTS.md"), "shared")
	write(t, filepath.Join(repo, "AGENTS.override.md"), "override")
	a := AuditFiles(sub, h)
	if got := auditState(t, a, "claude", filepath.Join(repo, "AGENTS.md")); got != "ignored" {
		t.Fatal(got)
	}
	if got := auditState(t, a, "codex", filepath.Join(repo, "AGENTS.md")); got != "ignored" {
		t.Fatal(got)
	}
	if got := auditState(t, a, "codex", filepath.Join(repo, "AGENTS.override.md")); got != "expected" {
		t.Fatal(got)
	}
}
func TestAuditReadFailureIsNotMissing(t *testing.T) {
	h, repo := auditFixture(t)
	p := filepath.Join(repo, "AGENTS.override.md")
	os.MkdirAll(p, 0700)
	write(t, filepath.Join(repo, "AGENTS.md"), "fallback")
	a := AuditFiles(repo, h)
	if got := auditState(t, a, "codex", p); got != "unknown" {
		t.Fatal(got)
	}
	if got := auditState(t, a, "codex", filepath.Join(repo, "AGENTS.md")); got != "unknown" {
		t.Fatal(got)
	}
}
func TestAuditCustomFallbackAndBudget(t *testing.T) {
	h, repo := auditFixture(t)
	p := filepath.Join(repo, "TEAM.md")
	write(t, filepath.Join(h.Codex, "config.toml"), "project_doc_fallback_filenames = ['TEAM.md']\nproject_doc_max_bytes = 4\n")
	write(t, p, "too long")
	if got := auditState(t, AuditFiles(repo, h), "codex", p); got != "unknown" {
		t.Fatal(got)
	}
	write(t, p, "ok")
	if got := auditState(t, AuditFiles(repo, h), "codex", p); got != "expected" {
		t.Fatal(got)
	}
}
func TestAuditInvalidSettingsAndManagedOnly(t *testing.T) {
	h, repo := auditFixture(t)
	p := filepath.Join(h.Claude, "CLAUDE.md")
	write(t, p, "personal")
	write(t, filepath.Join(h.Claude, "settings.json"), "invalid")
	if got := auditState(t, AuditFiles(repo, h), "claude", p); got != "unknown" {
		t.Fatal(got)
	}
	write(t, filepath.Join(h.Claude, "settings.json"), `{"pluginConfigs":{"cc-plugin-agents-md@builtin":{"options":{"instructionFiles":"managed-only"}}}}`)
	if got := auditState(t, AuditFiles(repo, h), "claude", p); got != "ignored" {
		t.Fatal(got)
	}
}
func TestAuditUntrustedProjectConfigNotAsserted(t *testing.T) {
	h, repo := auditFixture(t)
	p := filepath.Join(repo, "AGENTS.md")
	write(t, p, "shared")
	write(t, filepath.Join(repo, ".codex", "config.toml"), "project_doc_max_bytes = 0")
	a := AuditFiles(repo, h)
	if got := auditState(t, a, "codex", p); got != "unknown" {
		t.Fatal(got)
	}
	if !strings.Contains(strings.Join(a[1].Notes, " "), "trust") {
		t.Fatal(a[1].Notes)
	}
}

func TestMatrixUsesSameSettingsAsAudit(t *testing.T) {
	h, repo := auditFixture(t)
	write(t, filepath.Join(repo, "CLAUDE.md"), "claude")
	write(t, filepath.Join(repo, "AGENTS.md"), "shared")
	write(t, filepath.Join(h.Claude, "settings.json"), `{"pluginConfigs":{"cc-plugin-agents-md@builtin":{"options":{"instructionFiles":"claude-md-and-agents-md"}}}}`)
	for _, a := range ProjectWithHomes(repo, h).Agents {
		if a.Agent == "claude" && len(a.Reads) != 2 {
			t.Fatalf("matrix disagrees with audit: %+v", a)
		}
	}
}
