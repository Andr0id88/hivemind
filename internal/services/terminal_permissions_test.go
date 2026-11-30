package services

import (
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/launchpermissions"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func permissionService(t *testing.T) *TerminalService {
	t.Helper()
	d := t.TempDir()
	return &TerminalService{settings: settings.New(prefs.Open(filepath.Join(d, "prefs.json")), filepath.Join(d, "config.toml")), permissionProbe: func() launchpermissions.Capability {
		return launchpermissions.Capability{Supported: true, Version: "fixture"}
	}, permissionInspect: func(dir, mode string) launchpermissions.Summary { return launchpermissions.Summary{Mode: mode} }}
}
func TestPermissionDefaultsAndExplicitOverridesForNewAndResume(t *testing.T) {
	s := permissionService(t)
	if err := s.settings.Set("defaults.codex_permissions", "automatic"); err != nil {
		t.Fatal(err)
	}
	for _, resume := range []string{"", "existing-session"} {
		for _, choice := range []string{"", "configured", "ask"} {
			r, err := s.spill(OpenRequest{Kind: "codex", Dir: t.TempDir(), Resume: resume, CodexPermission: choice})
			if err != nil {
				t.Fatal(err)
			}
			spec, err := launch.Terminal(r, "/bin/sh", r.Dir)
			if err != nil {
				t.Fatal(err)
			}
			command := strings.Join(spec.Argv, " ")
			if choice == "" && !strings.Contains(command, "--approve-for-me") {
				t.Fatal("saved default ignored", command)
			}
			if choice == "configured" && (strings.Contains(command, "--approve-for-me") || strings.Contains(command, "approvals_reviewer")) {
				t.Fatal("session override lost", command)
			}
			if choice == "ask" && !strings.Contains(command, `approvals_reviewer="user"`) {
				t.Fatal("human mode inherited automatic", command)
			}
		}
	}
	mode, source := s.permissionMode("", false)
	if mode != "automatic" || source != "Saved Hivemind preference" {
		t.Fatal(mode, source)
	}
	if mode, _ = s.permissionMode("", true); mode != "automatic" {
		t.Fatal("legacy true compatibility lost")
	}
}
func TestPermissionLaunchRejectsUnsupportedOrManagedConflictBeforeOpening(t *testing.T) {
	s := permissionService(t)
	s.permissionProbe = func() launchpermissions.Capability {
		return launchpermissions.Capability{Problem: "Unsupported fixture CLI"}
	}
	for _, resume := range []string{"", "existing"} {
		if _, err := s.spill(OpenRequest{Kind: "codex", Dir: t.TempDir(), Resume: resume, CodexPermission: "ask"}); err == nil || !strings.Contains(err.Error(), "Unsupported fixture CLI") {
			t.Fatal(err)
		}
	}
	s.permissionProbe = func() launchpermissions.Capability { return launchpermissions.Capability{Supported: true} }
	s.permissionInspect = func(dir, mode string) launchpermissions.Summary {
		return launchpermissions.Summary{Error: "Restricted by fixture administrator"}
	}
	if _, err := s.spill(OpenRequest{Kind: "codex", Dir: t.TempDir(), CodexPermission: "automatic"}); err == nil || !strings.Contains(err.Error(), "administrator") {
		t.Fatal(err)
	}
}

func TestPermissionTOMLDefaultPrecedence(t *testing.T) {
	s := permissionService(t)
	if err := s.settings.Set("defaults.codex_permissions", "automatic"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.settings.State().Path, []byte("[defaults]\ncodex_permissions='ask'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	mode, source := s.permissionMode("", false)
	if mode != "ask" || !strings.Contains(source, "config.toml") {
		t.Fatal(mode, source)
	}
	if mode, _ = s.permissionMode("configured", false); mode != "configured" {
		t.Fatal("session override lost to saved TOML")
	}
}
