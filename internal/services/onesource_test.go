package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/onesource"
)

func TestSourceServiceOnAScratchHome(t *testing.T) {
	d := t.TempDir()
	h := agent.Homes{Home: d, Claude: filepath.Join(d, ".claude"), Codex: filepath.Join(d, ".codex"), Copilot: filepath.Join(d, ".copilot")}
	for _, p := range []string{h.Claude, h.Codex, h.Copilot} {
		os.MkdirAll(p, 0o755)
	}
	t.Setenv("HOME", d)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("COPILOT_HOME", "")
	md := filepath.Join(h.Claude, "CLAUDE.md")
	os.WriteFile(md, []byte("- Be brief.\n"), 0o644)
	s := &SourceService{engine: &onesource.Engine{State: filepath.Join(d, "state.json")}, dir: filepath.Join(d, "cfg"), homes: func() agent.Homes { return h }}
	if _, err := s.PreviewImport("global", "/etc/passwd"); err == nil {
		t.Error("imported a file that is no instructions file")
	}
	other := filepath.Join(d, "proj")
	os.MkdirAll(other, 0o755)
	os.WriteFile(filepath.Join(other, "CLAUDE.md"), []byte("x"), 0o644)
	if _, err := s.PreviewImport("global", filepath.Join(other, "CLAUDE.md")); err == nil {
		t.Error("the global source made from a project's file")
	}
	ip, err := s.PreviewImport("global", md)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Import("global", ip); err != nil {
		t.Fatal(err)
	}
	p, err := s.Preview("global", filepath.Join(h.Codex, "AGENTS.md"))
	if err != nil || !strings.HasSuffix(p.Text, "- Be brief.\n") {
		t.Fatalf("preview %+v %v", p, err)
	}
	if err := s.Write("global", p); err != nil {
		t.Fatal(err)
	}
	st, _ := s.Status("global")
	for _, x := range st.Targets {
		if x.Name == "~/.codex/AGENTS.md" && x.State != onesource.InSync {
			t.Errorf("codex = %s", x.State)
		}
	}
	if _, err := s.Status("relative/dir"); err == nil {
		t.Error("a relative directory is no scope")
	}
	if _, err := s.Status(h.Codex); err == nil {
		t.Error("a repository scope at ~/.codex: its AGENTS.md is the global one")
	}
}
