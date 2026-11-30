package editor

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPlanLiteralFileAndLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "odd ' $(echo nope).go")
	if err := os.WriteFile(path, []byte("code"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := Prepare(path, 27, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Argv, []string{"nvim", "+27", "--", path}) {
		t.Fatal(p.Argv)
	}
	if p.Path != path || p.Dir != dir {
		t.Fatalf("%+v", p)
	}
	if _, err := Prepare(path, -1, dir, ""); err == nil {
		t.Fatal("negative line accepted")
	}
	if _, err := Prepare("missing.go", 1, dir, ""); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := Prepare("relative.go", 1, "", ""); err == nil {
		t.Fatal("relative path without context accepted")
	}
}

func TestCustomEditorAndRemoteExpression(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a'b.go")
	os.WriteFile(path, []byte("x"), 0600)
	p, err := Prepare(path, 3, dir, "code --wait --goto {file}:{line}")
	if err != nil {
		t.Fatal(err)
	}
	if p.Nvim || p.Argv[0] != "/bin/sh" {
		t.Fatal(p)
	}
	p, _ = Prepare(path, 3, dir, "")
	if got := p.RemoteArgs("/private/socket"); !reflect.DeepEqual(got, []string{"--server", "/private/socket", "--remote-expr", "execute('edit +3 ' . fnameescape('" + dir + "/a''b.go'))"}) {
		t.Fatal(got)
	}
}
