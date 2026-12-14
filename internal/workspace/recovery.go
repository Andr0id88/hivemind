package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// RecoveryServerID includes the boot identity: tmux pane numbers, process IDs
// and even wall-clock start times can be reused after a machine reboot.
func (w *Workspace) RecoveryServerID() string {
	return w.recoveryServerID(w.ServerID())
}

// RecoveryPanes only returns live panes with a verified server identity.
func (w *Workspace) RecoveryPanes() ([]Pane, string, error) {
	panes, id, err := w.paneListing()
	if err != nil || len(panes) == 0 {
		return nil, "", err
	}
	server := w.recoveryServerID(id)
	if server == "" {
		return nil, "", fmt.Errorf("cannot verify the tmux server identity")
	}
	return panes, server, nil
}

var serverIdentity = regexp.MustCompile(`^[0-9]+:[0-9]+$`)

func (w *Workspace) recoveryServerID(id string) string {
	if !serverIdentity.MatchString(id) {
		return ""
	}
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	} // never guess that an old pane survived
	return strings.TrimSpace(string(boot)) + ":" + w.Socket + ":" + id
}

// RestorePane creates a new window or joins a window made by this recovery.
// It never respawns or replaces an existing pane. Even a CLI which exits at
// once leaves its pane, making failed launches visible and retries idempotent.
func (w *Workspace) RestorePane(p Place) (string, error) {
	if !w.Running() {
		p.Where = Where("session")
	}
	return w.RunID(p)
}

var layoutLeaf = regexp.MustCompile(`([0-9]+x[0-9]+,[0-9]+,[0-9]+),([0-9]+)([}\],]|$)`)

// RemapLayout replaces only leaf pane IDs and recomputes tmux's checksum.
// tmux 3.8 layouts are JSON objects whose leaves name their pane in "I".
func RemapLayout(layout string, ids map[string]string) (string, error) {
	if strings.HasPrefix(layout, "{") {
		return remapJSONLayout(layout, ids)
	}
	_, body, ok := strings.Cut(layout, ",")
	if !ok {
		return "", fmt.Errorf("invalid layout")
	}
	missing := false
	body = layoutLeaf.ReplaceAllStringFunc(body, func(leaf string) string {
		m := layoutLeaf.FindStringSubmatch(leaf)
		id, ok := ids["%"+m[2]]
		if !ok {
			missing = true
			return leaf
		}
		return m[1] + "," + strings.TrimPrefix(id, "%") + m[3]
	})
	if missing {
		return "", fmt.Errorf("layout still has unavailable panes")
	}
	var sum uint16
	for _, c := range []byte(body) {
		sum = (sum >> 1) | (sum << 15)
		sum += uint16(c)
	}
	return fmt.Sprintf("%04x,%s", sum, body), nil
}

var jsonLeaf = regexp.MustCompile(`"I":"(%[0-9]+)"`)

// remapJSONLayout swaps only the "I" pane IDs, leaving the rest of tmux's
// text untouched, and refuses a layout with a pane that was not recovered:
// tmux applies JSON layouts by pane position, so a partial window would put
// the wrong process in a cell.
func remapJSONLayout(layout string, ids map[string]string) (string, error) {
	var root struct {
		L json.RawMessage `json:"L"`
	}
	if err := json.Unmarshal([]byte(layout), &root); err != nil || len(root.L) == 0 || !jsonLeaf.MatchString(layout) {
		return "", fmt.Errorf("invalid layout")
	}
	missing := false
	out := jsonLeaf.ReplaceAllStringFunc(layout, func(leaf string) string {
		id, ok := ids[jsonLeaf.FindStringSubmatch(leaf)[1]]
		if !ok || !strings.HasPrefix(id, "%") {
			missing = true
			return leaf
		}
		return `"I":"` + id + `"`
	})
	if missing {
		return "", fmt.Errorf("layout still has unavailable panes")
	}
	return out, nil
}

func (w *Workspace) RestoreLayout(target, layout string, ids map[string]string) error {
	l, err := RemapLayout(layout, ids)
	if err != nil {
		return err
	}
	return w.run("select-layout", "-t", target, l)
}

func (w *Workspace) Tile(target string) error { return w.run("select-layout", "-t", target, "tiled") }

// RetryRestored can only restart a dead pane made by this recovery. Omitting
// -k lets tmux reject a race with a process that became live in the meantime.
func (w *Workspace) RetryRestored(id, marker, dir, command string) error {
	panes, err := w.Panes()
	if err != nil {
		return err
	}
	for _, p := range panes {
		if p.ID == id && p.Recovery == marker && p.Dead {
			return w.run("respawn-pane", "-t", id, "-c", Literal(dir), command)
		}
	}
	return fmt.Errorf("recovery pane is no longer exited; refresh before retrying")
}
