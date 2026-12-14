package tap

import (
	"bytes"
	"encoding/json"
	"github.com/Andr0id88/hivemind/internal/version"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent/claude"
)

const statusJSON = `{"session_id":"s","cwd":"/home/u/secret-project","model":{"id":"claude-opus-5-5","display_name":"Opus"},
"rate_limits":{"five_hour":{"used_percentage":62,"resets_at":1790787480},"seven_day":{"used_percentage":41,"resets_at":1791010800}}}`

var now = time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)

func lines(t *testing.T, path string) []claude.TapLine {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []claude.TapLine
	for _, l := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var tl claude.TapLine
		if err := json.Unmarshal(l, &tl); err != nil {
			t.Fatalf("bad tap line %s: %v", l, err)
		}
		out = append(out, tl)
	}
	return out
}

func TestIngestKeepsOnlyRateLimits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-quota.jsonl")
	Ingest(strings.NewReader(statusJSON), path, now)
	raw, _ := os.ReadFile(path)
	if bytes.Contains(raw, []byte("secret-project")) || bytes.Contains(raw, []byte("session_id")) {
		t.Errorf("tap wrote more than rate limits: %s", raw)
	}
	ls := lines(t, path)
	if len(ls) != 1 || ls[0].Model != "claude-opus-5-5" || len(ls[0].RateLimits) != 2 {
		t.Errorf("lines = %+v", ls)
	}
}

func TestIngestSkipsRepeats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-quota.jsonl")
	Ingest(strings.NewReader(statusJSON), path, now)
	Ingest(strings.NewReader(statusJSON), path, now.Add(10*time.Second))
	if n := len(lines(t, path)); n != 1 {
		t.Errorf("%d lines after an identical refresh, want 1", n)
	}
	Ingest(strings.NewReader(statusJSON), path, now.Add(2*time.Minute))
	if n := len(lines(t, path)); n != 2 {
		t.Errorf("%d lines after a minute, want 2 (a heartbeat keeps the forecast fed)", n)
	}
	changed := strings.Replace(statusJSON, `"used_percentage":62`, `"used_percentage":63`, 1)
	Ingest(strings.NewReader(changed), path, now.Add(2*time.Minute+time.Second))
	if n := len(lines(t, path)); n != 3 {
		t.Errorf("%d lines after a change, want 3", n)
	}
}

func TestIngestIgnoresJunk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-quota.jsonl")
	Ingest(strings.NewReader("not json"), path, now)
	Ingest(strings.NewReader(`{"model":{"id":"x"}}`), path, now) // API-key session: no limits
	if _, err := os.Stat(path); err == nil {
		t.Error("tap file written for input without rate limits")
	}
}

func TestTrimKeepsRecentLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-quota.jsonl")
	old := strings.Replace(statusJSON, "62", "10", 1)
	Ingest(strings.NewReader(old), path, now.Add(-10*24*time.Hour))
	Ingest(strings.NewReader(statusJSON), path, now)
	trim(path, 0, now) // limit 0 forces a trim
	ls := lines(t, path)
	if len(ls) != 1 || !ls[0].At.Equal(now) {
		t.Errorf("after trim: %+v; want only the recent line", ls)
	}
}

const settings = `{
  "model": "opus",
  "statusLine": {
    "type": "command",
    "command": "~/.claude/scripts/context-bar.sh"
  },
  "hooks": {"Stop": []},
  "zzz": 1
}
`

func TestEnableDisableRoundTrip(t *testing.T) {
	dir := t.TempDir()
	sp, state := filepath.Join(dir, "settings.json"), filepath.Join(dir, "tap-state.json")
	os.WriteFile(sp, []byte(settings), 0o600)

	if err := Enable(sp, state, "/opt/bin/hive"); err != nil {
		t.Fatal(err)
	}
	st, err := Status(sp, state)
	if err != nil || !st.Enabled || st.Original != "~/.claude/scripts/context-bar.sh" {
		t.Fatalf("status after enable: %+v, %v", st, err)
	}
	cmd := readCommand(t, sp)
	if !strings.Contains(cmd, "'"+ShimPath(state)+"'") || strings.Contains(cmd, "/opt/bin/hive") || !strings.HasSuffix(cmd, "| ~/.claude/scripts/context-bar.sh") {
		t.Errorf("chained command = %q", cmd)
	}
	after, _ := os.ReadFile(sp)
	if i, j := bytes.Index(after, []byte(`"model"`)), bytes.Index(after, []byte(`"zzz"`)); i < 0 || j < i {
		t.Errorf("key order not kept:\n%s", after)
	}
	if err := Enable(sp, state, "/opt/bin/hive"); err != nil {
		t.Fatalf("second enable: %v", err)
	}
	if err := Disable(sp, state); err != nil {
		t.Fatal(err)
	}
	if got := readCommand(t, sp); got != "~/.claude/scripts/context-bar.sh" {
		t.Errorf("after disable: %q", got)
	}
	if st, _ := Status(sp, state); st.Enabled {
		t.Error("still enabled after disable")
	}
}

