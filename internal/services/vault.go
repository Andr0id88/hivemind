package services

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

// vaultFolder is where the memory vault is: the brain.vault setting
// (Settings, or config.toml's [brain] vault), with ~ expanded; empty means
// ~/claude-memory. It does not check that the folder exists. A nil store
// reads config.toml only. An unreadable config.toml is an error, never a
// silent fall back to the default.
func vaultFolder(st *settings.Store) (string, error) {
	if st == nil {
		st = settings.New(prefs.Open(""), userconfig.DefaultPath())
	}
	state := st.State()
	if cfg := userconfig.Load(state.Path); cfg.Error != "" {
		return "", errors.New(cfg.Path + ": " + cfg.Error)
	}
	home, _ := os.UserHomeDir()
	p, _ := state.Values["brain.vault"].Value.(string)
	p = strings.TrimSpace(p)
	switch {
	case p == "":
		p = filepath.Join(home, "claude-memory")
	case p == "~" || strings.HasPrefix(p, "~/"):
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	if !filepath.IsAbs(p) {
		return "", errors.New("the memory vault " + p + " must be an absolute path or start with ~/; change Memory vault in Settings → Knowledge")
	}
	return filepath.Clean(p), nil
}

// existingVault is vaultFolder, required to be a folder.
func existingVault(st *settings.Store) (string, error) {
	p, err := vaultFolder(st)
	if err != nil {
		return "", err
	}
	if fi, err := os.Stat(p); err != nil || !fi.IsDir() {
		return "", errors.New("no memory vault at " + p + "; create it in Knowledge, or choose another folder under Memory vault in Settings → Knowledge")
	}
	return p, nil
}
