package services

import (
	"encoding/json"
	"github.com/Andr0id88/hivemind/internal/tap"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
)

func healthFixture(t *testing.T) (*InstallHealthService, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(root, "claude"))
	t.Setenv("CODEX_HOME", filepath.Join(root, "codex"))
	t.Setenv("COPILOT_HOME", filepath.Join(root, "copilot"))
	p := overview.Paths{Data: root, Cache: filepath.Join(root, "cache.db"), Settings: filepath.Join(root, "claude", "settings.json"), TapState: filepath.Join(root, "tap-state.json")}
	hub, err := overview.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	config := filepath.Join(root, "config.toml")
	svc := NewInstallHealthService(hub, NewOverviewService(hub), &SettingsService{st: settings.New(prefs.Open(filepath.Join(root, "prefs.json")), config)})
	return svc, root
}

func healthItem(t *testing.T, r InstallHealth, id string) InstallHealthItem {
	t.Helper()
	for _, x := range r.Items {
		if x.ID == id {
			return x
		}
	}
	t.Fatalf("missing %s: %+v", id, r)
	return InstallHealthItem{}
}

func TestInstallHealthReadsOnlyAndDistinguishesMissingFromFailed(t *testing.T) {
	s, root := healthFixture(t)
	bin := filepath.Join(root, "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, "agent-executed")
	fake := "#!/bin/sh\ntouch '" + marker + "'\n"
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	vault := filepath.Join(root, "claude-memory")
	if err := os.MkdirAll(vault, 0755); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "config.toml")
	configBody := []byte("[ui]\nscale = 99\n")
	if err := os.WriteFile(config, configBody, 0600); err != nil {
		t.Fatal(err)
	}
	s.overview.report = &ingest.Report{Agents: []ingest.AgentReport{{ID: "claude", Files: 3, Read: 1, Skipped: 2}, {ID: "codex", Err: "permission denied"}, {ID: "copilot", Files: 0}}}
	s.overview.scanned = time.Now().Add(-2 * time.Minute)
	got := s.Get()
	if got.CheckedAt.IsZero() || !got.InitialSetup {
		t.Fatalf("missing report metadata: %+v", got)
	}
	if x := healthItem(t, got, "agent-claude"); x.Status != "ok" || x.Path != filepath.Join(bin, "claude") {
		t.Fatalf("binary lookup: %+v", x)
	}
	if x := healthItem(t, got, "files-claude"); x.Status != "warn" || !strings.Contains(x.Detail, "2 malformed") {
		t.Fatalf("malformed lines lost: %+v", x)
	}
	if x := healthItem(t, got, "files-codex"); x.Status != "error" || !strings.Contains(x.Detail, "permission denied") {
		t.Fatalf("read error treated as empty: %+v", x)
	}
	if x := healthItem(t, got, "agent-copilot"); x.Status != "missing" {
		t.Fatalf("missing binary: %+v", x)
	}
	if x := healthItem(t, got, "vault"); x.Status != "ok" || x.Path != vault {
		t.Fatalf("vault: %+v", x)
	}
	if x := healthItem(t, got, "config"); x.Status != "warn" || !strings.Contains(x.Detail, "ui.scale") {
		t.Fatalf("config problem: %+v", x)
	}
	if x := healthItem(t, got, "cache"); x.Status != "ok" || !strings.Contains(x.Detail, "Schema") {
		t.Fatalf("cache: %+v", x)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("health executed an agent", err)
	}
	if _, err := os.Stat(filepath.Join(root, "prefs.json")); !os.IsNotExist(err) {
		t.Fatal("health wrote preferences", err)
	}
	if b, err := os.ReadFile(config); err != nil || string(b) != string(configBody) {
		t.Fatal("health changed config", err)
	}
	if _, err := os.Stat(s.hub.Paths.Settings); !os.IsNotExist(err) {
		t.Fatal("health created Claude settings", err)
	}
}

