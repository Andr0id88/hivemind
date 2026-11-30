package userconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRequiredCheckCommandUsesPersonalRepoOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	text := "# preserve this comment\n[checks]\n\"/fixture/repo\" = \"go test ./...\"\n[editor]\ncommand = \"nvim\"\n"
	os.WriteFile(path, []byte(text), 0600)
	c := Load(path)
	if got, err := c.CheckCommand("/fixture/repo"); err != nil || got != "go test ./..." {
		t.Fatalf("override %q %v", got, err)
	}
	if got, err := c.CheckCommand("/other"); err != nil || got != "make test" {
		t.Fatalf("default %q %v", got, err)
	}
	b, _ := os.ReadFile(path)
	if string(b) != text || c.Editor.Command != "nvim" {
		t.Fatal("other preferences or source changed")
	}
	os.WriteFile(path, []byte("[checks]\n\"/fixture/repo\" = \"   \"\n"), 0600)
	if _, err := Load(path).CheckCommand("/fixture/repo"); err == nil {
		t.Fatal("blank disables gate")
	}
	os.WriteFile(path, []byte("[checks]\ninvalid = 42\n"), 0600)
	if _, err := Load(path).CheckCommand("/fixture/repo"); err == nil || !strings.Contains(err.Error(), "configuration") {
		t.Fatal("invalid configuration fell back")
	}
}
