package userconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditorConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("[editor]\ncommand = 'code --wait --goto {file}:{line}'\nserver = '/tmp/test-nvim.sock'\n[brain]\nvault = '/tmp/test-vault'\n"), 0600)
	c := Load(path)
	if c.Error != "" || c.Editor.Command != "code --wait --goto {file}:{line}" || c.Editor.Server != "/tmp/test-nvim.sock" || c.Brain.Vault != "/tmp/test-vault" {
		t.Fatalf("%+v", c)
	}
}
