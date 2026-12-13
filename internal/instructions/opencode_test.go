package instructions

import (
	"path/filepath"
	"slices"
	"testing"
)

// opencode 2.5.0, observed in a sandbox on 2026-12-09: it loads AGENTS.md
// in the project and <config>/AGENTS.md globally. With AGENTS.md present it
// read neither CLAUDE.md, so it is not credited with CLAUDE.md.
func TestOpencodeReadsProjectAgentsMDOnly(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	h := geminiHomes(home)
	h.OpencodeConfig = filepath.Join(home, ".config", "opencode")
	write(t, filepath.Join(dir, "AGENTS.md"), "a\n")
	write(t, filepath.Join(dir, "CLAUDE.md"), "c\n")
	m := ProjectWithHomes(dir, h)
	if r := readers(m, "AGENTS.md"); !slices.Equal(r, []string{"claude", "codex", "copilot", "gemini", "opencode"}) {
		t.Errorf("AGENTS.md read by %v", r)
	}
	for _, c := range projectFiles {
		if c.rel != "AGENTS.md" && slices.Contains(c.readBy, "opencode") {
			t.Errorf("%s credited to opencode", c.rel)
		}
	}
	var reads []string
	for _, a := range m.Agents {
		if a.Agent == "opencode" {
			for _, f := range a.Reads {
				reads = append(reads, f.Name)
			}
		}
	}
	if !slices.Equal(reads, []string{"AGENTS.md"}) {
		t.Errorf("opencode reads %v", reads)
	}
}

func TestOpencodeGlobalAgentsMD(t *testing.T) {
	home := t.TempDir()
	h := geminiHomes(home)
	h.OpencodeConfig = filepath.Join(home, "xdg", "opencode")
	want := filepath.Join(h.OpencodeConfig, "AGENTS.md")
	write(t, want, "global\n")
	m := Global(h)
	var got []File
	for _, f := range m.Files {
		if slices.Contains(f.ReadBy, "opencode") {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Path != want || !slices.Equal(got[0].ReadBy, []string{"opencode"}) || got[0].Name != "~/.config/opencode/AGENTS.md" {
		t.Fatalf("opencode global files = %+v", got)
	}
	found := false
	for _, a := range m.Agents {
		if a.Agent == "opencode" {
			found = len(a.Reads) == 1 && a.Reads[0].Path == want
		}
	}
	if !found {
		t.Errorf("opencode does not read its global AGENTS.md: %+v", m.Agents)
	}
	dirs := GlobalDirs(h)
	if !InScope(want, dirs) {
		t.Errorf("%s rejected", want)
	}
	for _, p := range []string{filepath.Join(h.OpencodeConfig, "opencode.json"), filepath.Join(h.OpencodeConfig, "skills", "x", "SKILL.md")} {
		if InScope(p, dirs) {
			t.Errorf("%s accepted", p)
		}
	}
	// No opencode config folder: no file, never a relative path.
	h.OpencodeConfig = ""
	for _, f := range Global(h).Files {
		if slices.Contains(f.ReadBy, "opencode") {
			t.Errorf("listed %s without an opencode config folder", f.Path)
		}
	}
	if slices.Contains(GlobalDirs(h), "") {
		t.Error("an empty global dir")
	}
}
