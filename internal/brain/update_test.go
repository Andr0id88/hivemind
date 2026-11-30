package brain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreviewAndWriteUpdate(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "n.md")
	orig := "---\nname: n\ndescription: d\n---\nold body\n"
	os.WriteFile(p, []byte(orig), 0o644)
	v, _ := Open(dir)
	base := Hash(v.Note("n.md").Text())
	plan, err := v.PreviewUpdate("n.md", "new body\n", base)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Stale || !strings.HasPrefix(plan.Text, "---\nname: n\ndescription: d\n---\n") || !strings.Contains(plan.Diff, "+new body") {
		t.Fatalf("%+v", plan)
	}
	if err := v.WriteUpdate(plan); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != plan.Text {
		t.Fatalf("wrote %q", b)
	}
}

func TestUpdateKeepsBlankLineAndHashesLikeNote(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "n.md"), []byte("---\nname: n\n---\n\nold body\n"), 0o644)
	v, _ := Open(dir)
	plan, err := v.PreviewUpdate("n.md", "new body\n", Hash(v.Note("n.md").Text()))
	if err != nil || plan.Stale || plan.Text != "---\nname: n\n---\n\nnew body\n" {
		t.Fatalf("a note with a blank line after its frontmatter is not stale and keeps it: %+v %v", plan, err)
	}
}

func TestUpdateStaleAndRaced(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "n.md")
	os.WriteFile(p, []byte("---\nname: n\n---\nmine, edited in Obsidian\n"), 0o644)
	v, _ := Open(dir)
	plan, err := v.PreviewUpdate("n.md", "theirs\n", Hash("the body when proposed\n"))
	if err != nil || !plan.Stale || !strings.Contains(plan.Diff, "-mine, edited in Obsidian") {
		t.Fatalf("a changed note is marked stale and diffed against what is there now: %+v %v", plan, err)
	}
	os.WriteFile(p, []byte("---\nname: n\n---\nedited again\n"), 0o644)
	if err := v.WriteUpdate(plan); err == nil {
		t.Fatal("a note changed since the preview must not be written")
	}
	if b, _ := os.ReadFile(p); string(b) != "---\nname: n\n---\nedited again\n" {
		t.Fatalf("the refused write left %q", b)
	}
	if es, _ := filepath.Glob(filepath.Join(dir, ".hivemind-*")); len(es) != 0 {
		t.Fatalf("temp files left: %v", es)
	}
}

func TestUpdateRefusesFrontmatterItCannotRead(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "crlf.md"), []byte("---\r\nname: n\r\n---\r\nbody\r\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bom.md"), []byte("\ufeff---\nname: n\n---\nbody\n"), 0o644)
	v, _ := Open(dir)
	for _, n := range []string{"crlf.md", "bom.md"} {
		if _, err := v.PreviewUpdate(n, "new\n", ""); err == nil || !strings.Contains(err.Error(), "cannot read") {
			t.Fatalf("%s: %v", n, err)
		}
	}
}

func TestUpdateRefusesOutsideAndNew(t *testing.T) {
	v, _ := Open(t.TempDir())
	if _, err := v.PreviewUpdate("../x.md", "b", ""); err == nil {
		t.Fatal("outside the vault")
	}
	if _, err := v.PreviewUpdate("missing.md", "b", ""); err == nil {
		t.Fatal("an update needs the note to be there")
	}
}