func TestEnableRefusesChangedCommand(t *testing.T) {
	dir := t.TempDir()
	sp, state := filepath.Join(dir, "settings.json"), filepath.Join(dir, "tap-state.json")
	os.WriteFile(sp, []byte(settings), 0o600)
	if err := Enable(sp, state, "/opt/bin/hive"); err != nil {
		t.Fatal(err)
	}
	// The user edits their statusline while the tap is on.
	os.WriteFile(sp, []byte(strings.Replace(settings, "context-bar.sh", "other.sh", 1)), 0o600)
	if err := Disable(sp, state); err == nil {
		t.Error("disable overwrote a statusline command the tap did not write")
	}
}

func readCommand(t *testing.T, path string) string {
	t.Helper()
	var s struct {
		StatusLine struct {
			Command string `json:"command"`
		} `json:"statusLine"`
	}
	data, _ := os.ReadFile(path)
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatalf("settings no longer JSON: %v\n%s", err, data)
	}
	return s.StatusLine.Command
}

func TestEnableRecordsBinaryAndVersion(t *testing.T) {
	dir := t.TempDir()
	sp, state := filepath.Join(dir, "settings.json"), filepath.Join(dir, "tap-state.json")
	os.WriteFile(sp, []byte(settings), 0o600)
	before := time.Now().Add(-time.Second)
	if err := Enable(sp, state, "/opt/bin/hive"); err != nil {
		t.Fatal(err)
	}
	st, err := Status(sp, state)
	if err != nil {
		t.Fatal(err)
	}
	if st.Hive != "/opt/bin/hive" || st.Version != version.Version || st.EnabledAt.Before(before) {
		t.Fatalf("state does not record the enabling binary: %+v", st)
	}
}

// Drift is the health check for a statusline that keeps running the hive
// binary that enabled the tap after Hivemind moved on: it says so only when
// the recorded binary is a different file, at an older version, and was not
// rebuilt since the tap was enabled.
func TestDriftFlagsOldBinary(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "repo-hive")
	os.WriteFile(old, []byte("#!/bin/sh\n"), 0o700)
	os.Chtimes(old, time.Now().Add(-48*time.Hour), time.Now().Add(-48*time.Hour))
	running := filepath.Join(dir, "installed-hive")
	os.WriteFile(running, []byte("#!/bin/sh\n"), 0o700)
	st := State{Enabled: true, Hive: old, Version: "v0.12.0", EnabledAt: time.Now().Add(-24 * time.Hour)}

	got := Drift(st, running, "v0.15.1")
	if !strings.Contains(got, "v0.12.0") || !strings.Contains(got, old) || !strings.Contains(got, "v0.15.1") {
		t.Errorf("old binary not reported: %q", got)
	}
	if got := Drift(st, old, "v0.15.1"); got != "" {
		t.Errorf("the running binary itself is never stale: %q", got)
	}
	if got := Drift(State{Enabled: true, Hive: old, Version: "v0.15.1", EnabledAt: st.EnabledAt}, running, "v0.15.1"); got != "" {
		t.Errorf("same version is not drift: %q", got)
	}
	rebuilt := st
	os.Chtimes(old, time.Now(), time.Now())
	if got := Drift(rebuilt, running, "v0.15.1"); got != "" {
		t.Errorf("a binary rebuilt after enabling may be current; nothing to report: %q", got)
	}
	gone := State{Enabled: true, Hive: filepath.Join(dir, "missing"), Version: "v0.12.0", EnabledAt: st.EnabledAt}
	if got := Drift(gone, running, "v0.15.1"); !strings.Contains(got, "no longer exists") {
		t.Errorf("missing binary not reported: %q", got)
	}
	if got := Drift(State{Enabled: true}, running, "v0.15.1"); got != "" {
		t.Errorf("a state without a recorded binary has nothing to compare: %q", got)
	}
	if got := Drift(State{}, running, "v0.15.1"); got != "" {
		t.Errorf("disabled tap is not drift: %q", got)
	}
}

