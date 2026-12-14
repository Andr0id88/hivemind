// Package claudehook records opt-in Claude notifications without message text.
package claudehook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"reflect"

	"github.com/Andr0id88/hivemind/internal/onesource"
	"github.com/Andr0id88/hivemind/internal/shell"
)

var events = []string{"Notification", "PostToolUse", "PostToolUseFailure", "UserPromptSubmit", "Stop", "SessionEnd"}

type State struct {
	Enabled  bool   `json:"enabled"`
	Command  string `json:"command"`
	Pending  string `json:"pending,omitempty"`
	Before   string `json:"before,omitempty"`
	After    string `json:"after,omitempty"`
	Settings string `json:"settings,omitempty"`
	Resolved string `json:"resolved,omitempty"`
}

func statePath(data string) string { return filepath.Join(data, "claude-hook-state.json") }
func loadState(data string) (State, error) {
	var st State
	b, err := os.ReadFile(statePath(data))
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	err = json.Unmarshal(b, &st)
	return st, err
}
func entry(event, command string) map[string]any {
	e := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": command, "timeout": float64(5)}}}
	if event == "Notification" {
		e["matcher"] = "^(permission_prompt|idle_prompt)$"
	}
	return e
}
func config(path string) (onesource.Document, map[string]any, map[string]any, error) {
	d, err := onesource.ReadDocument(path)
	if err != nil {
		return d, nil, nil, err
	}
	obj := map[string]any{}
	if d.Revision != "" {
		if err = json.Unmarshal([]byte(d.Text), &obj); err != nil {
			return d, nil, nil, err
		}
		if obj == nil {
			return d, nil, nil, errors.New("expected a JSON object in Claude settings")
		}
	}
	hooks := map[string]any{}
	if raw, ok := obj["hooks"]; ok {
		var good bool
		hooks, good = raw.(map[string]any)
		if !good {
			return d, nil, nil, errors.New("hooks must be a JSON object")
		}
	}
	for _, event := range events {
		if raw, ok := hooks[event]; ok {
			if _, ok = raw.([]any); !ok {
				return d, nil, nil, fmt.Errorf("%s hooks must be an array", event)
			}
		}
	}
	return d, obj, hooks, nil
}

// An aggregate count cannot distinguish one missing event and one duplicate.
func count(hooks map[string]any, command string) int {
	for _, event := range events {
		matches := 0
		list, _ := hooks[event].([]any)
		for _, e := range list {
			if reflect.DeepEqual(e, entry(event, command)) {
				matches++
			}
		}
		if matches != 1 {
			return -1
		}
	}
	return len(events)
}
func reconcile(st State, d onesource.Document) (State, error) {
	if st.Settings != "" && (st.Settings != d.Path || st.Resolved != d.Resolved) {
		return st, errors.New("the Claude settings path changed; review the interrupted hook operation before continuing")
	}
	if st.Pending == "" {
		return st, nil
	}
	if st.Pending != "enable" && st.Pending != "disable" {
		return st, errors.New("invalid pending hook operation")
	}
	switch d.Revision {
	case st.Before:
		st.Enabled = st.Pending == "disable"
	case st.After:
		st.Enabled = st.Pending == "enable"
	default:
		return st, errors.New("the Claude settings changed after an interrupted hook operation. Edited hooks were left untouched")
	}
	st.Pending = ""
	st.Before = ""
	st.After = ""
	return st, nil
}
func Status(settings, data string) (State, error) {
	st, err := loadState(data)
	if err != nil {
		return st, err
	}
	d, _, hooks, err := config(settings)
	if err != nil {
		return st, err
	}
	st, err = reconcile(st, d)
	if err != nil {
		st.Enabled = false
		return st, err
	}
	st.Enabled = st.Enabled && st.Command != "" && count(hooks, st.Command) == len(events)
	return st, nil
}

