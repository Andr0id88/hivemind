package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/onesource"
)

func fixture(t *testing.T) *Library {
	t.Helper()
	d := t.TempDir()
	h := agent.Homes{Home: d, Claude: filepath.Join(d, ".claude"), Codex: filepath.Join(d, ".codex"), Copilot: filepath.Join(d, ".copilot")}
	v := filepath.Join(d, "memory")
	for _, p := range []string{h.Claude, h.Codex, h.Copilot, v} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	data := filepath.Join(d, "data")
	return &Library{Homes: h, Sources: filepath.Join(d, "config", "instructions"), Data: data, Vault: func() (string, error) { return v, nil }, Engine: &onesource.Engine{State: filepath.Join(data, "instructions-state.json")}}
}

func write(t *testing.T, p, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditorRejectsStaleAndUnknownFiles(t *testing.T) {
	l := fixture(t)
	p := filepath.Join(l.Homes.Claude, "CLAUDE.md")
	write(t, p, "original\n")
	d, err := l.Open("global", p)
	if err != nil {
		t.Fatal(err)
	}
	write(t, p, "agent changed this\n")
	if _, err = l.Save("global", d, "stale edit"); err == nil {
		t.Fatal("lost an external edit")
	}
	if read(t, p) != "agent changed this\n" {
		t.Fatal("changed disk on stale save")
	}
	if _, err = l.Open("global", filepath.Join(l.Homes.Home, "secret.md")); err == nil {
		t.Fatal("opened arbitrary path")
	}
	d, _ = l.Open("global", p)
	if _, err = l.Save("global", d, "reviewed edit\n"); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(filepath.Join(l.Data, "instructions-backups", "*"))
	if len(backups) != 1 || read(t, backups[0]) != "agent changed this\n" {
		t.Fatal("missing previous version")
	}
}

func TestSyncOnlyManagedUnchangedTargets(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	write(t, sc.Source, "first\n")
	for _, target := range sc.Targets[:2] {
		p, err := l.Engine.Preview(sc, target.Path)
		if err != nil {
			t.Fatal(err)
		}
		if err = l.Engine.Write(sc, p); err != nil {
			t.Fatal(err)
		}
	}
	write(t, sc.Targets[2].Path, "private copilot rules\n")
	if err := l.SetSync("global", true); err != nil {
		t.Fatal(err)
	}
	write(t, sc.Targets[1].Path, "agent edit\n")
	write(t, sc.Source, "second\n")
	s := l.Tick("test")
	if s.Updated != 1 || len(s.Errors) != 0 {
		t.Fatalf("%+v", s)
	}
	if !strings.HasSuffix(read(t, sc.Targets[0].Path), "second\n") {
		t.Fatal("managed file not updated")
	}
	if read(t, sc.Targets[1].Path) != "agent edit\n" || read(t, sc.Targets[2].Path) != "private copilot rules\n" {
		t.Fatal("overwrote unmanaged or drifted file")
	}
	if l.Engine.Status(sc).Targets[1].State != onesource.Conflict {
		t.Fatal("conflict not reported")
	}
	if err := l.SetSync("global", false); err != nil {
		t.Fatal(err)
	}
	write(t, sc.Source, "third\n")
	if l.Tick("test").Updated != 0 {
		t.Fatal("paused scope updated")
	}
	// The setting is durable across a new process/library instance.
	other := *l
	other.Engine = &onesource.Engine{State: l.Engine.State}
	status, err := other.SyncStatus()
	if err != nil || len(status.Scopes) != 0 {
		t.Fatalf("%+v %v", status, err)
	}
}

func TestShareSkillKeepsResourcesAndRejectsDuplicates(t *testing.T) {
	l := fixture(t)
	dir := filepath.Join(l.Homes.Claude, "skills", "review")
	p := filepath.Join(dir, "SKILL.md")
	write(t, p, "---\nname: review\ndescription: Review code\n---\n")
	write(t, filepath.Join(dir, "references", "guide.md"), "supporting text")
	if _, err := l.ShareSkill("global", p); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(l.Homes.Home, ".agents", "skills", "review")
	if physical(linked) != physical(dir) {
		t.Fatal("not one shared directory")
	}
	if read(t, filepath.Join(linked, "references", "guide.md")) != "supporting text" {
		t.Fatal("resources not shared")
	}
	inv, err := l.List("global")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range inv.Entries {
		if e.Path == p && len(e.Agents) != 3 {
			t.Fatalf("not discovered by all agents: %+v", e)
		}
	}
	write(t, filepath.Join(l.Homes.Copilot, "skills", "review", "SKILL.md"), "different")
	if _, err := l.ShareSkill("global", p); err == nil {
		t.Fatal("ignored a conflicting copy")
	}
}

func TestProjectEscapesAndRetargetedLinks(t *testing.T) {
	l := fixture(t)
	repo := filepath.Join(l.Homes.Home, "repo")
	outside := filepath.Join(l.Homes.Home, "outside")
	write(t, filepath.Join(outside, "AGENTS.md"), "private")
	os.MkdirAll(repo, 0o755)
	os.Symlink(filepath.Join(outside, "AGENTS.md"), filepath.Join(repo, "AGENTS.md"))
	d, err := l.Open(repo, filepath.Join(repo, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Save(repo, d, "bad"); err == nil {
		t.Fatal("wrote outside repository")
	}
	os.Symlink(outside, filepath.Join(repo, ".agents"))
	if _, err = l.Create(repo, "skills", "escape", "bad"); err == nil {
		t.Fatal("created through linked parent outside repository")
	}
	if _, err = os.Stat(filepath.Join(outside, "skills", "escape", "SKILL.md")); err == nil {
		t.Fatal("escaped creation left a file")
	}
	p := filepath.Join(l.Homes.Claude, "CLAUDE.md")
	write(t, p, "old")
	d, _ = l.Open("global", p)
	os.Remove(p)
	os.Symlink(filepath.Join(outside, "AGENTS.md"), p)
	if _, err = l.Save("global", d, "bad"); err == nil {
		t.Fatal("followed retargeted editor path")
	}
}

func TestCreateAndCorruptSyncConfiguration(t *testing.T) {
	l := fixture(t)
	if _, err := l.Create("global", "memories", "../escape", "bad"); err == nil {
		t.Fatal("accepted traversal")
	}
	d, err := l.Create("global", "skills", "my-skill", "---\nname: my-skill\ndescription: test\n---\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Create("global", "skills", "my-skill", "replacement"); err == nil {
		t.Fatal("replaced skill")
	}
	if _, err = l.Open("global", d.Path); err != nil {
		t.Fatal(err)
	}
	write(t, l.configPath(), "broken json")
	if _, err = l.SyncStatus(); err == nil {
		t.Fatal("ignored broken sync config")
	}
	if len(l.Tick("test").Errors) == 0 {
		t.Fatal("worker silently ignored broken config")
	}
}

func TestMemoryCreationUpdatesIndexWithoutLosingNotes(t *testing.T) {
	l := fixture(t)
	vault, _ := l.Vault()
	write(t, filepath.Join(vault, "MEMORY.md"), "# Index\n\n- Existing reference\n")
	d, err := l.Create("global", "memories", "build-notes", "# Build notes\n")
	if err != nil {
		t.Fatal(err)
	}
	index := read(t, filepath.Join(vault, "MEMORY.md"))
	if !strings.Contains(index, "Existing reference") || !strings.Contains(index, "[build-notes](build-notes.md)") {
		t.Fatal(index)
	}
	if read(t, d.Path) != "# Build notes\n" {
		t.Fatal("note text changed")
	}
	if _, err := l.Create("global", "memories", "build-notes", "overwrite"); err == nil {
		t.Fatal("overwrote a note")
	}
}
