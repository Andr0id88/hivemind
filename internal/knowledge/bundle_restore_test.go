package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
)

func encodedBundle(t *testing.T, scope string, files ...knowledgebundle.File) []byte {
	t.Helper()
	b, e := knowledgebundle.Build(scope, files, nil, true)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := knowledgebundle.Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func TestPortableRestoreDifferentHomeAndProjectWithCompleteBackups(t *testing.T) {
	old := fixture(t)
	oldProject := filepath.Join(old.Homes.Home, "old-layout", "project")
	os.MkdirAll(oldProject, 0700)
	oldScope, _ := old.Scope(oldProject)
	write(t, oldScope.Source, "Use `"+oldProject+"/src` and `"+old.Homes.Home+"/notes`.\n")
	write(t, filepath.Join(oldProject, ".agents", "skills", "check", "SKILL.md"), "# Check\n[Guide](guide.md)")
	write(t, filepath.Join(oldProject, ".agents", "skills", "check", "guide.md"), "Guide")
	os.Symlink("guide.md", filepath.Join(oldProject, ".agents", "skills", "check", "alias.md"))
	b, e := old.ExportBundle(oldProject, BundleSelection{Instructions: true, Skills: true})
	if e != nil {
		t.Fatal(e)
	}
	raw, e := knowledgebundle.Encode(b)
	if e != nil {
		t.Fatal(e)
	}
	fresh := fixture(t)
	project := filepath.Join(fresh.Homes.Home, "different", "checkout")
	os.MkdirAll(project, 0700)
	sc, _ := fresh.Scope(project)
	write(t, sc.Source, "Existing local source")
	p, e := fresh.PreviewBundleRestore(raw, BundleMapping{Scope: project})
	if e != nil {
		t.Fatal(e)
	}
	r, e := p.Apply()
	if e != nil {
		t.Fatal(e)
	}
	if !r.Complete || r.Applied != 4 {
		t.Fatal(r)
	}
	got, _ := os.ReadFile(sc.Source)
	if !strings.Contains(string(got), project+"/src") || strings.Contains(string(got), old.Homes.Home) {
		t.Fatal(string(got))
	}
	before, _ := os.ReadFile(filepath.Join(r.Journal, "before-0000"))
	if string(before) != "Existing local source" {
		t.Fatal("full backup missing", string(before))
	}
	target := filepath.Join(project, ".agents", "skills", "check", "alias.md")
	link, e := os.Readlink(target)
	if e != nil || link != "guide.md" {
		t.Fatal(link, e)
	}
	if _, e = fresh.PreviewBundleRestore(raw, BundleMapping{Scope: project}); e == nil || !strings.Contains(e.Error(), "symlink") {
		t.Fatal("same bundle must explicitly refuse an existing restored link", e)
	}
	if _, e = os.Stat(filepath.Join(project, "AGENTS.md")); !os.IsNotExist(e) {
		t.Fatal("native target was adopted")
	}
	for _, path := range []string{r.Journal, filepath.Join(r.Journal, "journal.json"), filepath.Join(r.Journal, "before-0000")} {
		st, e := os.Stat(path)
		if e != nil || st.Mode().Perm()&0077 != 0 {
			t.Fatal("unrestricted backup", path, e)
		}
	}
}
func TestPortableRestoreStaleAndRetargetedDestinationsWriteNothing(t *testing.T) {
	for _, kind := range []string{"content", "symlink", "adoption", "sync"} {
		t.Run(kind, func(t *testing.T) {
			l := fixture(t)
			sc, _ := l.Scope("global")
			write(t, sc.Source, "Before")
			raw := encodedBundle(t, "global", knowledgebundle.File{Path: "instructions/source.md", Data: []byte("New")})
			p, e := l.PreviewBundleRestore(raw, BundleMapping{Scope: "global"})
			if e != nil {
				t.Fatal(e)
			}
			switch kind {
			case "content":
				write(t, sc.Source, "Concurrent editor")
			case "symlink":
				os.Remove(sc.Source)
				write(t, filepath.Join(l.Homes.Home, "other.md"), "Other")
				os.Symlink(filepath.Join(l.Homes.Home, "other.md"), sc.Source)
			case "adoption":
				write(t, l.Engine.State, "{}")
			case "sync":
				write(t, l.configPath(), `{"scopes":["global"]}`)
			}
			r, e := p.Apply()
			if e == nil || r.Applied != 0 || r.Journal != "" {
				t.Fatal("stale restore wrote", r, e)
			}
			got, _ := os.ReadFile(sc.Source)
			if string(got) == "New" {
				t.Fatal("overwrote changed source")
			}
		})
	}
}
func TestPortableRestoreRejectsLinksSpecialFilesAndMissingMapping(t *testing.T) {
	l := fixture(t)
	raw := encodedBundle(t, "global", knowledgebundle.File{Path: "vault/MEMORY.md", Data: []byte("Memory")})
	if _, e := l.PreviewBundleRestore(raw, BundleMapping{Scope: "global"}); e == nil {
		t.Fatal("missing mapping accepted")
	}
	vault, _ := l.Vault()
	outside := filepath.Join(l.Homes.Home, "outside.md")
	write(t, outside, "Keep")
	os.MkdirAll(vault, 0700)
	os.Symlink(outside, filepath.Join(vault, "MEMORY.md"))
	if _, e := l.PreviewBundleRestore(raw, BundleMapping{Scope: "global", Vault: vault}); e == nil {
		t.Fatal("target symlink accepted")
	}
	raw = encodedBundle(t, "global", knowledgebundle.File{Path: "instructions/source.md", Data: []byte("{{HIVEMIND_PROJECT}}/src")})
	if _, e := l.PreviewBundleRestore(raw, BundleMapping{Scope: "global"}); e == nil {
		t.Fatal("unknown project token accepted")
	}
}
func TestPortableRestorePreservesOtherFilesAndFullLargeBinary(t *testing.T) {
	l := fixture(t)
	skill := filepath.Join(l.Homes.Home, ".agents", "skills", "check")
	write(t, filepath.Join(skill, "local.md"), "Keep local note")
	old := strings.Repeat("old data\x00", 20000)
	write(t, filepath.Join(skill, "asset.bin"), old)
	data := []byte(strings.Repeat("new data\x00", 20000))
	raw := encodedBundle(t, "global", knowledgebundle.File{Path: "skills/check/SKILL.md", Data: []byte("# Check")}, knowledgebundle.File{Path: "skills/check/asset.bin", Data: data}, knowledgebundle.File{Path: "skills/check/run.sh", Data: []byte("#!/bin/sh\necho fine"), Executable: true})
	p, e := l.PreviewBundleRestore(raw, BundleMapping{Scope: "global"})
	if e != nil {
		t.Fatal(e)
	}
	r, e := p.Apply()
	if e != nil {
		t.Fatal(e)
	}
	got, _ := os.ReadFile(filepath.Join(skill, "asset.bin"))
	if string(got) != string(data) {
		t.Fatal("truncated binary")
	}
	backup, _ := os.ReadFile(filepath.Join(r.Journal, "before-0001"))
	if string(backup) != old {
		t.Fatal("truncated backup")
	}
	kept, _ := os.ReadFile(filepath.Join(skill, "local.md"))
	if string(kept) != "Keep local note" {
		t.Fatal("removed unrelated file")
	}
	st, _ := os.Stat(filepath.Join(skill, "run.sh"))
	if st.Mode().Perm() != 0700 {
		t.Fatal("execute bit lost")
	}
}

func TestPortableRestorePartialFailureKeepsJournalAndAllOriginals(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	write(t, sc.Source, "Original source")
	vault, _ := l.Vault()
	write(t, filepath.Join(vault, "MEMORY.md"), "Original memory")
	raw := encodedBundle(t, "global", knowledgebundle.File{Path: "instructions/source.md", Data: []byte("Restored source")}, knowledgebundle.File{Path: "vault/MEMORY.md", Data: []byte("Restored memory")})
	p, e := l.PreviewBundleRestore(raw, BundleMapping{Scope: "global", Vault: vault})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Chmod(vault, 0500); e != nil {
		t.Fatal(e)
	}
	defer os.Chmod(vault, 0700)
	r, e := p.Apply()
	if e == nil || r.Complete || r.Applied != 1 || r.Journal == "" {
		t.Fatal("expected honest partial result", r, e)
	}
	oldSource, _ := os.ReadFile(filepath.Join(r.Journal, "before-0000"))
	oldMemory, _ := os.ReadFile(filepath.Join(r.Journal, "before-0001"))
	if string(oldSource) != "Original source" || string(oldMemory) != "Original memory" {
		t.Fatal("incomplete recovery copies")
	}
	journal, _ := os.ReadFile(filepath.Join(r.Journal, "journal.json"))
	if !strings.Contains(string(journal), `"applied": 1`) || !strings.Contains(string(journal), `"complete": false`) {
		t.Fatal("partial progress not durable", string(journal))
	}
	current, _ := os.ReadFile(filepath.Join(vault, "MEMORY.md"))
	if string(current) != "Original memory" {
		t.Fatal("failed file modified")
	}
	if p.View.Changes[0].Action != "replace" {
		t.Fatal("immutable preview mutated while journaling")
	}
}