// Serialize the state journal and settings revision across installer processes.
func configLock(data string) (func(), error) {
	if err := os.MkdirAll(data, 0700); err != nil {
		return nil, err
	}
	fd, err := unix.Open(filepath.Join(data, "claude-hook-config.lock"), unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(fd, unix.LOCK_EX); err != nil {
		unix.Close(fd)
		return nil, err
	}
	return func() { unix.Flock(fd, unix.LOCK_UN); unix.Close(fd) }, nil
}
func saveState(data string, st State) error {
	if err := os.MkdirAll(data, 0700); err != nil {
		return err
	}
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return writeAtomic(statePath(data), b)
}
func saveConfig(data string, d onesource.Document, text string) error {
	if d.Revision == "" {
		// No previous document needs a backup. Create privately and exclusively,
		// while retaining the same revision/retarget checks as the editor.
		if err := os.MkdirAll(filepath.Dir(d.Path), 0700); err != nil {
			return err
		}
		current, err := onesource.ReadDocument(d.Path)
		if err != nil {
			return err
		}
		if current.Revision != "" || current.Resolved != d.Resolved {
			return errors.New("the Claude settings file appeared or its link changed. Review the current file and try again")
		}
		f, err := os.OpenFile(d.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		created, _ := f.Stat()
		if _, err = f.WriteString(text); err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			if current, e := os.Lstat(d.Path); e == nil && created != nil && os.SameFile(created, current) {
				os.Remove(d.Path)
			}
		}
		return err
	}
	engine := onesource.Engine{State: filepath.Join(data, "claude-hook-edits.json")}
	_, err := engine.SaveDocument(d, text)
	return err
}
func applyConfig(data string, d onesource.Document, obj map[string]any, active State, operation string) error {
	b, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	text := string(b) + "\n"
	sum := sha256.Sum256([]byte(text))
	pending := active
	pending.Pending = operation
	pending.Before = d.Revision
	pending.After = hex.EncodeToString(sum[:])
	pending.Settings = d.Path
	pending.Resolved = d.Resolved
	// Journal before touching settings. A retry reconciles only the exact before
	// or after revision and original resolved path, never a partially edited file.
	if err = saveState(data, pending); err != nil {
		return err
	}
	if err = saveConfig(data, d, text); err != nil {
		return fmt.Errorf("hook settings were not %sd: %w; fix the failure and retry", operation, err)
	}
	if operation == "disable" {
		return saveState(data, State{})
	}
	active.Enabled = true
	active.Pending = ""
	active.Before = ""
	active.After = ""
	active.Settings = d.Path
	active.Resolved = d.Resolved
	return saveState(data, active)
}
func Enable(settings, data, hive string) error {
	if !filepath.IsAbs(hive) || !filepath.IsAbs(data) {
		return errors.New("hook executable and data directory must be absolute")
	}
	unlock, err := configLock(data)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := loadState(data)
	if err != nil {
		return err
	}
	d, obj, hooks, err := config(settings)
	if err != nil {
		return err
	}
	st, err = reconcile(st, d)
	if err != nil {
		return err
	}
	if st.Enabled {
		if count(hooks, st.Command) == len(events) {
			return saveState(data, st)
		}
		return errors.New("the configured Hivemind hooks changed; review settings.json before enabling again")
	}
	command := shell.Join([]string{hive, "hook", "record", "--data", data})
	for _, event := range events {
		list, _ := hooks[event].([]any)
		hooks[event] = append(list, entry(event, command))
	}
	obj["hooks"] = hooks
	return applyConfig(data, d, obj, State{Enabled: true, Command: command}, "enable")
}
func Disable(settings, data string) error {
	unlock, err := configLock(data)
	if err != nil {
		return err
	}
	defer unlock()
	st, err := loadState(data)
	if err != nil {
		return err
	}
	d, obj, hooks, err := config(settings)
	if err != nil {
		return err
	}
	st, err = reconcile(st, d)
	if err != nil {
		return err
	}
	if !st.Enabled {
		return saveState(data, State{})
	}
	if count(hooks, st.Command) != len(events) {
		return errors.New("the configured Hivemind hooks changed; refusing to remove edited hooks")
	}
	for _, event := range events {
		list, _ := hooks[event].([]any)
		keep := []any{}
		for _, e := range list {
			if !reflect.DeepEqual(e, entry(event, st.Command)) {
				keep = append(keep, e)
			}
		}
		if len(keep) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = keep
		}
	}
	if len(hooks) == 0 {
		delete(obj, "hooks")
	} else {
		obj["hooks"] = hooks
	}
	return applyConfig(data, d, obj, st, "disable")
}
