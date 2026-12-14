package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/launchpermissions"
	"github.com/Andr0id88/hivemind/internal/models"
)

// Probe only fixed --version/--help commands, never an agent conversation. A
// temporary CODEX_HOME keeps CLI scratch/alias files out of the user's config.
func probeCodexPermissions() launchpermissions.Capability {
	dir, err := os.MkdirTemp("", "hivemind-codex-help-")
	if err != nil {
		return launchpermissions.Capability{Problem: err.Error()}
	}
	defer os.RemoveAll(dir)
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/sh"
	}
	run := func(flag string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, sh, "-lc", "exec codex "+flag)
		cmd.Env = append(os.Environ(), "CODEX_HOME="+dir)
		out, err := cmd.Output()
		return string(out), err
	}
	version, err := run("--version")
	if err != nil {
		return launchpermissions.Capability{Problem: "Could not inspect Codex CLI version: " + err.Error()}
	}
	help, err := run("--help")
	if err != nil {
		return launchpermissions.Capability{Version: strings.TrimSpace(version), Problem: "Could not inspect Codex CLI options: " + err.Error()}
	}
	return launchpermissions.Capabilities(version, help)
}
func (s *TerminalService) codexCapability() launchpermissions.Capability {
	s.permissionMu.Lock()
	defer s.permissionMu.Unlock()
	if s.permissionProbe != nil {
		return s.permissionProbe()
	}
	if time.Since(s.permissionChecked) < time.Minute {
		return s.permissionCapability
	}
	s.permissionCapability = probeCodexPermissions()
	s.permissionChecked = time.Now()
	return s.permissionCapability
}
func (s *TerminalService) permissionMode(mode string, legacy bool) (string, string) {
	if mode != "" {
		return mode, "This session"
	}
	if legacy {
		return "automatic", "Legacy session request"
	}
	if s.settings != nil {
		st := s.settings.State()
		if v, ok := st.Values["defaults.codex_permissions"]; ok {
			if chosen, ok := v.Value.(string); ok {
				source := "Hivemind built-in default"
				if v.Source == "ui" {
					source = "Saved Hivemind preference"
				}
				if v.Source == "toml" {
					source = "Hivemind config: " + st.Path
				}
				return chosen, source
			}
		}
	}
	return "configured", "Hivemind built-in default"
}
func (s *TerminalService) inspectPermissions(dir, mode string) launchpermissions.Summary {
	if s.permissionInspect != nil {
		return s.permissionInspect(dir, mode)
	}
	h := agent.ConfigHomes()
	return (launchpermissions.Inspector{Codex: h.Codex, Dir: dir, System: "/etc/codex/config.toml", Requirements: []string{"/etc/codex/requirements.toml", "/etc/codex/managed_config.toml"}}).Read(mode)
}

// PermissionPreview reports requested flags and the local sources we can read.
// It deliberately does not claim to query the full effective host permission set.
func (s *TerminalService) PermissionPreview(dir, mode string) (launchpermissions.Summary, error) {
	home, _ := os.UserHomeDir()
	resolved, err := launch.ResolveDir(dir, home)
	if err != nil {
		return launchpermissions.Summary{}, err
	}
	chosen, source := s.permissionMode(mode, false)
	out := s.inspectPermissions(resolved, chosen)
	out.Source = source
	out.Capability = s.codexCapability()
	if !out.Capability.Supported {
		out.Warnings = append(out.Warnings, out.Capability.Problem)
		if chosen != "configured" && out.Error == "" {
			out.Error = out.Capability.Problem
		}
	}
	return out, nil
}
func (s *TerminalService) preparePermissions(r OpenRequest) (OpenRequest, error) {
	if r.CodexReasoning != "" {
		if r.Kind != "codex" {
			return r, fmt.Errorf("reasoning selection is only available for Codex")
		}
		if err := models.ValidateCodexReasoning(agent.ConfigHomes(), r.Model, r.CodexReasoning); err != nil {
			return r, err
		}
	}
	if r.Kind != "codex" {
		return r, nil
	}
	if r.PermissionRevision != "" {
		if r.PermissionReviewDir == "" || r.CodexPermission == "" {
			return r, fmt.Errorf("issue permission review is incomplete; review the launch again")
		}
		summary, err := s.PermissionPreview(r.PermissionReviewDir, r.CodexPermission)
		if err != nil {
			return r, err
		}
		if summary.Error != "" {
			return r, fmt.Errorf("cannot verify Codex permissions: %s", summary.Error)
		}
		if permissionRevision(summary) != r.PermissionRevision {
			return r, fmt.Errorf("the Codex configuration changed since issue launch review. Reopen the issue to review a new launch. If a task already exists, inspect permissions in New terminal and explicitly select the same agent and retained worktree")
		}
	}
	mode, _ := s.permissionMode(r.CodexPermission, r.CodexReview)
	r.CodexPermission = mode
	if _, err := launch.CodexPermissionArgs(r); err != nil {
		return r, err
	}
	// Native/default invocations retain exactly the existing launch semantics.
	// Explicit workspace modes must pass capability and known-policy checks.
	if mode == "configured" {
		return r, nil
	}
	summary, err := s.PermissionPreview(r.Dir, mode)
	if err != nil {
		return r, err
	}
	if summary.Error != "" {
		return r, fmt.Errorf("cannot verify Codex permissions: %s", summary.Error)
	}
	return r, nil
}

// Include all inspected configuration (not merely displayed fields), requested
// flags and CLI capability. Source describes how a mode was selected, not policy.
func permissionRevision(summary launchpermissions.Summary) string {
	summary.Source = ""
	data, _ := json.Marshal(summary)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
