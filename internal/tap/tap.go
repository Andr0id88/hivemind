// Package tap records Claude Code's plan limits from the statusline.
//
// Claude Code passes the statusline command a JSON object on stdin that
// includes rate_limits. With the tap enabled, the statusline command is
//
//	input=$(cat); (printf '%s' "$input" | 'hive' ingest claude >/dev/null 2>&1 &); printf '%s' "$input" | <original>
//
// so the original command still gets exactly what it got before, and a
// missing, slow or failing hive changes nothing the user sees.
//
// Ingest keeps only rate_limits, the model id and the time. The rest of the
// statusline input -- working directory, session, transcript path -- never
// reaches the quota file. The separate bounded context cache stores a hashed
// session identity and current context counts for the running-session gauge.
package tap

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/version"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent/claude"
	"github.com/Andr0id88/hivemind/internal/contextwindow"
)

const (
	// Heartbeat is how often an unchanged reading is recorded anyway, so the
	// forecast has points to fit while usage is flat.
	Heartbeat = time.Minute
	// MaxSize triggers a trim to the last Keep of history.
	MaxSize = 5 << 20
	Keep    = 7 * 24 * time.Hour
)

// Ingest reads one statusline payload and appends it to path. It never
// returns an error: it runs inside the user's statusline, where failing loudly
// would be worse than losing one reading.
func Ingest(r io.Reader, path string, now time.Time) {
	data, err := io.ReadAll(io.LimitReader(r, 1<<20))
	if err != nil {
		return
	}
	contextwindow.RecordStatusline(data, path, now)
	var in struct {
		Model struct {
			ID string `json:"id"`
		} `json:"model"`
		RateLimits map[string]json.RawMessage `json:"rate_limits"`
	}
	if json.Unmarshal(data, &in) != nil || len(in.RateLimits) == 0 {
		return
	}
	line, err := json.Marshal(claude.TapLine{At: now.UTC(), Model: in.Model.ID, RateLimits: in.RateLimits})
	if err != nil {
		return
	}
	if last, ok := lastLine(path); ok && sameLimits(last, in.RateLimits) && now.Sub(last.At) < Heartbeat {
		return
	}
	if os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	f.Write(append(line, '\n'))
	st, _ := f.Stat()
	f.Close()
	if st != nil && st.Size() > MaxSize {
		trim(path, MaxSize, now)
	}
}

func sameLimits(last claude.TapLine, cur map[string]json.RawMessage) bool {
	a, _ := json.Marshal(last.RateLimits)
	b, _ := json.Marshal(cur)
	return bytes.Equal(a, b)
}

