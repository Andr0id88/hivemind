package approvals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
)

func geminiInspectorHomes(home string) agent.Homes {
	return agent.Homes{Home: home, Claude: filepath.Join(home, ".claude"), Codex: filepath.Join(home, ".codex"),
		Copilot: filepath.Join(home, ".copilot"), Antigravity: filepath.Join(home, ".gemini", "antigravity-cli")}
}

// agy's permission rules: permissions.allow, .ask and .deny in
// ~/.gemini/antigravity-cli/settings.json, as patterns like command(gh pr
// list) (its own headless notice: "Add an allow-rule under
// permissions.allow in settings.json", and its docs, read out of the binary
// on 2026-11-15). Inspection is read-only.
func TestInspectGeminiSettingsPermissions(t *testing.T) {
	home := t.TempDir()
	h := geminiInspectorHomes(home)
	settings := filepath.Join(h.Antigravity, "settings.json")
	text := `{"colorScheme": "dark", "permissions": {"allow": ["command(gh pr list)", "read_url(github.com)"], "deny": ["command(rm)"], "ask": ["mcp(db/query)"]}}`
	fixture(t, settings, text)
	st, _ := os.Stat(settings)
	inv, err := Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if err != nil {
		t.Fatal(err)
	}
	s := sourceAt(t, inv, settings)
	if s.Agent != "gemini" || s.Scope != "global" || s.Status != "readable" || s.Reload == "" || len(s.Revision) != 64 {
		t.Fatalf("source = %+v", s)
	}
	got := map[string]string{}
	for _, r := range s.Rules {
		got[r.Pattern] = r.Decision
		if r.Explanation == "" || r.Locator == "" || r.NativeDecision != r.Decision {
			t.Errorf("rule %+v", r)
		}
	}
	want := map[string]string{"command(gh pr list)": "allow", "read_url(github.com)": "allow", "command(rm)": "deny", "mcp(db/query)": "ask"}
	if len(got) != len(want) {
		t.Fatalf("rules = %v", got)
	}
	for p, d := range want {
		if got[p] != d {
			t.Errorf("%s: %q, want %q", p, got[p], d)
		}
	}
	if !strings.Contains(s.Message, "agy") {
		t.Errorf("message does not say where these are edited: %q", s.Message)
	}
	if b, _ := os.ReadFile(settings); string(b) != text {
		t.Fatal("inspection changed agy's settings")
	}
	if st2, _ := os.Stat(settings); !st2.ModTime().Equal(st.ModTime()) {
		t.Fatal("inspection touched agy's settings")
	}
}

// Missing settings are listed as missing, never as an empty allow list; a
// file Hivemind cannot parse is unsupported with its text kept. Approvals
// agy saves itself go to ~/.gemini/config/config.json, whose format is not
// documented: listed as source, no decisions inferred.
func TestInspectGeminiMissingUnreadableAndSaved(t *testing.T) {
	home := t.TempDir()
	h := geminiInspectorHomes(home)
	settings := filepath.Join(h.Antigravity, "settings.json")
	saved := filepath.Join(home, ".gemini", "config", "config.json")
	inv, _ := Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if s := sourceAt(t, inv, settings); s.Status != "missing" || s.Agent != "gemini" {
		t.Fatalf("missing settings = %+v", s)
	}
	fixture(t, settings, "{\n // a comment\n \"permissions\": {}\n}")
	fixture(t, saved, `{"plugins": {}}`)
	inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect("global")
	if s := sourceAt(t, inv, settings); s.Status != "unsupported" || len(s.Rules) != 0 || s.Text == "" {
		t.Fatalf("unparsable settings = %+v", s)
	}
	s := sourceAt(t, inv, saved)
	if s.Agent != "gemini" || s.Status != "unsupported" || len(s.Rules) != 0 || s.Text != `{"plugins": {}}` || !strings.Contains(s.Message, "agy") {
		t.Fatalf("saved approvals = %+v", s)
	}
	// Gemini's sources are global: a project inspection shows the same files.
	project := t.TempDir()
	inv, _ = Inspector{Homes: h, Managed: []Source{}}.Inspect(project)
	if s := sourceAt(t, inv, settings); s.Scope != "global" {
		t.Fatalf("project scope = %+v", s)
	}
	// No Gemini home: no Gemini sources, never relative paths.
	inv, _ = Inspector{Homes: agent.Homes{Home: home, Claude: h.Claude, Codex: h.Codex, Copilot: h.Copilot}, Managed: []Source{}}.Inspect("global")
	for _, s := range inv.Sources {
		if s.Agent == "gemini" {
			t.Fatalf("listed %+v without a Gemini home", s)
		}
	}
}

// The editor writes only formats it models; agy's rules are edited in agy.
func TestEditorRefusesGemini(t *testing.T) {
	home := t.TempDir()
	h := geminiInspectorHomes(home)
	e := &Editor{Inspector: Inspector{Homes: h, Managed: []Source{}}, Data: t.TempDir()}
	_, err := e.Open("global", "gemini", "")
	if err == nil || !strings.Contains(err.Error(), "agy") {
		t.Fatalf("Open = %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.Antigravity, "settings.json")); !os.IsNotExist(err) {
		t.Fatal("the editor created agy's settings")
	}
}