func TestInstallHealthUnknownScanAndInvalidConfigRemainVisible(t *testing.T) {
	s, root := healthFixture(t)
	t.Setenv("PATH", root)
	got := s.Get()
	if x := healthItem(t, got, "files-claude"); x.Status != "unknown" {
		t.Fatalf("unrun scan became successful: %+v", x)
	}
	// The vault is optional: a missing one is "Not set up (optional)", not
	// a problem, and says how to create or choose one.
	if x := healthItem(t, got, "vault"); x.Status != "optional" || !strings.Contains(x.Action, "Knowledge") || x.Path != filepath.Join(root, "claude-memory") {
		t.Fatalf("missing vault guidance: %+v", x)
	}
	// A vault chosen in Settings is the one checked.
	if err := s.settings.st.Set("brain.vault", "~/notes"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if x := healthItem(t, s.Get(), "vault"); x.Status != "ok" || x.Path != filepath.Join(root, "notes") {
		t.Fatalf("vault from Settings: %+v", x)
	}
	if err := os.WriteFile(filepath.Join(root, "config.toml"), []byte("[broken"), 0600); err != nil {
		t.Fatal(err)
	}
	got = s.Get()
	if x := healthItem(t, got, "config"); x.Status != "error" {
		t.Fatalf("invalid config: %+v", x)
	}
	if x := healthItem(t, got, "vault"); x.Status != "unknown" {
		t.Fatalf("bad config silently chose default vault: %+v", x)
	}
	if err := os.Remove(s.hub.Paths.Cache); err != nil {
		t.Fatal(err)
	}
	if x := healthItem(t, s.Get(), "cache"); x.Status != "error" {
		t.Fatalf("missing cache file hidden: %+v", x)
	}
}

func TestInstallHealthReportsMalformedTapStateWithoutChangingIt(t *testing.T) {
	s, root := healthFixture(t)
	t.Setenv("PATH", root)
	damaged := []byte("{broken")
	if err := os.WriteFile(s.hub.Paths.TapState, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	row := healthItem(t, s.Get(), "tap")
	if row.Status != "error" || !strings.Contains(row.Detail, "tap state") || row.Action == "" {
		t.Fatalf("broken tap state hidden: %+v", row)
	}
	if got, err := os.ReadFile(s.hub.Paths.TapState); err != nil || string(got) != string(damaged) {
		t.Fatal("health changed broken tap state", err)
	}
}

func TestInstallHealthFlagsStaleTapBinary(t *testing.T) {
	s, root := healthFixture(t)
	t.Setenv("PATH", root)
	os.MkdirAll(filepath.Dir(s.hub.Paths.Settings), 0o700)
	os.WriteFile(s.hub.Paths.Settings, []byte(`{"statusLine":{"type":"command","command":"my-bar"}}`), 0o600)
	old := filepath.Join(root, "repo-hive")
	os.WriteFile(old, []byte("#!/bin/sh\n"), 0o700)
	os.Chtimes(old, time.Now().Add(-48*time.Hour), time.Now().Add(-48*time.Hour))
	if err := tap.Enable(s.hub.Paths.Settings, s.hub.Paths.TapState, old); err != nil {
		t.Fatal(err)
	}
	st, _ := tap.Status(s.hub.Paths.Settings, s.hub.Paths.TapState)
	// A tap enabled before the shim: it names the binary directly.
	st.Version, st.EnabledAt, st.Shim = "v0.12.0", time.Now().Add(-24*time.Hour), ""
	b, _ := json.Marshal(st)
	os.WriteFile(s.hub.Paths.TapState, b, 0o600)

	row := healthItem(t, s.Get(), "tap")
	if row.Status != "warn" || !strings.Contains(row.Detail, "v0.12.0") || !strings.Contains(row.Detail, old) || !strings.Contains(row.Action, "hive tap enable") {
		t.Fatalf("stale tap binary hidden: %+v", row)
	}
}

// Antigravity's executable is agy, not its id.
func TestInstallHealthLooksUpTheRegistryBinary(t *testing.T) {
	s, root := healthFixture(t)
	bin := filepath.Join(root, "bin")
	os.MkdirAll(bin, 0755)
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if x := healthItem(t, s.Get(), "agent-gemini"); x.Status != "ok" || x.Path != filepath.Join(bin, "agy") {
		t.Fatalf("agy not found: %+v", x)
	} else if x.Label != "Gemini (agy) executable" {
		t.Fatalf("label %q", x.Label)
	}
	t.Setenv("PATH", t.TempDir())
	if x := healthItem(t, s.Get(), "agent-gemini"); x.Status != "missing" || x.Detail != "Not found on the app's PATH (the program is agy)." {
		t.Fatalf("missing agy: %+v", x)
	}
	if x := healthItem(t, s.Get(), "agent-claude"); x.Label != "Claude Code executable" || x.Detail != "Not found on the app's PATH." {
		t.Fatalf("claude row changed: %+v", x)
	}
}

// Notifications that are on but cannot be shown (no notify-send) are a
// visible warning in Health, not silently dropped.
func TestInstallHealthReportsUndeliverableNotifications(t *testing.T) {
	s, _ := healthFixture(t)
	problem := ""
	s.notifyProblem = func() string { return problem }
	if x := healthItem(t, s.Get(), "notify"); x.Status != "ok" {
		t.Fatalf("deliverable notifications: %+v", x)
	}
	problem = "notifications are on, but notify-send is not installed"
	x := healthItem(t, s.Get(), "notify")
	if x.Status != "warn" || !strings.Contains(x.Detail, "notify-send") || !strings.Contains(x.Action, "Notifications") {
		t.Fatalf("undeliverable notifications: %+v", x)
	}
}
