package approvals

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func fixture(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func sourceAt(t *testing.T, inv Inventory, path string) Source {
	t.Helper()
	for _, s := range inv.Sources {
		if s.Path == path {
			return s
		}
	}
	t.Fatalf("missing source %s", path)
	return Source{}
}
func TestInspectionScopesAndReadOnly(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	h := agent.Homes{Home: home, Codex: filepath.Join(home, "custom-codex"), Claude: filepath.Join(home, "custom-claude"), Copilot: filepath.Join(home, "custom-copilot")}
	global := filepath.Join(h.Codex, "rules", "default.rules")
	local := filepath.Join(project, ".codex", "rules", "build.rules")
	managed := filepath.Join(t.TempDir(), "managed.json")
	fixture(t, global, `prefix_rule(pattern=["git", "status"], decision="allow")`)
	fixture(t, local, `prefix_rule(pattern=["go", ["test", "vet"]], decision="prompt")`)
	fixture(t, managed, `{"permissions":{"deny":["Bash(git push *)"]}}`)
	i := Inspector{Homes: h, Managed: []Source{{Agent: "claude", Path: managed, Format: "claude"}}}
	before, _ := os.ReadFile(global)
	st, _ := os.Stat(global)
	inv, err := i.Inspect(project)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, scope, decision string }{{global, "global", "allow"}, {local, "project", "ask"}, {managed, "managed", "deny"}} {
		s := sourceAt(t, inv, tc.path)
		if s.Scope != tc.scope || len(s.Rules) != 1 || s.Rules[0].Decision != tc.decision || s.Reload == "" || len(s.Revision) != 64 {
			t.Fatalf("%s: %+v", tc.path, s)
		}
	}
	after, _ := os.ReadFile(global)
	st2, _ := os.Stat(global)
	if string(before) != string(after) || st.ModTime() != st2.ModTime() {
		t.Fatal("inspection changed a source")
	}
	if _, err := os.Stat(h.Claude); !os.IsNotExist(err) {
		t.Fatal("inspection created a missing config directory")
	}
	if len(inv.Limitations) < 3 {
		t.Fatal("missing coverage limitations")
	}
	globalInv, err := i.Inspect("global")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range globalInv.Sources {
		if s.Path == local {
			t.Fatal("global inspection read project source")
		}
	}
	old := sourceAt(t, inv, global).Revision
	fixture(t, global, `prefix_rule(pattern=["git", "diff"], decision="forbidden")`)
	inv, _ = i.Inspect(project)
	if sourceAt(t, inv, global).Revision == old {
		t.Fatal("refresh reused stale snapshot")
	}
	for _, scope := range []string{"", ".", filepath.Join(project, "missing"), global} {
		if _, err := i.Inspect(scope); err == nil {
			t.Fatalf("accepted invalid scope %q", scope)
		}
	}
}
func TestSourceStates(t *testing.T) {
	for _, tc := range []struct{ name, format, text, status string }{
		{"empty", "claude", "", "empty"},
		{"whitespace", "codex", " \n\t", "empty"},
		{"malformed-json", "claude", `{"permissions":`, "unsupported"},
		{"malformed-toml", "codex-config", `approval_policy = [`, "unsupported"},
		{"null", "claude", `null`, "unsupported"},
		{"duplicate-key", "claude", `{"permissions":{"deny":["Bash(rm)"]},"permissions":{"allow":["Bash(rm)"]}}`, "unsupported"},
		{"duplicate-decision", "claude", `{"permissions":{"allow":["Bash(ls)"],"allow":["Bash(rm)"]}}`, "unsupported"},
		{"malformed-array", "claude", `{"permissions":{"allow":["Bash(ls)",17]}}`, "unsupported"},
		{"partial-file", "claude", `{"permissions":{"deny":["Bash(rm)"],"allow":[17]}}`, "unsupported"},
		{"partial-codex", "codex", `prefix_rule(pattern=["git"]) future_rule()`, "unsupported"},
		{"null-pattern", "claude", `{"permissions":{"allow":[null]}}`, "unsupported"},
		{"unknown", "unknown", "allow everything\n", "unsupported"},
		{"jsonc", "copilot-settings", "// comment\n{}", "unsupported"},
		{"no-rules", "claude", `{"model":"example"}`, "readable"},
		{"config", "codex-config", "approval_policy = 'on-request'\nsandbox_mode = 'workspace-write'\n", "readable"},
		{"managed", "requirements", "allowed_approval_policies = ['untrusted']", "unsupported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "source")
			fixture(t, p, tc.text)
			s := read(Source{Agent: "codex", Path: p, Format: tc.format}, "global")
			if s.Status != tc.status || s.Text != tc.text {
				t.Fatalf("%+v", s)
			}
			if tc.status == "unsupported" && len(s.Rules) > 0 {
				t.Fatal("inferred rules from unsupported source")
			}
		})
	}
	dir := t.TempDir()
	s := read(Source{Path: filepath.Join(dir, "missing")}, "global")
	if s.Status != "missing" {
		t.Fatal(s)
	}
	s = read(Source{Path: dir}, "global")
	if s.Status != "unreadable" {
		t.Fatal(s)
	}
	p := filepath.Join(dir, "large")
	fixture(t, p, strings.Repeat("x", maxBytes+1))
	s = read(Source{Path: p}, "global")
	if s.Status != "unreadable" || s.Text != "" {
		t.Fatal("unbounded read", s.Status)
	}
	p = filepath.Join(dir, "private")
	fixture(t, p, "{}")
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(p, 0600)
	if os.Geteuid() != 0 {
		s = read(Source{Path: p, Format: "claude"}, "global")
		if s.Status != "unreadable" {
			t.Fatal(s)
		}
	}
}
func TestCodexLiteralRules(t *testing.T) {
	text := `# these examples are never executed
prefix_rule(
 pattern = ["git", ['status', "diff"]],
 decision = "prompt", justification = "Review first",
 match = ["git status"], not_match = ["git push"],
)
prefix_rule(pattern=["rm"], decision="forbidden")
prefix_rule(pattern=["rg", "--files"])
`
	s := Source{Text: text}
	if err := parseCodex(&s); err != nil {
		t.Fatal(err)
	}
	if len(s.Rules) != 3 || s.Rules[0].Pattern != `["git", ['status', "diff"]]` || s.Rules[0].Locator != "line 2" || s.Rules[0].Decision != "ask" || s.Rules[1].Decision != "deny" || s.Rules[2].Decision != "allow" {
		t.Fatalf("%+v", s.Rules)
	}
	for _, text := range []string{
		`prefix_rule(pattern=["git"]`,
		`prefix_rule(pattern=[], decision="allow")`,
		`prefix_rule(pattern=[[]], decision="allow")`,
		`prefix_rule(pattern=["git"], decision="surprise")`,
		`prefix_rule(pattern=["git"], decision="allow", future=True)`,
		`prefix_rule(pattern=["git"] + ["push"])`,
		`prefix_rule(pattern=["git"], pattern=["rm"])`,
		`prefix_rule(pattern=["git"], match="git status")`,
		`commands=["git"]; prefix_rule(pattern=commands)`,
		`load("policy.star", "policy")`,
		`prefix_rule(pattern=["git"]); run("touch /tmp/must-not-execute")`,
		`prefix_rule(pattern=["git"]) if False else None`,
		`prefix_rule(pattern=["git"])prefix_rule(pattern=["rm"])`,
		`  prefix_rule(pattern=["git"])`,
		`prefix_rule(pattern=["git"], justification="")`,
	} {
		s := Source{Text: text}
		if err := parseCodex(&s); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
	b, err := os.ReadFile("../../contrib/codex/hivemind.rules")
	if err != nil {
		t.Fatal(err)
	}
	s = Source{Text: string(b)}
	if err := parseCodex(&s); err != nil || len(s.Rules) != 7 {
		t.Fatalf("project format: %v %+v", err, s.Rules)
	}
}
func TestClaudeDecisionsAndUnknownKeys(t *testing.T) {
	text := `{"permissions":{"allow":["Bash(git status)","Read(src/**)"],"ask":["Bash(npm test)"],"deny":["Bash(rm *)"],"future":{"keep":true},"defaultMode":"default"},"hooks":{"keep":true}}`
	s := Source{Text: text}
	if err := parsePermissions(&s); err != nil {
		t.Fatal(err)
	}
	if len(s.Rules) != 4 || s.Rules[0].Decision != "deny" || s.Rules[1].Decision != "ask" || s.Rules[2].Locator != "permissions.allow[0]" || s.Text != text || len(s.Context) != 1 {
		t.Fatalf("%+v", s)
	}
}
func TestCopilotLocationsAndLegacy(t *testing.T) {
	home, project, other := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(project, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	fixture(t, filepath.Join(project, ".git", "HEAD"), "ref: refs/heads/main\n")
	doc := map[string]any{"locations": map[string]any{project: map[string]any{"tool_approvals": []any{map[string]any{"kind": "commands", "commandIdentifiers": []string{"git status", "go test:*"}}, map[string]any{"kind": "write"}}, "allowed_directories": []string{other}}, other: map[string]any{"tool_approvals": []any{map[string]any{"kind": "commands", "commandIdentifiers": []string{"npm test"}}}}}}
	b, _ := json.Marshal(doc)
	s := Source{Text: string(b)}
	if err := parseCopilot(&s, project); err != nil {
		t.Fatal(err)
	}
	if len(s.Rules) != 2 || s.Rules[0].Project != project || s.Rules[0].Pattern != "git status" || s.Rules[1].Decision != "allow" {
		t.Fatalf("%+v", s)
	}
	s = Source{Text: string(b)}
	if err := parseCopilot(&s, "global"); err != nil || len(s.Rules) != 3 {
		t.Fatalf("all locations: %v %+v", err, s)
	}
	h := agent.Homes{Codex: filepath.Join(home, "codex"), Claude: filepath.Join(home, "claude"), Copilot: filepath.Join(home, "copilot")}
	legacy := filepath.Join(h.Copilot, "permissions-config")
	fixture(t, legacy, string(b))
	i := Inspector{Homes: h}
	inv, err := i.Inspect(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(sourceAt(t, inv, legacy).Rules) != 2 {
		t.Fatal("legacy format not read")
	}
	fixture(t, filepath.Join(h.Copilot, "permissions-config.json"), "{}")
	inv, _ = i.Inspect(project)
	if s := sourceAt(t, inv, legacy); s.Scope != "inactive legacy" || len(s.Rules) != 0 {
		t.Fatal("legacy should not contribute rules", s)
	}
	for _, text := range []string{`{"locations":null}`, `{"locations":{"relative":{}}}`, `{"locations":{"/repo":{"tool_approvals":null}}}`, `{"locations":{"/repo":{"tool_approvals":[{"kind":"commands"}]}}}`} {
		s := Source{Text: text}
		if err := parseCopilot(&s, "global"); err == nil {
			t.Errorf("accepted %s", text)
		}
	}
}
func TestCopilotWorktreeRoot(t *testing.T) {
	main, work := t.TempDir(), t.TempDir()
	gd := filepath.Join(main, ".git", "worktrees", "branch")
	fixture(t, filepath.Join(work, ".git"), "gitdir: "+gd+"\n")
	fixture(t, filepath.Join(gd, "HEAD"), "ref: refs/heads/branch\n")
	fixture(t, filepath.Join(gd, "commondir"), "../..\n")
	if got := permissionRoot(work); got != main {
		t.Fatalf("got %s, want %s", got, main)
	}
	sub := filepath.Join(work, "nested")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	if got := permissionRoot(sub); got != main {
		t.Fatal(got)
	}
}
func TestRulesDirectoriesAndSymlinkAttribution(t *testing.T) {
	home := t.TempDir()
	h := agent.Homes{Codex: filepath.Join(home, "codex"), Claude: filepath.Join(home, "claude"), Copilot: filepath.Join(home, "copilot")}
	i := Inspector{Homes: h}
	dir := filepath.Join(h.Codex, "rules")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	inv, _ := i.Inspect("global")
	if sourceAt(t, inv, dir).Status != "empty" {
		t.Fatal("empty rules directory missing")
	}
	actual := filepath.Join(t.TempDir(), "shared.rules")
	fixture(t, actual, `prefix_rule(pattern=["git", "status"])`)
	link := filepath.Join(dir, "linked.rules")
	if err := os.Symlink(actual, link); err != nil {
		t.Fatal(err)
	}
	fixture(t, filepath.Join(dir, "future.policy"), "future permission format")
	inv, _ = i.Inspect("global")
	s := sourceAt(t, inv, link)
	if s.Resolved != actual || len(s.Rules) != 1 {
		t.Fatalf("%+v", s)
	}
	if sourceAt(t, inv, filepath.Join(dir, "future.policy")).Status != "unsupported" {
		t.Fatal("unknown source not preserved")
	}
}

func TestRulesDirectoryFailureAndLimit(t *testing.T) {
	h := agent.Homes{Codex: filepath.Join(t.TempDir(), "codex"), Claude: filepath.Join(t.TempDir(), "claude"), Copilot: filepath.Join(t.TempDir(), "copilot")}
	i := Inspector{Homes: h}
	dir := filepath.Join(h.Codex, "rules")
	fixture(t, dir, "not a directory")
	inv, err := i.Inspect("global")
	if err != nil {
		t.Fatal(err)
	}
	if sourceAt(t, inv, dir).Status != "unreadable" {
		t.Fatal("non-directory not identified")
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < maxFiles+1; n++ {
		fixture(t, filepath.Join(dir, fmt.Sprintf("%03d.rules", n)), `prefix_rule(pattern=["git", "status"])`)
	}
	inv, err = i.Inspect("global")
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, s := range inv.Sources {
		if s.Format == "codex" {
			count++
		}
	}
	if count != maxFiles || !strings.Contains(strings.Join(inv.Limitations, " "), "first 100 entries") {
		t.Fatal("directory limit not reported", count)
	}
}

func TestCopilotFutureShapeRemainsSource(t *testing.T) {
	text := `{"locations":{"/repo":{"tool_approvals":[{"kind":"commands","commandIdentifiers":["git:*"],"condition":"future"}]}}}`
	path := filepath.Join(t.TempDir(), "permissions-config.json")
	fixture(t, path, text)
	s := read(Source{Agent: "copilot", Path: path, Format: "copilot"}, "global")
	if len(s.Rules) != 0 || s.Text != text || !strings.Contains(s.Message, "Unrecognized") {
		t.Fatalf("%+v", s)
	}
}
