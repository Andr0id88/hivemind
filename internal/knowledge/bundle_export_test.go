package knowledge

import (
	"bytes"
	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableExportCanonicalOnlyAndVisibleOmissions(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	vault, _ := l.Vault()
	write(t, sc.Source, "Read `"+filepath.Join(vault, "MEMORY.md")+"`.\n")
	write(t, filepath.Join(l.Homes.Claude, "auth.json"), `{"token":"not-for-export"}`)
	write(t, filepath.Join(l.Homes.Claude, "CLAUDE.md"), "Native render not canonical")
	skill := filepath.Join(l.Homes.Home, ".agents", "skills", "check")
	write(t, filepath.Join(skill, "SKILL.md"), "---\nname: check\ndescription: Check the workspace\n---\nRead [guide](guide.md).")
	write(t, filepath.Join(skill, "guide.md"), "Guide text")
	write(t, filepath.Join(skill, "scripts", "check.sh"), "#!/bin/sh\necho okay\n")
	os.Chmod(filepath.Join(skill, "scripts", "check.sh"), 0700)
	os.Symlink("guide.md", filepath.Join(skill, "alias.md"))
	write(t, filepath.Join(skill, ".env"), "TOKEN=must-omit")
	write(t, filepath.Join(vault, "MEMORY.md"), "[Note](note.md)")
	write(t, filepath.Join(vault, "note.md"), "Ordinary note with runner.example.invalid")
	write(t, filepath.Join(vault, "secret-note.md"), "token=fixture-secret")
	write(t, filepath.Join(vault, "machine.md"), "Run `cd "+l.Homes.Home+" && make`")
	b, err := l.ExportBundle("global", BundleSelection{true, true, true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := knowledgebundle.Encode(b)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := knowledgebundle.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	all := []byte{}
	for _, f := range restored.Files {
		all = append(all, f.Data...)
	}
	for _, bad := range []string{"Native render", "not-for-export", "fixture-secret", l.Homes.Home} {
		if bytes.Contains(all, []byte(bad)) {
			t.Fatal("excluded or machine-specific content exported", bad)
		}
	}
	if !bytes.Contains(all, []byte("{{HIVEMIND_VAULT}}/MEMORY.md")) || !bytes.Contains(all, []byte("runner.example.invalid")) {
		t.Fatal("portable paths or local prose lost")
	}
	for _, want := range []string{"skills/check/.env", "vault/secret-note.md", "vault/machine.md"} {
		found := false
		for _, o := range b.Manifest.Omissions {
			if o.Path == want {
				found = true
			}
		}
		if !found {
			t.Fatal("omission not reported", want)
		}
	}
	if len(restored.Files) != 7 {
		t.Fatalf("shared alias roots duplicated or files lost: %d", len(restored.Files))
	}
}
func TestPortableExportAmbiguousSkillsAndSelectedScope(t *testing.T) {
	l := fixture(t)
	for _, root := range []string{l.Homes.Claude, l.Homes.Codex} {
		write(t, filepath.Join(root, "skills", "same", "SKILL.md"), "# Different copies")
	}
	if _, err := l.ExportBundle("global", BundleSelection{Skills: true}); err == nil || !strings.Contains(err.Error(), "multiple different skills") {
		t.Fatal(err)
	}
	project := filepath.Join(l.Homes.Home, "repo")
	os.MkdirAll(project, 0700)
	sc, _ := l.Scope(project)
	write(t, sc.Source, "Project at `"+project+"`.")
	b, err := l.ExportBundle(project, BundleSelection{Instructions: true})
	if err != nil {
		t.Fatal(err)
	}
	if b.Manifest.Scope != "project" || len(b.Files) != 1 || !strings.Contains(string(b.Files[0].Data), "{{HIVEMIND_PROJECT}}") {
		t.Fatal(b.Manifest)
	}
}
