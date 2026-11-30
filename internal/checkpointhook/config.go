package checkpointhook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/approvals"
)

// ConfigurationRevision refuses known settings that suppress session hooks. It
// is an inventory of readable local layers, not proof of remote/admin policy or
// a hook installed in a running provider. Only real capture receipts show that.
func ConfigurationRevision(dir string, repos ...string) (string, error) {
	h := agent.ConfigHomes()
	managed := []string{}
	for _, s := range approvals.ManagedSources() {
		if s.Agent == "claude" {
			managed = append(managed, s.Path)
		}
	}
	return configurationRevision(dir, h.Claude, managed, repos...)
}
func configurationRevision(dir, home string, managed []string, repos ...string) (string, error) {
	if !filepath.IsAbs(dir) || !filepath.IsAbs(home) {
		return "", errors.New("checkpoint configuration paths must be absolute")
	}
	paths := []string{filepath.Join(home, "settings.json")}
	for _, repo := range repos {
		if !filepath.IsAbs(repo) {
			return "", errors.New("main checkout settings path must be absolute")
		}
		paths = append(paths, filepath.Join(repo, ".claude", "settings.json"), filepath.Join(repo, ".claude", "settings.local.json"))
	}
	// A CLI can receive either the logical worktree path or its physical cwd.
	// Inspect both ancestor chains so a symlink cannot skip a disabling policy.
	physical, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("cannot resolve task directory for hook settings: %w", err)
	}
	roots := []string{filepath.Clean(dir)}
	if physical != roots[0] {
		roots = append(roots, physical)
	}
	for _, root := range roots {
		depth := 0
		for current := root; ; current = filepath.Dir(current) {
			paths = append(paths, filepath.Join(current, ".claude", "settings.json"), filepath.Join(current, ".claude", "settings.local.json"))
			if filepath.Dir(current) == current {
				break
			}
			depth++
			if depth > 50 {
				return "", errors.New("too many ancestor settings layers")
			}
		}
	}
	for _, p := range managed {
		paths = append(paths, p)
		// Managed drop-ins are combined with the main managed settings file.
		drop := strings.TrimSuffix(p, ".json") + ".d"
		entries, err := os.ReadDir(drop)
		if err != nil && !os.IsNotExist(err) {
			return "", fmt.Errorf("cannot inspect managed hook settings: %w", err)
		}
		if len(entries) > 100 {
			return "", errors.New("too many managed settings files")
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".json") {
				paths = append(paths, filepath.Join(drop, e.Name()))
			}
		}
	}
	sort.Strings(paths)
	hash := sha256.New()
	last := ""
	for _, p := range paths {
		if p == last {
			continue
		}
		last = p
		fmt.Fprintf(hash, "%s\x00", p)
		fd, err := unix.Open(p, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
		if os.IsNotExist(err) {
			hash.Write([]byte("missing\x00"))
			continue
		}
		if err != nil {
			return "", fmt.Errorf("cannot inspect hook settings %s: %w", p, err)
		}
		f := os.NewFile(uintptr(fd), p)
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			f.Close()
			return "", fmt.Errorf("hook settings are not a readable regular file: %s", p)
		}
		b, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
		f.Close()
		if err != nil {
			return "", err
		}
		if len(b) > 1<<20 {
			return "", errors.New("hook settings exceed 1 MiB")
		}
		var settings map[string]json.RawMessage
		if err = json.Unmarshal(b, &settings); err != nil || settings == nil {
			return "", fmt.Errorf("cannot parse hook settings: %s", p)
		}
		for _, key := range []string{"disableAllHooks", "allowManagedHooksOnly"} {
			if raw, ok := settings[key]; ok {
				var enabled bool
				if err = json.Unmarshal(raw, &enabled); err != nil {
					return "", fmt.Errorf("invalid %s setting in %s", key, p)
				}
				if enabled {
					return "", fmt.Errorf("%s in %s prevents session checkpoint hooks; existing policy was not changed", key, p)
				}
			}
		}
		if raw, ok := settings["strictPluginOnlyCustomization"]; ok {
			var all bool
			if err = json.Unmarshal(raw, &all); err == nil {
				if all {
					return "", fmt.Errorf("strictPluginOnlyCustomization in %s prevents session checkpoint hooks; existing policy was not changed", p)
				}
			} else {
				var categories []string
				if err = json.Unmarshal(raw, &categories); err != nil {
					return "", fmt.Errorf("invalid strictPluginOnlyCustomization in %s", p)
				}
				for _, category := range categories {
					if category == "hooks" {
						return "", fmt.Errorf("strictPluginOnlyCustomization hooks in %s prevents session checkpoint hooks; existing policy was not changed", p)
					}
				}
			}
		}
		resolved, err := filepath.EvalSymlinks(p)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(hash, "%s\x00", resolved)
		hash.Write(b)
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
