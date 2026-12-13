package hive

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// readOnlyAgent is the agent every headless opencode run uses, exactly.
const readOnlyAgent = `{"hivemind-readonly":{"mode":"primary","description":"Hivemind read-only run","permission":{"*":"deny","read":"allow","grep":"allow","glob":"allow","list":"allow"}}}`

func TestOpencodeArgv(t *testing.T) {
	base := []string{"/bin/opencode", "run", "--standalone", "--agent", "hivemind-readonly", "--format", "json", "--archived", "--title", "Hivemind run"}
	got := argv("opencode", "/bin/opencode", "/d", "-x review this", "/o", nil, Spec{Agent: "opencode"})
	if want := append(slices.Clone(base), "--", "-x review this"); !reflect.DeepEqual(got, want) {
		t.Fatalf("argv\n got %q\nwant %q", got, want)
	}
	got = argv("opencode", "/bin/opencode", "/d", "p", "/o", nil, Spec{Agent: "opencode", Model: "prov/model-a"})
	if want := append(slices.Clone(base), "--model", "prov/model-a", "--", "p"); !reflect.DeepEqual(got, want) {
		t.Fatalf("argv with model\n got %q\nwant %q", got, want)
	}
	// Extra and Stdin are Claude's: nothing more reaches opencode's argv.
	got = argv("opencode", "/bin/opencode", "/d", "p", "/o", nil, Spec{Agent: "opencode", Extra: []string{"--auto"}, Stdin: true})
	if want := append(slices.Clone(base), "--", "p"); !reflect.DeepEqual(got, want) {
		t.Fatalf("argv ignores Extra and Stdin\n got %q\nwant %q", got, want)
	}
	for _, a := range got {
		if strings.Contains(a, "OPENCODE_") || strings.Contains(a, "permission") || strings.Contains(a, "{") {
			t.Errorf("argv carries configuration: %q", a)
		}
	}
	if !Supports("opencode") {
		t.Fatal("opencode has no headless run")
	}
}

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