// The statusline calls a stable shim, never a specific hive binary: an
// update or a rebuild then cannot leave it running old code.
func TestShimPrefersHiveOnPathAndFallsBack(t *testing.T) {
	dir := t.TempDir()
	sp, state := filepath.Join(dir, "settings.json"), filepath.Join(dir, "tap-state.json")
	os.WriteFile(sp, []byte(settings), 0o600)
	log := filepath.Join(dir, "ran")
	fake := func(path, name string) {
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, []byte("#!/bin/sh\necho \""+name+" $*\" >> '"+log+"'\ncat >/dev/null\n"), 0o700)
	}
	enabling := filepath.Join(dir, "repo", "bin", "hive")
	fake(enabling, "enabling")
	if err := Enable(sp, state, enabling); err != nil {
		t.Fatal(err)
	}
	shim := ShimPath(state)
	if info, err := os.Stat(shim); err != nil || info.Mode()&0o100 == 0 {
		t.Fatalf("shim missing or not executable: %v", err)
	}
	run := func(path string) string {
		os.Remove(log)
		cmd := exec.Command("/bin/sh", shim, "ingest", "claude")
		cmd.Env = []string{"PATH=" + path}
		cmd.Stdin = strings.NewReader(`{"session_id":"s"}`)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("shim failed: %v %s", err, out)
		}
		b, _ := os.ReadFile(log)
		return strings.TrimSpace(string(b))
	}
	installed := filepath.Join(dir, "local", "bin")
	fake(filepath.Join(installed, "hive"), "installed")
	if got := run(installed + ":/usr/bin:/bin"); got != "installed ingest claude" {
		t.Errorf("hive on PATH not preferred: %q", got)
	}
	if got := run("/usr/bin:/bin"); got != "enabling ingest claude" {
		t.Errorf("no fallback to the enabling binary: %q", got)
	}
	if st, _ := Status(sp, state); st.Shim != shim || st.Hive != enabling {
		t.Errorf("state does not record shim and fallback: %+v", st)
	}
	if err := Disable(sp, state); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shim); !os.IsNotExist(err) {
		t.Errorf("disable left the shim behind: %v", err)
	}
}

// A tap enabled before the shim existed upgrades in place on enable, keeping
// the original statusline command it restores on disable.
func TestEnableUpgradesTapWithoutShim(t *testing.T) {
	dir := t.TempDir()
	sp, state := filepath.Join(dir, "settings.json"), filepath.Join(dir, "tap-state.json")
	old := Command("/old/repo/bin/hive", "~/.claude/scripts/context-bar.sh")
	os.WriteFile(sp, []byte(`{"statusLine":{"type":"command","command":`+strconv.Quote(old)+`}}`), 0o600)
	b, _ := json.Marshal(State{Enabled: true, Original: "~/.claude/scripts/context-bar.sh", Command: old})
	os.WriteFile(state, b, 0o600)

	if err := Enable(sp, state, "/new/bin/hive"); err != nil {
		t.Fatal(err)
	}
	cmd := readCommand(t, sp)
	if strings.Contains(cmd, "/old/repo/bin/hive") || !strings.Contains(cmd, ShimPath(state)) {
		t.Fatalf("old tap not upgraded: %q", cmd)
	}
	if err := Disable(sp, state); err != nil {
		t.Fatal(err)
	}
	if got := readCommand(t, sp); got != "~/.claude/scripts/context-bar.sh" {
		t.Errorf("original not kept through the upgrade: %q", got)
	}
}

func TestDriftIsQuietBehindTheShim(t *testing.T) {
	st := State{Enabled: true, Hive: "/gone/hive", Version: "v0.1.0", Shim: "/data/tap-ingest"}
	if got := Drift(st, "/usr/bin/hive", "v0.15.2"); got != "" {
		t.Errorf("a shim resolves hive at run time; nothing is pinned: %q", got)
	}
}

func TestTapUpdatesLinkedSettingsInPlace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	state := filepath.Join(dir, "tap-state.json")
	target := filepath.Join(dir, "dotfiles.json")
	if err := os.WriteFile(target, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Base(target), path); err != nil {
		t.Fatal(err)
	}
	if err := Enable(path, state, "/opt/bin/hive"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readCommand(t, target), ShimPath(state)) {
		t.Fatal("linked settings did not receive the tap")
	}
	if err := Disable(path, state); err != nil {
		t.Fatal(err)
	}
	if link, err := os.Readlink(path); err != nil || link != filepath.Base(target) {
		t.Fatalf("settings link changed: %q, %v", link, err)
	}
	if info, err := os.Stat(target); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("settings permissions changed: %v, %v", info, err)
	}
	if got := readCommand(t, target); got != "~/.claude/scripts/context-bar.sh" {
		t.Fatalf("original command not restored: %q", got)
	}
}
