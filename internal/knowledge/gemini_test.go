package knowledge

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func geminiFixture(t *testing.T) *Library {
	t.Helper()
	l := fixture(t)
	l.Homes.Antigravity = filepath.Join(l.Homes.Home, ".gemini", "antigravity-cli")
	return l
}

func entryAt(inv Inventory, p string) (Entry, bool) {
	for _, e := range inv.Entries {
		if e.Path == p {
			return e, true
		}
	}
	return Entry{}, false
}

// Gemini's global rules and skills are in the library, and its rules file is
// edited with the same revision check and backup as the others.
func TestLibraryListsAndEditsGeminiFiles(t *testing.T) {
	l := geminiFixture(t)
	rules := filepath.Join(l.Homes.Home, ".gemini", "config", "GEMINI.md")
	skill := filepath.Join(l.Homes.Home, ".gemini", "config", "skills", "deploy", "SKILL.md")
	write(t, rules, "original\n")
	write(t, skill, "---\nname: deploy\ndescription: Ship it\n---\n")
	inv, err := l.List("global")
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := entryAt(inv, rules); !ok || e.Kind != "instructions" || !slices.Equal(e.Agents, []string{"gemini"}) || e.ReadOnly {
		t.Fatalf("rules entry = %+v %v", e, ok)
	}
	if e, ok := entryAt(inv, skill); !ok || e.Kind != "skills" || !slices.Equal(e.Agents, []string{"gemini"}) || e.ReadOnly {
		t.Fatalf("skill entry = %+v %v", e, ok)
	}
	d, err := l.Open("global", rules)
	if err != nil {
		t.Fatal(err)
	}
	write(t, rules, "agy changed this\n")
	if _, err := l.Save("global", d, "stale edit"); err == nil || read(t, rules) != "agy changed this\n" {
		t.Fatal("lost an external edit to Gemini's rules")
	}
	d, _ = l.Open("global", rules)
	if _, err := l.Save("global", d, "reviewed edit\n"); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(filepath.Join(l.Data, "instructions-backups", "*"))
	if len(backups) != 1 || read(t, backups[0]) != "agy changed this\n" {
		t.Fatal("no backup of Gemini's previous rules")
	}
	// Its other files are not in the library: they are not instructions.
	settings := filepath.Join(l.Homes.Antigravity, "settings.json")
	write(t, settings, "{}")
	if _, err := l.Open("global", settings); err == nil {
		t.Fatal("opened agy's settings")
	}
}

// In a project agy reads skills from .agents/skills.
func TestProjectSkillsInAgentsDirAreGeminis(t *testing.T) {
	l := geminiFixture(t)
	project := filepath.Join(l.Homes.Home, "repo")
	skill := filepath.Join(project, ".agents", "skills", "check", "SKILL.md")
	write(t, skill, "---\nname: check\n---\n")
	inv, err := l.List(project)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := entryAt(inv, skill); !ok || !slices.Contains(e.Agents, "gemini") {
		t.Fatalf("entry = %+v %v", e, ok)
	}
}

// Sharing a personal skill links it into Gemini's skills folder too, when
// agy's config folder exists; without it, nothing under ~/.gemini appears.
func TestShareSkillReachesGemini(t *testing.T) {
	l := geminiFixture(t)
	dir := filepath.Join(l.Homes.Claude, "skills", "review")
	p := filepath.Join(dir, "SKILL.md")
	write(t, p, "---\nname: review\ndescription: Review code\n---\n")
	if _, err := l.ShareSkill("global", p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(l.Homes.Home, ".gemini")); !os.IsNotExist(err) {
		t.Fatal("sharing created ~/.gemini for a user without agy")
	}

	l = geminiFixture(t)
	config := filepath.Join(l.Homes.Home, ".gemini", "config")
	os.MkdirAll(config, 0o755)
	dir = filepath.Join(l.Homes.Claude, "skills", "review")
	p = filepath.Join(dir, "SKILL.md")
	write(t, p, "---\nname: review\ndescription: Review code\n---\n")
	if _, err := l.ShareSkill("global", p); err != nil {
		t.Fatal(err)
	}
	linked := filepath.Join(config, "skills", "review")
	if physical(linked) != physical(dir) {
		t.Fatal("not linked into Gemini's skills folder")
	}
	inv, _ := l.List("global")
	if e, ok := entryAt(inv, p); !ok || len(e.Agents) != 4 {
		t.Fatalf("not discovered by all four agents: %+v", e)
	}
}