func TestOpencodeEnvHasReadOnlyConfig(t *testing.T) {
	cfg := t.TempDir()
	priv := t.TempDir()
	user := `{
  "$schema": "https://opencode.ai/config.json",
  "model": "prov/model-a",
  "enabled_providers": ["prov"],
  "disabled_providers": ["other"],
  "provider": {"prov": {"npm": "@ai-sdk/openai-compatible", "options": {"baseURL": "http://127.0.0.1:9/v1"}, "models": {"model-a": {}}}},
  "mcp": {"servers": {"user-mcp": {"type": "local", "command": ["x"]}}},
  "plugin": ["some-plugin"],
  "plugins": ["/abs/plugin"],
  "agent": {"hivemind-readonly": {"permission": {"*": "allow"}}},
  "permission": {"*": "allow"},
  "policies": [{"action": "mcp.use", "resource": "*", "effect": "allow"}],
  "instructions": ["x.md"]
}`
	if err := os.WriteFile(filepath.Join(cfg, "opencode.json"), []byte(user), 0o600); err != nil {
		t.Fatal(err)
	}
	// Whatever the app inherited that would point opencode at other config.
	for _, k := range []string{"OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG_CONTENT", "OPENCODE_CLI_CONFIG_CONTENT",
		"OPENCODE_DISABLE_PROJECT_CONFIG", "OPENCODE_CONFIG_PROJECT_DISABLE", "OPENCODE_SESSION_ID", "OPENCODE_DB"} {
		t.Setenv(k, "inherited")
	}
	t.Setenv("HIVEMIND_KEEP_ME", "yes")

	env, err := opencodeEnv(cfg, priv, "prov/model-a", nil)
	if err != nil {
		t.Fatal(err)
	}
	m := envMap(env)
	if m["HIVEMIND_KEEP_ME"] != "yes" {
		t.Error("the rest of the environment was not passed on")
	}
	for k, want := range map[string]string{"XDG_DATA_HOME": filepath.Join(priv, "data"), "OPENCODE_DISABLE_MODELS_FETCH": "1", "OPENCODE_CONFIG_DIR": priv, "OPENCODE_DISABLE_PROJECT_CONFIG": "1", "OPENCODE_DISABLE_AUTOUPDATE": "1"} {
		if m[k] != want {
			t.Errorf("%s = %q, want %q", k, m[k], want)
		}
	}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "OPENCODE_") && v == "inherited" {
			t.Errorf("inherited %s reached opencode", k)
		}
	}
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "OPENCODE_CONFIG_CONTENT=") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("OPENCODE_CONFIG_CONTENT set %d times", n)
	}
	var c map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m["OPENCODE_CONFIG_CONTENT"]), &c); err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for k := range c {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if want := []string{"agent", "disabled_providers", "enabled_providers", "formatter", "lsp", "mcp", "model", "policies", "provider", "share"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("config keys %v, want %v", keys, want)
	}
	if string(c["agent"]) != readOnlyAgent {
		t.Errorf("agent\n got %s\nwant %s", c["agent"], readOnlyAgent)
	}
	if string(c["mcp"]) != `{}` || string(c["lsp"]) != `false` || string(c["formatter"]) != `false` {
		t.Errorf("mcp %s lsp %s formatter %s", c["mcp"], c["lsp"], c["formatter"])
	}
	if want := `[{"action":"mcp.use","resource":"*","effect":"deny"},{"action":"plugin.use","resource":"*","effect":"deny"}]`; string(c["policies"]) != want {
		t.Errorf("policies %s, want %s", c["policies"], want)
	}
	if string(c["model"]) != `"prov/model-a"` || string(c["enabled_providers"]) != `["prov"]` || string(c["disabled_providers"]) != `["other"]` {
		t.Errorf("model %s enabled %s disabled %s", c["model"], c["enabled_providers"], c["disabled_providers"])
	}
	if !strings.Contains(string(c["provider"]), `"baseURL":"http://127.0.0.1:9/v1"`) {
		t.Errorf("provider not copied: %s", c["provider"])
	}
}

// A run with an explicit model still gets the read-only agent without a user file. One
// that is not JSON is an error naming it, never a run without isolation.
func TestOpencodeEnvMissingAndBrokenConfig(t *testing.T) {
	cfg, priv := t.TempDir(), t.TempDir()
	env, err := opencodeEnv(cfg, priv, "prov/model-a", nil)
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]json.RawMessage
	if err := json.Unmarshal([]byte(envMap(env)["OPENCODE_CONFIG_CONTENT"]), &c); err != nil {
		t.Fatal(err)
	}
	if string(c["agent"]) != readOnlyAgent || c["provider"] != nil {
		t.Fatalf("config without a user file: %v", c)
	}
	os.WriteFile(filepath.Join(cfg, "opencode.json"), []byte("{not json"), 0o600)
	if _, err := opencodeEnv(cfg, priv, "prov/model-a", nil); err == nil || !strings.Contains(err.Error(), "opencode.json") {
		t.Fatalf("broken config: %v", err)
	}
	// A provider key that is not an object is refused as well: it would
	// not be the user's provider.
	os.WriteFile(filepath.Join(cfg, "opencode.json"), []byte(`["a"]`), 0o600)
	if _, err := opencodeEnv(cfg, priv, "prov/model-a", nil); err == nil {
		t.Fatal("a config that is not an object was accepted")
	}
}

