package userconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMissingFileIsEmpty(t *testing.T) {
	c := Load(filepath.Join(t.TempDir(), "config.toml"))
	if c.Error != "" || len(c.Keys) != 0 {
		t.Errorf("missing file: %+v", c)
	}
}

func TestKeysAsStringOrList(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte(`# my keys
[keys]
"go.sessions" = "g p"
"palette.open" = ["ctrl+p", "ctrl+k"]
"help.show" = ""
`), 0o600)
	c := Load(path)
	if c.Error != "" {
		t.Fatal(c.Error)
	}
	want := map[string][]string{"go.sessions": {"g p"}, "palette.open": {"ctrl+p", "ctrl+k"}, "help.show": {}}
	if !reflect.DeepEqual(c.Keys, want) {
		t.Errorf("keys = %#v, want %#v", c.Keys, want)
	}
}

func TestBrokenFileSaysWhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("[keys\n"), 0o600)
	c := Load(path)
	if c.Error == "" || c.Path != path {
		t.Errorf("broken file: %+v", c)
	}
	os.WriteFile(path, []byte("[keys]\n\"go.sessions\" = 3\n"), 0o600)
	if c := Load(path); c.Error == "" {
		t.Error("a number as a key binding was accepted")
	}
}

func TestUnquotedDottedIDs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("[keys]\ngo.sessions = \"g p\"\nhelp.show = [\"F1\"]\n"), 0o600)
	c := Load(path)
	if c.Error != "" {
		t.Fatal(c.Error)
	}
	want := map[string][]string{"go.sessions": {"g p"}, "help.show": {"F1"}}
	if !reflect.DeepEqual(c.Keys, want) {
		t.Errorf("keys = %#v, want %#v", c.Keys, want)
	}
}

// [terminal] and [notify] are settings now (internal/settings), checked one
// value at a time there: a wrong one must not cost the key bindings.
func TestSettingsTablesDoNotStopTheKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(path, []byte("[keys]\n\"go.sessions\" = \"g p\"\n[terminal]\nfont_size = \"big\"\n[notify]\nwaiting = \"yes\"\n"), 0o600)
	c := Load(path)
	if c.Error != "" || len(c.Keys["go.sessions"]) != 1 {
		t.Errorf("error %q, keys %v", c.Error, c.Keys)
	}
}

func TestCommandsRisky(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.toml")
	os.WriteFile(p, []byte("[commands]\nrisky = ['\\bterraform\\s+destroy\\b', 'oc delete']\n"), 0o644)
	if c := Load(p); c.Error != "" || len(c.Commands.Risky) != 2 {
		t.Errorf("= %+v", c)
	}
	os.WriteFile(p, []byte("[commands]\nrisky = ['(']\n"), 0o644)
	if c := Load(p); !strings.Contains(c.Error, "commands.risky") {
		t.Errorf("a broken pattern: %q", c.Error)
	}
}
