package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
)

// One resolver answers where the memory vault is: the brain.vault setting
// (Settings or config.toml's [brain] vault), ~ expanded, and empty or unset
// meaning ~/claude-memory.
func TestVaultFolderResolvesTheBrainVaultSetting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	config := filepath.Join(home, "config.toml")
	st := settings.New(prefs.Open(filepath.Join(home, "prefs.json")), config)

	if got, err := vaultFolder(st); err != nil || got != filepath.Join(home, "claude-memory") {
		t.Fatalf("default: %q, %v; want ~/claude-memory", got, err)
	}
	if err := st.Set("brain.vault", "~/notes"); err != nil {
		t.Fatal(err)
	}
	if got, err := vaultFolder(st); err != nil || got != filepath.Join(home, "notes") {
		t.Fatalf("Settings ~/notes: %q, %v", got, err)
	}
	if err := st.Set("brain.vault", ""); err != nil {
		t.Fatal(err)
	}
	if got, err := vaultFolder(st); err != nil || got != filepath.Join(home, "claude-memory") {
		t.Fatalf("empty: %q, %v; want ~/claude-memory", got, err)
	}
	if err := os.WriteFile(config, []byte("[brain]\nvault = '~/from-toml'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := vaultFolder(st); err != nil || got != filepath.Join(home, "from-toml") {
		t.Fatalf("config.toml: %q, %v", got, err)
	}
	if err := os.WriteFile(config, []byte("[brain]\nvault = 'relative/notes'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := vaultFolder(st); err == nil || !strings.Contains(err.Error(), "absolute") {
		t.Fatalf("relative vault: %v; want an error asking for an absolute path", err)
	}
	if err := os.WriteFile(config, []byte("[broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := vaultFolder(st); err == nil {
		t.Fatal("an unreadable config.toml silently chose the default vault")
	}
}

// The brain and Knowledge read the vault from the setting, so a vault
// chosen in Settings is the one they open.
func TestBrainAndKnowledgeUseTheVaultSetting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	vault := filepath.Join(home, "notes")
	st := settings.New(prefs.Open(filepath.Join(home, "prefs.json")), filepath.Join(home, "cfg", "hivemind", "config.toml"))
	if err := st.Set("brain.vault", "~/notes"); err != nil {
		t.Fatal(err)
	}
	b := &BrainService{st: st}
	if _, err := b.open(); err == nil || !strings.Contains(err.Error(), vault) {
		t.Fatalf("missing vault: %v; want it to name %s", err, vault)
	}
	if err := os.MkdirAll(vault, 0o700); err != nil {
		t.Fatal(err)
	}
	if v, err := b.open(); err != nil || v.Root != vault {
		t.Fatalf("open: %+v, %v; want %s", v, err, vault)
	}
	k := &KnowledgeService{settings: st}
	if got, err := k.vault(); err != nil || got != vault {
		t.Fatalf("knowledge vault: %q, %v; want %s", got, err, vault)
	}
}
