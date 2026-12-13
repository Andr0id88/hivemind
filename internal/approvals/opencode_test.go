package approvals

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func opencodeInspectorHomes(home string) agent.Homes {
	return agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"),
		Copilot: filepath.Join(home, ".copilot"), OpencodeConfig: filepath.Join(home, "xdg", "opencode")}
}

// opencode 2.5.0's global "permission" key in <config>/opencode.json: an
// action mapped to allow, ask or deny, or to a map of resource patterns
// (observed with `opencode debug agents` on 2026-12-09). Inspection is
// read-only and keeps the file's order.
func TestInspectOpencodePermission(t *testing.T) {
	home := t.TempDir()
	h := opencodeInspectorHomes(home)
	path := filepath.Join(h.OpencodeConfig, "opencode.json")
	text := `{"model": "local/model-a", "permission": {"edit": "ask", "bash": {"git status": "allow", "*": "ask", "rm *": "deny"}, "webfetch": "deny"}, "agent": {"plan": {"permission": {"edit": "deny"}}}}`
	fixture(t, path, text)
	st, _ := os.Stat(path)
	inv, err := Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if err != nil {
		t.Fatal(err)
	}
	s := sourceAt(t, inv, path)
	if s.Agent != "opencode" || s.Scope != "global" || s.Format != "opencode" || s.Status != "readable" || s.Reload == "" || len(s.Revision) != 64 {
		t.Fatalf("source = %+v", s)
	}
	type pd struct{ p, d, loc string }
	var got []pd
	for _, r := range s.Rules {
		got = append(got, pd{r.Pattern, r.Decision, r.Locator})
		if r.Explanation == "" || r.NativeDecision != r.Decision {
			t.Errorf("rule %+v", r)
		}
	}
	want := []pd{
		{"edit", "ask", "permission.edit"},
		{"bash(git status)", "allow", `permission.bash["git status"]`},
		{"bash(*)", "ask", `permission.bash["*"]`},
		{"bash(rm *)", "deny", `permission.bash["rm *"]`},
		{"webfetch", "deny", "permission.webfetch"},
		{"edit", "deny", "agent.plan.permission.edit"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rules = %v\nwant    %v", got, want)
	}
	if !strings.Contains(s.Message, "agent.") || !strings.Contains(s.Message, "opencode.json") {
		t.Errorf("message does not say what is left out and where to edit: %q", s.Message)
	}
	if b, _ := os.ReadFile(path); string(b) != text {
		t.Fatal("inspection changed opencode.json")
	}
	if st2, _ := os.Stat(path); !st2.ModTime().Equal(st.ModTime()) {
		t.Fatal("inspection touched opencode.json")
	}
	// One decision for everything.
	fixture(t, path, `{"permission": "allow"}`)
	inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if s := sourceAt(t, inv, path); len(s.Rules) != 1 || s.Rules[0].Pattern != "*" || s.Rules[0].Decision != "allow" || s.Rules[0].Locator != "permission" {
		t.Fatalf("permission string = %+v", s.Rules)
	}
	// No permission key: readable, no rules.
	fixture(t, path, `{"model": "local/model-a"}`)
	inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if s := sourceAt(t, inv, path); s.Status != "readable" || len(s.Rules) != 0 {
		t.Fatalf("no permission key = %+v", s)
	}
}

func TestInspectOpencodeMissingUnsupportedAndHomeless(t *testing.T) {
	home := t.TempDir()
	h := opencodeInspectorHomes(home)
	path := filepath.Join(h.OpencodeConfig, "opencode.json")
	inv, _ := Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if s := sourceAt(t, inv, path); s.Status != "missing" || s.Agent != "opencode" {
		t.Fatalf("missing = %+v", s)
	}
	for _, text := range []string{"{\n // a comment\n \"permission\": {}\n}", `{"permission": {"edit": "sometimes"}}`, `{"permission": {"bash": ["ls"]}}`, `{"permission": 3}`} {
		fixture(t, path, text)
		inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
		if s := sourceAt(t, inv, path); s.Status != "unsupported" || len(s.Rules) != 0 || s.Text != text {
			t.Errorf("%s: %+v", text, s)
		}
	}
	// A personal file: a project inspection shows it as global.
	inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect(t.TempDir())
	if s := sourceAt(t, inv, path); s.Scope != "global" {
		t.Fatalf("project scope = %+v", s)
	}
	h.OpencodeConfig = ""
	inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	for _, s := range inv.Sources {
		if s.Agent == "opencode" {
			t.Fatalf("listed %+v without an opencode config folder", s)
		}
	}
}

// Hivemind does not edit opencode's permissions.
func TestEditorRefusesOpencode(t *testing.T) {
	home := t.TempDir()
	h := opencodeInspectorHomes(home)
	e := &Editor{Inspector: Inspector{Homes: h, Managed: []Source{}}, Data: t.TempDir()}
	_, err := e.Open("global", "opencode", "")
	if err == nil || !strings.Contains(err.Error(), "opencode.json") {
		t.Fatalf("Open = %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.OpencodeConfig, "opencode.json")); !os.IsNotExist(err) {
		t.Fatal("the editor created opencode.json")
	}
}

func TestOpencodeProjectAndAgentPermissions(t *testing.T) {
	h := opencodeInspectorHomes(t.TempDir())
	project := t.TempDir()
	path := filepath.Join(project, "opencode.json")
	fixture(t, path, `{"permission":null,"agent":{"review":{"permission":{"edit":"deny","read":{"*":"allow"}}}}}`)
	inv, err := Inspector{Homes: h, Managed: []Source{}}.Inspect(project)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceAt(t, inv, path)
	if s.Scope != "project" || s.Status != "readable" || len(s.Rules) != 2 || s.Rules[0].Locator != "agent.review.permission.edit" || s.Rules[1].Pattern != "read(*)" || !strings.Contains(s.Rules[1].Explanation, "review") {
		t.Fatalf("per-agent rules: %+v", s)
	}
}