// lastLine reads the final line of the tap file without reading all of it.
func lastLine(path string) (claude.TapLine, bool) {
	f, err := os.Open(path)
	if err != nil {
		return claude.TapLine{}, false
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.Size() == 0 {
		return claude.TapLine{}, false
	}
	n := min(st.Size(), 16<<10)
	buf := make([]byte, n)
	if _, err := f.ReadAt(buf, st.Size()-n); err != nil && !errors.Is(err, io.EOF) {
		return claude.TapLine{}, false
	}
	buf = bytes.TrimRight(buf, "\n")
	if i := bytes.LastIndexByte(buf, '\n'); i >= 0 {
		buf = buf[i+1:]
	}
	var l claude.TapLine
	return l, json.Unmarshal(buf, &l) == nil
}

// trim rewrites the file with only the last Keep of lines, if it is larger
// than limit. The rewrite goes through a temporary file and a rename, so a
// reader never sees half a file.
func trim(path string, limit int64, now time.Time) {
	st, err := os.Stat(path)
	if err != nil || st.Size() <= limit {
		return
	}
	in, err := os.Open(path)
	if err != nil {
		return
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tap-*")
	if err != nil {
		return
	}
	defer os.Remove(tmp.Name())
	cutoff := now.Add(-Keep)
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	w := bufio.NewWriter(tmp)
	for sc.Scan() {
		var l claude.TapLine
		if json.Unmarshal(sc.Bytes(), &l) == nil && l.At.After(cutoff) {
			w.Write(sc.Bytes())
			w.WriteByte('\n')
		}
	}
	if w.Flush() != nil || tmp.Close() != nil {
		return
	}
	os.Rename(tmp.Name(), path)
}

// State is what Hivemind remembers about the tap, beside the tap file.
type State struct {
	Enabled   bool      `json:"enabled"`
	Original  string    `json:"original"`            // the statusline command before the tap
	Command   string    `json:"command"`             // the command the tap wrote
	Hive      string    `json:"hive,omitempty"`      // the binary that enabled it; the shim's fallback
	Shim      string    `json:"shim,omitempty"`      // the script the statusline runs
	Version   string    `json:"version,omitempty"`   // the Hivemind version that enabled it
	EnabledAt time.Time `json:"enabledAt,omitempty"` // when; a binary rebuilt after this may be current
}

// Drift says when the statusline still runs the binary that enabled the tap
// while Hivemind has moved on: a different file than the one running now, at
// another version, and not rebuilt since the tap was enabled. Empty when
// there is nothing to say, including when the binary was not recorded.
func Drift(st State, running, runningVersion string) string {
	// Behind the shim nothing is pinned: it finds hive when it runs.
	if !st.Enabled || st.Hive == "" || st.Shim != "" {
		return ""
	}
	info, err := os.Stat(st.Hive)
	if err != nil {
		return fmt.Sprintf("The statusline runs %s, which no longer exists.", st.Hive)
	}
	if cur, err := os.Stat(running); err == nil && os.SameFile(info, cur) {
		return ""
	}
	if st.Version == runningVersion || st.Version == "" {
		return ""
	}
	if !st.EnabledAt.IsZero() && info.ModTime().After(st.EnabledAt) {
		return "" // rebuilt since; its version is not known without running it
	}
	return fmt.Sprintf("The tap was enabled by hive %s at %s; this is %s. If that binary was not updated, the statusline records with old code.", st.Version, st.Hive, runningVersion)
}

// Command builds the chained statusline command.
func Command(hive, original string) string {
	tapPart := fmt.Sprintf(`(printf '%%s' "$input" | %s ingest claude >/dev/null 2>&1 &)`, shell.QuoteAll(hive))
	if strings.TrimSpace(original) == "" {
		return fmt.Sprintf(`input=$(cat); printf '%%s' "$input" | %s ingest claude >/dev/null 2>&1`, shell.QuoteAll(hive))
	}
	return `input=$(cat); ` + tapPart + `; printf '%s' "$input" | ` + original
}

// Status reports whether the tap is in the statusline now.
func Status(settingsPath, statePath string) (State, error) {
	var st State
	if data, err := os.ReadFile(statePath); err == nil {
		json.Unmarshal(data, &st)
	}
	cur, _, err := readSettings(settingsPath)
	if err != nil {
		return st, err
	}
	st.Enabled = st.Command != "" && commandOf(cur) == st.Command
	return st, nil
}

// ShimPath is where the statusline's stable entry point lives, beside the
// tap state.
func ShimPath(statePath string) string { return filepath.Join(filepath.Dir(statePath), "tap-ingest") }

// writeShim writes the script the statusline runs. It uses the hive on PATH
// when it runs, so an update or a rebuild takes effect without re-enabling;
// the binary that enabled the tap is only the fallback.
func writeShim(path, fallback string) error {
	script := "#!/bin/sh\n" +
		"# Written by hive tap enable; hive tap disable removes it. The Claude statusline\n" +
		"# runs this, so it uses the hive installed now, else the one that enabled the tap.\n" +
		"if command -v hive >/dev/null 2>&1; then exec hive \"$@\"; fi\n" +
		"exec " + shell.QuoteAll(fallback) + " \"$@\"\n"
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := atomicWrite(path, []byte(script)); err != nil {
		return err
	}
	return os.Chmod(path, 0o700)
}

// Enable chains the tap in front of the current statusline command. Run
// again, it refreshes the shim, and moves a tap from before the shim onto it.
func Enable(settingsPath, statePath, hive string) error {
	st, err := Status(settingsPath, statePath)
	if err != nil {
		return err
	}
	shim := ShimPath(statePath)
	if err := writeShim(shim, hive); err != nil {
		return err
	}
	if st.Enabled && st.Shim != "" {
		st.Hive, st.Version, st.EnabledAt = hive, version.Version, time.Now().UTC()
		return writeJSON(statePath, st)
	}
	obj, order, err := readSettings(settingsPath)
	if err != nil {
		return err
	}
	original := commandOf(obj)
	if st.Enabled {
		original = st.Original // the tap from before the shim wraps it
	}
	cmd := Command(shim, original)
	if err := setCommand(obj, &order, cmd); err != nil {
		return err
	}
	st = State{Enabled: true, Original: original, Command: cmd, Hive: hive, Shim: shim, Version: version.Version, EnabledAt: time.Now().UTC()}
	if err := writeJSON(statePath, st); err != nil {
		return err
	}
	return writeSettings(settingsPath, obj, order)
}

// Disable puts the original command back, but only if the statusline still
// holds the command the tap wrote: a command the user has changed since is
// theirs, and is not overwritten.
func Disable(settingsPath, statePath string) error {
	st, err := Status(settingsPath, statePath)
	if err != nil {
		return err
	}
	if !st.Enabled {
		if st.Command == "" {
			return nil // never enabled
		}
		return errors.New("the statusline command has changed since the tap was enabled; edit settings.json by hand")
	}
	obj, order, err := readSettings(settingsPath)
	if err != nil {
		return err
	}
	if st.Original == "" {
		delete(obj, "statusLine")
		order = without(order, "statusLine")
	} else if err := setCommand(obj, &order, st.Original); err != nil {
		return err
	}
	if err := writeSettings(settingsPath, obj, order); err != nil {
		return err
	}
	if st.Shim != "" {
		if err := os.Remove(st.Shim); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return writeJSON(statePath, State{})
}

// readSettings decodes settings.json keeping the order of its top-level keys,
// so a rewrite changes one value and not the layout of the whole file.
func readSettings(path string) (map[string]json.RawMessage, []string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	obj := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &obj); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var order []string
	dec.Token() // {
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		order = append(order, t.(string))
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return nil, nil, err
		}
	}
	return obj, order, nil
}

