package hive

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/models"
)

func opencodeConfigPath(config string) (string, error) {
	if config == "" {
		config = agent.OpencodeConfigDir()
	}
	if !filepath.IsAbs(config) {
		return "", errors.New("opencode requires an absolute configuration directory")
	}
	return filepath.Join(config, "opencode.json"), nil
}

func (r *Runner) localOpencodeConfig() ([]string, []byte, error) {
	path, err := opencodeConfigPath(r.OpencodeConfig)
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	ids, err := models.LocalOpencodeModels(data)
	return ids, data, err
}

// LocalOpencodeModels lists configured models that use loopback endpoints.
func (r *Runner) LocalOpencodeModels() ([]string, error) {
	ids, _, err := r.localOpencodeConfig()
	return ids, err
}

// StartLocalOpencode rechecks the selection on submission. Use that exact
// config for the subprocess, even if the file changes before exec.
func (r *Runner) StartLocalOpencode(dir, model, prompt, why string) (Run, error) {
	ids, data, err := r.localOpencodeConfig()
	if err != nil {
		return Run{}, err
	}
	if !slices.Contains(ids, model) {
		return Run{}, errors.New("choose an enabled OpenCode model with a local endpoint")
	}
	return r.StartWhy(Spec{Agent: "opencode", Dir: dir, Model: model, Prompt: prompt, opencodeConfig: data}, why)
}

// Project configuration can start programs before the first model turn.
// Use an empty config directory, ignore project config and inherited overrides,
// and copy only the user's provider choices into the per-process config.
// In v2.5 connected integrations in the normal database can start MCP and
// plugins even with deny policies. Give each run a fresh data home too.
// Providers must work from opencode.json and environment credentials.
func opencodeEnv(config, private, model string, data []byte) ([]string, error) {
	path, err := opencodeConfigPath(config)
	if err != nil {
		return nil, err
	}
	pinned := data != nil
	if !pinned {
		data, err = os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	cfg := map[string]json.RawMessage{
		"agent":     json.RawMessage(`{"hivemind-readonly":{"mode":"primary","description":"Hivemind read-only run","permission":{"*":"deny","read":"allow","grep":"allow","glob":"allow","list":"allow"}}}`),
		"share":     json.RawMessage(`"disabled"`),
		"mcp":       json.RawMessage(`{}`),
		"lsp":       json.RawMessage(`false`),
		"formatter": json.RawMessage(`false`),
		"policies":  json.RawMessage(`[{"action":"mcp.use","resource":"*","effect":"deny"},{"action":"plugin.use","resource":"*","effect":"deny"}]`),
	}
	if data != nil {
		var user map[string]json.RawMessage
		if json.Unmarshal(data, &user) != nil || user == nil {
			return nil, fmt.Errorf("%s must contain a JSON object", path)
		}
		for _, k := range []string{"provider", "model", "enabled_providers", "disabled_providers"} {
			if v, ok := user[k]; ok {
				cfg[k] = v
			}
		}
	}
	// A private database has no saved selection. Never let the CLI
	// choose a different provider when the config is absent or incomplete.
	if model == "" {
		if raw, ok := cfg["model"]; ok && json.Unmarshal(raw, &model) != nil {
			return nil, fmt.Errorf("%s must specify a provider/model string", path)
		}
	}
	provider, name, _ := strings.Cut(model, "/")
	if provider == "" || name == "" || strings.HasPrefix(provider, "-") || strings.ContainsAny(model, " \t\n\r") {
		return nil, fmt.Errorf("choose a provider/model for the opencode run or set model in %s", path)
	}
	if pinned {
		// A local run has one explicit provider. Do not pass through the
		// user's default, unrelated API keys or alternate enabled providers.
		var providers map[string]json.RawMessage
		if json.Unmarshal(cfg["provider"], &providers) != nil || providers[provider] == nil {
			return nil, errors.New("selected OpenCode provider is missing")
		}
		cfg["provider"], err = json.Marshal(map[string]json.RawMessage{provider: providers[provider]})
		if err != nil {
			return nil, err
		}
		cfg["model"], _ = json.Marshal(model)
		cfg["enabled_providers"], _ = json.Marshal([]string{provider})
		delete(cfg, "disabled_providers")
	}
	content, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	var env []string
	for _, kv := range environ("XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME") {
		if !strings.HasPrefix(kv, "OPENCODE_") {
			env = append(env, kv)
		}
	}
	return append(env,
		"XDG_DATA_HOME="+filepath.Join(private, "data"),
		"XDG_CONFIG_HOME="+filepath.Join(private, "config"),
		"XDG_CACHE_HOME="+filepath.Join(private, "cache"),
		"XDG_STATE_HOME="+filepath.Join(private, "state"),
		"OPENCODE_DISABLE_MODELS_FETCH=1",
		"OPENCODE_CONFIG_DIR="+private,
		"OPENCODE_DISABLE_PROJECT_CONFIG=1",
		"OPENCODE_DISABLE_AUTOUPDATE=1",
		"OPENCODE_CONFIG_CONTENT="+string(content)), nil
}

// parseOpencode returns only the last assistant message. Intermediate text
// (e.g. before a tool call) is not the answer. Errors can arrive on stdout
// even when the CLI exits successfully.
func parseOpencode(stdout []byte) (string, bool) {
	var id string
	var parts []string
	for line := range bytes.Lines(stdout) {
		var event struct {
			Type  string
			Part  struct{ MessageID, Text string }
			Error struct {
				Type, Message string
				Data          struct{ Message string }
			}
		}
		if json.Unmarshal(line, &event) != nil {
			continue
		}
		switch event.Type {
		case "error":
			msg := event.Error.Message
			if msg == "" {
				msg = event.Error.Data.Message
			}
			if msg == "" {
				msg = "opencode reported an error"
			}
			if event.Error.Type != "" {
				msg = event.Error.Type + ": " + msg
			}
			return msg, true
		case "step_start", "text":
			if event.Part.MessageID != id {
				id = event.Part.MessageID
				parts = nil
			}
			if event.Type == "text" {
				parts = append(parts, event.Part.Text)
			}
		}
	}
	if answer := strings.TrimSpace(strings.Join(parts, "\n")); answer != "" {
		return answer, false
	}
	return "opencode returned no answer", true
}
