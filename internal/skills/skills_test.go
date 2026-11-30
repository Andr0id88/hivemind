package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func mk(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	os.WriteFile(path, []byte(body), 0o644)
}

func roots(t *testing.T) Roots {
	d := t.TempDir()
	r := Roots{
		"claude":  []string{filepath.Join(d, "claude")},
		"codex":   []string{filepath.Join(d, "codex")},
		"copilot": []string{filepath.Join(d, "copilot"), filepath.Join(d, "agents")},
	}
	mk(t, filepath.Join(d, "claude", "cluster-debug", "SKILL.md"), "---\nname: cluster-debug\ndescription: Troubleshoot the cluster\n---\nbody\n")
	mk(t, filepath.Join(d, "claude", "cluster-debug", "references", "gotchas.md"), "notes\n")
	mk(t, filepath.Join(d, "codex", ".system", "imagegen", "SKILL.md"), "---\nname: imagegen\ndescription: Images\n---\n")
	mk(t, filepath.Join(d, "agents", "shared", "SKILL.md"), "---\nname: shared\ndescription: In ~/.agents\n---\n")
	mk(t, filepath.Join(d, "claude", "notaskill", "README.md"), "no SKILL.md here\n")
	return r
}

func TestRead(t *testing.T) {
	r := roots(t)
	ss := Read(r)
	by := map[string]map[string]Skill{}
	for _, s := range ss {
		if by[s.Name] == nil {
			by[s.Name] = map[string]Skill{}
		}
		by[s.Name][s.Agent] = s
	}
	if k, ok := by["cluster-debug"]["claude"]; !ok || k.Description != "Troubleshoot the cluster" || k.Files != 2 {
		t.Errorf("cluster-debug = %+v", by["cluster-debug"])
	}
	if im, ok := by["imagegen"]["codex"]; !ok || !im.System {
		t.Errorf("imagegen = %+v; want a system skill", by["imagegen"])
	}
	if _, ok := by["shared"]["copilot"]; !ok {
		t.Error("skill in the second root not found")
	}
	if _, ok := by["notaskill"]; ok {
		t.Error("directory without SKILL.md listed")
	}
}

func TestCopy(t *testing.T) {
	r := roots(t)
	var src Skill
	for _, s := range Read(r) {
		if s.Name == "cluster-debug" {
			src = s
		}
	}
	dst, err := Copy(r, src, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "references", "gotchas.md")); err != nil || string(b) != "notes\n" {
		t.Errorf("nested file not copied: %q %v", b, err)
	}
	if _, err := Copy(r, src, "codex"); err == nil {
		t.Error("second copy over an existing skill succeeded")
	}
}

func TestCopySkipsSymlinksAndSystem(t *testing.T) {
	r := roots(t)
	secret := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(secret, []byte("do not copy"), 0o600)
	os.Symlink(secret, filepath.Join(r["claude"][0], "cluster-debug", "link"))
	var src, sys Skill
	for _, s := range Read(r) {
		switch s.Name {
		case "cluster-debug":
			src = s
		case "imagegen":
			sys = s
		}
	}
	dst, err := Copy(r, src, "copilot")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(dst, "link")); err == nil {
		t.Error("a symlink was copied")
	}
	if _, err := Copy(r, sys, "claude"); err == nil {
		t.Error("copied an agent's built-in system skill")
	}
}

func TestNameMustBeADirectoryName(t *testing.T) {
	r := roots(t)
	if _, err := Copy(r, Skill{Agent: "claude", Name: "../escape", Dir: r["claude"][0]}, "codex"); err == nil {
		t.Error("a name with a path in it was accepted")
	}
}

func TestSymlinkedSkillDirIsListed(t *testing.T) {
	r := roots(t)
	real := filepath.Join(t.TempDir(), "dotfiles-skill")
	mk(t, filepath.Join(real, "SKILL.md"), "---\nname: linked\ndescription: from dotfiles\n---\n")
	os.Symlink(real, filepath.Join(r["claude"][0], "linked"))
	for _, s := range Read(r) {
		if s.Name == "linked" && s.Agent == "claude" {
			return
		}
	}
	t.Error("a skill directory reached through a symlink was not listed")
}

func TestCopyRefusesToShadowABuiltIn(t *testing.T) {
	r := roots(t)
	mk(t, filepath.Join(r["claude"][0], "imagegen", "SKILL.md"), "---\nname: imagegen\ndescription: mine\n---\n")
	var src Skill
	for _, s := range Read(r) {
		if s.Name == "imagegen" && s.Agent == "claude" {
			src = s
		}
	}
	if _, err := Copy(r, src, "codex"); err == nil {
		t.Error("copy shadowed Codex's built-in imagegen")
	}
}

func TestFoldedDescription(t *testing.T) {
	p := filepath.Join(t.TempDir(), "SKILL.md")
	mk(t, p, "---\nname: x\ndescription: >-\n  Does one thing\n  and another.\nlicense: MIT\n---\nbody\n")
	if got := frontMatter(p)["description"]; got != "Does one thing and another." {
		t.Errorf("description = %q", got)
	}
}

func TestCopyFromASymlinkedSkill(t *testing.T) {
	r := roots(t)
	real := filepath.Join(t.TempDir(), "dotfiles-skill")
	mk(t, filepath.Join(real, "SKILL.md"), "---\nname: linked\ndescription: d\n---\n")
	os.Symlink(real, filepath.Join(r["claude"][0], "linked"))
	var src Skill
	for _, s := range Read(r) {
		if s.Name == "linked" {
			src = s
		}
	}
	dst, err := Copy(r, src, "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dst, "SKILL.md")); err != nil {
		t.Errorf("copy of a symlinked skill is empty: %v", err)
	}
}