func commandOf(obj map[string]json.RawMessage) string {
	var sl struct {
		Command string `json:"command"`
	}
	json.Unmarshal(obj["statusLine"], &sl)
	return sl.Command
}

func setCommand(obj map[string]json.RawMessage, order *[]string, cmd string) error {
	sl := map[string]any{}
	if raw, ok := obj["statusLine"]; ok {
		if err := json.Unmarshal(raw, &sl); err != nil {
			return fmt.Errorf("statusLine: %w", err)
		}
	} else {
		*order = append(*order, "statusLine")
	}
	sl["type"] = "command"
	sl["command"] = cmd
	raw, err := json.Marshal(sl)
	if err != nil {
		return err
	}
	obj["statusLine"] = raw
	return nil
}

func without(order []string, key string) []string {
	var out []string
	for _, k := range order {
		if k != key {
			out = append(out, k)
		}
	}
	return out
}

func writeSettings(path string, obj map[string]json.RawMessage, order []string) error {
	var buf bytes.Buffer
	buf.WriteString("{\n")
	for i, k := range order {
		key, _ := json.Marshal(k)
		var val bytes.Buffer
		if err := json.Indent(&val, obj[k], "  ", "  "); err != nil {
			return err
		}
		fmt.Fprintf(&buf, "  %s: %s", key, val.Bytes())
		if i < len(order)-1 {
			buf.WriteByte(',')
		}
		buf.WriteByte('\n')
	}
	buf.WriteString("}\n")
	return atomicWrite(path, buf.Bytes())
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return atomicWrite(path, append(data, '\n'))
}

func atomicWrite(path string, data []byte) error {
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".hivemind-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
