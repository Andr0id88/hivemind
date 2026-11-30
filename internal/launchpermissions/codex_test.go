package launchpermissions

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) Inspector {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "codex")
	dir := filepath.Join(root, "project")
	os.MkdirAll(home, 0700)
	os.MkdirAll(dir, 0700)
	os.Mkdir(filepath.Join(dir, ".git"), 0700)
	return Inspector{Codex: home, Dir: dir, System: filepath.Join(root, "system.toml"), Requirements: []string{filepath.Join(root, "requirements.toml")}}
}
func put(t *testing.T, p, s string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0700)
	if err := os.WriteFile(p, []byte(s), 0600); err != nil {
		t.Fatal(err)
	}
}
func field(t *testing.T, s Summary, key string) Field {
	t.Helper()
	for _, f := range s.Fields {
		if f.Key == key {
			return f
		}
	}
	t.Fatal("missing field", key)
	return Field{}
}
func TestConfiguredDefaultsReportsAutomaticAndTrustedProjectOverride(t *testing.T) {
	i := fixture(t)
	put(t, filepath.Join(i.Codex, "config.toml"), "approvals_reviewer='auto_review'\nsandbox_mode='workspace-write'\n[projects.'"+i.Dir+"']\ntrust_level='trusted'\n[sandbox_workspace_write]\nnetwork_access=false\n")
	s := i.Read("configured")
	if s.Error != "" {
		t.Fatal(s.Error)
	}
	if field(t, s, "reviewer").Value != "auto_review" {
		t.Fatal(s)
	}
	put(t, filepath.Join(i.Dir, ".codex", "config.toml"), "approvals_reviewer='user'\n[sandbox_workspace_write]\nnetwork_access=true\nwritable_roots=['/fixture/cache']\n")
	s = i.Read("configured")
	if field(t, s, "reviewer").Value != "user" || !strings.Contains(field(t, s, "reviewer").Source, "project") || field(t, s, "network").Value != "enabled" {
		t.Fatal(s)
	}
	s = i.Read("automatic")
	if field(t, s, "reviewer").Value != "auto_review" || field(t, s, "sandbox").Value != "workspace-write" || field(t, s, "reviewer").State != "requested" {
		t.Fatal(s)
	}
	if !strings.Contains(field(t, s, "writable").Value, "/fixture/cache") {
		t.Fatal("lost additional roots", s)
	}
}
func TestManagedRestrictionsAndUnknownAreHonest(t *testing.T) {
	i := fixture(t)
	put(t, i.Requirements[0], "allowed_approvals_reviewers=['user']\nallowed_sandbox_modes=['read-only']\n")
	for _, mode := range []string{"ask", "automatic"} {
		if s := i.Read(mode); s.Error == "" {
			t.Fatal("ignored managed restrictions", s)
		}
	}
	os.Remove(i.Requirements[0])
	put(t, filepath.Join(i.Dir, ".codex", "config.toml"), "approvals_reviewer='auto_review'")
	s := i.Read("configured")
	if len(s.Warnings) == 0 || field(t, s, "reviewer").Value == "auto_review" {
		t.Fatal("treated unverified project trust as active", s)
	}
	put(t, filepath.Join(i.Codex, "config.toml"), "default_permissions='custom'\n")
	if s = i.Read("ask"); s.Error == "" {
		t.Fatal("claimed profile effective sandbox known", s)
	}
	put(t, filepath.Join(i.Codex, "config.toml"), "bad = [")
	if s = i.Read("configured"); s.Error == "" {
		t.Fatal("read error treated as defaults")
	}
}
func TestCapabilitiesRequireDocumentedFlags(t *testing.T) {
	if c := Capabilities("codex-cli 0.166.0", "--approve-for-me --sandbox workspace-write --ask-for-approval on-request --config"); !c.Supported {
		t.Fatal(c)
	}
	for _, h := range []string{"", "--sandbox workspace-write --ask-for-approval on-request --config"} {
		if c := Capabilities("codex-cli 0.166.0", h); c.Supported {
			t.Fatal("unsupported help accepted")
		}
	}
}

func TestPermissionReadRejectsSpecialFilesAndInvalidSettings(t *testing.T) {
	i := fixture(t)
	path := filepath.Join(i.Codex, "config.toml")
	if err := unix.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if s := i.Read("ask"); s.Error == "" {
		t.Fatal("special config source treated as defaults")
	}
	os.Remove(path)
	for _, body := range []string{"approval_policy=12", "sandbox_workspace_write.exclude_slash_tmp='yes'", "approvals_reviewer='unknown'", "sandbox_mode='bypass'"} {
		put(t, path, body)
		if s := i.Read("configured"); s.Error == "" {
			t.Fatal("invalid setting accepted", body)
		}
	}
}

func TestRevisionDetectsProfileDetailsHiddenBySummary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("profile='work'\n[profiles.work]\napproval_policy='on-request'\n")
	i := Inspector{Codex: dir, Dir: t.TempDir()}
	before := i.Read("configured")
	write("profile='work'\n[profiles.work]\napproval_policy='never'\n")
	after := i.Read("configured")
	if before.Revision == "" || before.Revision == after.Revision {
		t.Fatal("profile drift missing from revision")
	}
}