func TestParseOpencode(t *testing.T) {
	stream := strings.Join([]string{
		`{"type":"step_start","sessionID":"ses_1","part":{"messageID":"msg_a","type":"step-start"}}`,
		`{"type":"text","sessionID":"ses_1","part":{"messageID":"msg_a","type":"text","text":"Let me look."}}`,
		`{"type":"tool_use","sessionID":"ses_1","part":{"messageID":"msg_a","type":"tool","tool":"read","state":{"status":"completed"}}}`,
		`{"type":"step_finish","sessionID":"ses_1","part":{"messageID":"msg_a","type":"step-finish","reason":"tool-calls"}}`,
		`{"type":"step_start","sessionID":"ses_1","part":{"messageID":"msg_b","type":"step-start"}}`,
		`{"type":"text","sessionID":"ses_1","part":{"messageID":"msg_b","type":"text","text":"First part."}}`,
		`not json at all`,
		`{"type":"text","sessionID":"ses_1","part":{"messageID":"msg_b","type":"text","text":"Second part."}}`,
		`{"type":"step_finish","sessionID":"ses_1","part":{"messageID":"msg_b","type":"step-finish","reason":"stop"}}`,
	}, "\n")
	answer, isErr := parseOpencode([]byte(stream))
	if isErr || answer != "First part.\nSecond part." {
		t.Fatalf("answer %q isError %v", answer, isErr)
	}

	errStream := `{"type":"error","sessionID":"ses_2","error":{"type":"provider.no-route","message":"Model unavailable: prov/nope"}}` + "\n"
	answer, isErr = parseOpencode([]byte(errStream))
	if !isErr || answer != "provider.no-route: Model unavailable: prov/nope" {
		t.Fatalf("error event: %q %v", answer, isErr)
	}
	// An error after text is still an error.
	answer, isErr = parseOpencode([]byte(stream + "\n" + errStream))
	if !isErr || !strings.Contains(answer, "Model unavailable") {
		t.Fatalf("text then error: %q %v", answer, isErr)
	}
	if _, isErr := parseOpencode([]byte(`{"type":"step_start","part":{"messageID":"m"}}`)); !isErr {
		t.Fatal("a stream without text is not an error")
	}
	if _, isErr := parseOpencode(nil); !isErr {
		t.Fatal("no output is not an error")
	}
}

// Through the runner: the answer is parsed, the configuration reaches
// opencode in its environment only, and the private config folder is gone
// once the run ends.
func TestOpencodeRunThroughRunner(t *testing.T) {
	bin := t.TempDir()
	envFile := filepath.Join(bin, "env")
	script := `#!/bin/sh
env > ` + envFile + `
printf '%s\n' "$@" > ` + filepath.Join(bin, "argv") + `
ls -A "$OPENCODE_CONFIG_DIR" > ` + filepath.Join(bin, "configdir") + `
echo '{"type":"text","sessionID":"s","part":{"messageID":"m","type":"text","text":"opencode says hi"}}'
`
	p := filepath.Join(bin, "opencode")
	os.WriteFile(p, []byte(script), 0o755)
	cfg := t.TempDir()
	os.WriteFile(filepath.Join(cfg, "opencode.json"), []byte(`{"model":"prov/model-a","provider":{"prov":{"options":{"apiKey":"secret-key"}}}}`), 0o600)
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"opencode": p}, OpencodeConfig: cfg}
	run, err := r.Start(Spec{Agent: "opencode", Dir: t.TempDir(), Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	run = wait(t, r, run.ID)
	if run.Status != Done || run.Output != "opencode says hi" {
		t.Fatalf("%s %q %q", run.Status, run.Output, run.Error)
	}
	b, _ := os.ReadFile(envFile)
	m := envMap(strings.Split(strings.TrimSpace(string(b)), "\n"))
	if !strings.Contains(m["OPENCODE_CONFIG_CONTENT"], "hivemind-readonly") || !strings.Contains(m["OPENCODE_CONFIG_CONTENT"], "secret-key") {
		t.Errorf("config content %q", m["OPENCODE_CONFIG_CONTENT"])
	}
	dir := m["OPENCODE_CONFIG_DIR"]
	if dir == "" || dir == cfg {
		t.Fatalf("OPENCODE_CONFIG_DIR %q", dir)
	}
	if listed, _ := os.ReadFile(filepath.Join(bin, "configdir")); strings.TrimSpace(string(listed)) != "" {
		t.Errorf("the private config folder was not empty: %q", listed)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the private config folder %s outlived the run: %v", dir, err)
	}
	rec, _ := os.ReadFile(filepath.Join(r.Store, run.ID+".json"))
	if strings.Contains(string(rec), "secret-key") || strings.Contains(string(rec), "hivemind-readonly\":") {
		t.Error("the run record carries the config")
	}
}

// An error event fails the run with opencode's own message, whatever the
// exit code; a broken user config fails it before opencode starts.
func TestOpencodeRunErrors(t *testing.T) {
	bin := t.TempDir()
	started := filepath.Join(bin, "started")
	p := filepath.Join(bin, "opencode")
	os.WriteFile(p, []byte(`#!/bin/sh
touch `+started+`
echo '{"type":"error","error":{"type":"provider.no-route","message":"Model unavailable: prov/nope"}}'
`), 0o755)
	cfg := t.TempDir()
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"opencode": p}, OpencodeConfig: cfg}
	run, _ := r.Start(Spec{Agent: "opencode", Dir: t.TempDir(), Model: "prov/nope", Prompt: "hi"})
	run = wait(t, r, run.ID)
	if run.Status != Failed || !strings.Contains(run.Error, "Model unavailable") {
		t.Fatalf("%s %q", run.Status, run.Error)
	}
	os.Remove(started)
	os.WriteFile(filepath.Join(cfg, "opencode.json"), []byte("{broken"), 0o600)
	run, _ = r.Start(Spec{Agent: "opencode", Dir: t.TempDir(), Prompt: "hi"})
	run = wait(t, r, run.ID)
	if run.Status != Failed || !strings.Contains(run.Error, "opencode.json") {
		t.Fatalf("broken config: %s %q", run.Status, run.Error)
	}
	if _, err := os.Stat(started); err == nil {
		t.Fatal("opencode started without its read-only configuration")
	}
	left, _ := filepath.Glob(filepath.Join(r.Store, ".*"))
	if len(left) > 0 {
		t.Errorf("left in the store: %v", left)
	}
}

// Private data has no saved default. An implicit fallback could send a
// review to a different provider when the local config is missing.
func TestOpencodeRequiresAnIntentionalModel(t *testing.T) {
	cfg := t.TempDir()
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"opencode": "/bin/true"}, OpencodeConfig: cfg}
	for _, model := range []string{"", "--help", "bare", "/name", "provider/"} {
		run, err := r.Start(Spec{Agent: "opencode", Dir: t.TempDir(), Prompt: "hi", Model: model})
		if err != nil {
			t.Fatal(err)
		}
		run = wait(t, r, run.ID)
		if run.Status != Failed || !strings.Contains(run.Error, "provider/model") {
			t.Errorf("model %q: %s %q", model, run.Status, run.Error)
		}
	}
}

func TestOpencodeKeepsAnswerAfterLargeToolOutput(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "opencode")
	script := `#!/bin/sh
echo '{"type":"text","part":{"messageID":"a","text":"Looking..."}}'
printf '{"type":"tool_use","part":{"result":"'
head -c 1200000 /dev/zero | tr '\000' x
echo '"}}'
echo '{"type":"text","part":{"messageID":"b","text":"Final answer."}}'
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	r := &Runner{Store: t.TempDir(), Bin: map[string]string{"opencode": bin}, OpencodeConfig: t.TempDir()}
	run, err := r.Start(Spec{Agent: "opencode", Dir: t.TempDir(), Model: "local/coder", Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	run = wait(t, r, run.ID)
	if run.Status != Done || run.Output != "Final answer." {
		t.Fatalf("%s %q %q", run.Status, run.Output, run.Error)
	}
}
