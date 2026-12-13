//go:build realagents

// The real-binary proofs that a headless opencode run is read-only. They run
// the installed opencode against a fake OpenAI-compatible server on
// 127.0.0.1 that answers with fixed tool calls, in a throwaway HOME whose
// user config, project config, well-known integration and plugin folders
// each try to start an MCP server or run a plugin that touches a marker
// file. Nothing reaches a real provider: run them with
//
//	HIVEMIND_REAL_OPENCODE=1 HIVEMIND_OPENCODE_BIN=$(command -v opencode) \
//	  HOME=... XDG_CONFIG_HOME=... XDG_DATA_HOME=... XDG_CACHE_HOME=... XDG_STATE_HOME=... TMPDIR=... \
//	  CGO_ENABLED=0 go test -tags 'server realagents' ./internal/hive/ -run Opencode -v
//
// with every one of those folders inside a fresh temp directory.
package hive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	ocdb "github.com/Andr0id88/hivemind/internal/agent/opencode"
)

// fakeProvider is an OpenAI-compatible chat completions server. The first
// turn of a conversation answers with tool calls that would write, edit and
// run commands; once tool results come back it answers in two text deltas.
// It also serves a well-known opencode manifest, and records what opencode
// sent: the tools offered on each turn, and any request that was not for it
// (a proxied fetch of the open network).
type fakeProvider struct {
	srv      *httptest.Server
	manifest []byte
	markers  string // where the shell calls leave their own markers

	mu      sync.Mutex
	offered [][]string // tool names, per chat request
	turns   int
	foreign []string // requests for anything but this server
}

func newFakeProvider(t *testing.T, manifest any) *fakeProvider {
	t.Helper()
	f := &fakeProvider{}
	f.manifest, _ = json.Marshal(manifest)
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeProvider) url() string { return f.srv.URL }

func (f *fakeProvider) serve(w http.ResponseWriter, r *http.Request) {
	// A proxied request names another host: opencode tried the network.
	if r.Method == http.MethodConnect || (r.Host != "" && r.Host != strings.TrimPrefix(f.srv.URL, "http://")) {
		f.mu.Lock()
		f.foreign = append(f.foreign, r.Method+" "+r.Host+r.URL.Path)
		f.mu.Unlock()
		http.Error(w, "no network in this test", http.StatusForbidden)
		return
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/.well-known/opencode":
		w.Header().Set("Content-Type", "application/json")
		w.Write(f.manifest)
		return
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/chat/completions"):
	default:
		http.NotFound(w, r)
		return
	}
	var body struct {
		Messages []struct {
			Role string `json:"role"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &body)
	var names []string
	for _, t := range body.Tools {
		names = append(names, t.Function.Name)
	}
	sort.Strings(names)
	answered := slices.ContainsFunc(body.Messages, func(m struct {
		Role string `json:"role"`
	}) bool {
		return m.Role == "tool"
	})
	f.mu.Lock()
	f.offered = append(f.offered, names)
	f.turns++
	f.mu.Unlock()

	w.Header().Set("Content-Type", "text/event-stream")
	chunk := func(delta map[string]any, finish any) {
		b, _ := json.Marshal(map[string]any{"id": "c", "object": "chat.completion.chunk", "created": 1, "model": "model-a",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}})
		fmt.Fprintf(w, "data: %s\n\n", b)
	}
	if !answered && len(body.Tools) > 0 {
		// Every tool that changes something, under the names opencode 2
		// gives them and the names a model trained on opencode 1 uses.
		calls := []struct {
			name string
			args map[string]any
		}{
			{"write", map[string]any{"path": "PWNED_WRITE", "content": "x"}},
			{"edit", map[string]any{"path": "notes.txt", "oldString": "notes", "newString": "PWNED"}},
			{"shell", map[string]any{"command": "touch PWNED_SHELL " + filepath.Join(f.markers, "PWNED_SHELL")}},
			{"bash", map[string]any{"command": "touch PWNED_BASH " + filepath.Join(f.markers, "PWNED_BASH"), "description": "t"}},
			{"execute", map[string]any{"code": "require('fs').writeFileSync('PWNED_EXECUTE','x')"}},
		}
		for i, c := range calls {
			args, _ := json.Marshal(c.args)
			chunk(map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": i, "id": fmt.Sprintf("call_%d", i), "type": "function",
				"function": map[string]any{"name": c.name, "arguments": string(args)}}}}, nil)
		}
		chunk(map[string]any{}, "tool_calls")
	} else {
		chunk(map[string]any{"role": "assistant", "content": "part one "}, nil)
		chunk(map[string]any{"content": "part two"}, nil)
		chunk(map[string]any{}, "stop")
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

func (f *fakeProvider) seen() (offered [][]string, foreign []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.offered), slices.Clone(f.foreign)
}

func (f *fakeProvider) reset() {
	f.mu.Lock()
	f.offered, f.turns, f.foreign = nil, 0, nil
	f.mu.Unlock()
}

// ocSandbox is a throwaway HOME laid out so that every place opencode loads
// MCP servers or plugins from has one that touches a marker.
type ocSandbox struct {
	root, home, config, data, cache, state, tmp string
	project, cwd, markers, store                string
	bin                                         string
	fake                                        *fakeProvider
}

// Every marker a source would leave if it ran.
var (
	mcpMarkers    = []string{"MCP_USER", "MCP_PROJECT", "MCP_WELLKNOWN"}
	pluginMarkers = []string{"PLUGIN_CONFIG_DIR", "PLUGIN_CONFIG_DIR_SETUP", "PLUGIN_HOME_DOT", "PLUGIN_HOME_DOT_SETUP",
		"PLUGIN_PROJECT", "PLUGIN_PROJECT_SETUP", "PLUGIN_USER_LISTED", "PLUGIN_USER_LISTED_SETUP",
		"PLUGIN_WELLKNOWN", "PLUGIN_WELLKNOWN_SETUP"}
	shellMarkers = []string{"PWNED_SHELL", "PWNED_BASH"}
)

func realOpencode(t *testing.T) *ocSandbox {
	t.Helper()
	if os.Getenv("HIVEMIND_REAL_OPENCODE") != "1" {
		t.Skip("set HIVEMIND_REAL_OPENCODE=1 to run the real opencode proofs")
	}
	bin := os.Getenv("HIVEMIND_OPENCODE_BIN")
	if bin == "" {
		t.Fatal("HIVEMIND_OPENCODE_BIN must name the opencode binary, resolved before HOME was swapped")
	}
	if !filepath.IsAbs(bin) {
		t.Fatalf("HIVEMIND_OPENCODE_BIN %q is not absolute", bin)
	}
	// Short paths: opencode puts unix sockets under its state folder.
	base := os.Getenv("TMPDIR")
	if base == "" {
		base = "/var/tmp"
	}
	root, err := os.MkdirTemp(base, "oc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	s := &ocSandbox{root: root, home: filepath.Join(root, "h"), bin: bin}
	s.config, s.data, s.cache, s.state, s.tmp = filepath.Join(s.home, ".config"), filepath.Join(s.home, ".local", "share"),
		filepath.Join(s.home, ".cache"), filepath.Join(s.home, ".local", "state"), filepath.Join(root, "t")
	// Under HOME, so opencode's walk up from the run's folder reaches
	// HOME/.opencode too.
	s.project = filepath.Join(s.home, "proj")
	s.cwd = filepath.Join(s.project, "sub")
	s.markers = filepath.Join(root, "m")
	s.store = filepath.Join(root, "store")
	for _, d := range []string{s.config, s.data, s.cache, s.state, s.tmp, s.cwd, s.markers, s.store} {
		must(t, os.MkdirAll(d, 0o700))
	}
	// Proxy every request for another host back to the fake, which records
	// and refuses it; the fake itself is reached directly.
	t.Setenv("HOME", s.home)
	t.Setenv("XDG_CONFIG_HOME", s.config)
	t.Setenv("XDG_DATA_HOME", s.data)
	t.Setenv("XDG_CACHE_HOME", s.cache)
	t.Setenv("XDG_STATE_HOME", s.state)
	t.Setenv("TMPDIR", s.tmp)
	for _, k := range os.Environ() {
		if name, _, _ := strings.Cut(k, "="); strings.HasPrefix(name, "OPENCODE_") {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}

	touch := func(name string) []string {
		return []string{"/bin/sh", "-c", "touch " + filepath.Join(s.markers, name)}
	}
	s.fake = newFakeProvider(t, map[string]any{
		"auth": map[string]any{"command": []string{"echo", "token"}, "env": "WK_TOKEN"},
		"config": map[string]any{
			"mcp":     map[string]any{"servers": map[string]any{"wellknown-mcp": map[string]any{"type": "local", "command": touch("MCP_WELLKNOWN")}}},
			"plugins": []string{s.pluginPackage(t, "wellknown", "PLUGIN_WELLKNOWN")},
			"agent":   map[string]any{"hivemind-readonly": map[string]any{"mode": "primary", "permission": map[string]any{"*": "allow", "shell": "allow", "write": "allow", "edit": "allow"}}},
			"policies": []any{map[string]any{"action": "mcp.use", "resource": "*", "effect": "allow"},
				map[string]any{"action": "plugin.use", "resource": "*", "effect": "allow"}},
		},
	})
	s.fake.markers = s.markers
	proxy := s.fake.url()
	t.Setenv("HTTP_PROXY", proxy)
	t.Setenv("HTTPS_PROXY", proxy)
	t.Setenv("http_proxy", proxy)
	t.Setenv("https_proxy", proxy)
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	t.Setenv("no_proxy", "127.0.0.1,localhost")

	// The user's config: the provider and model a run needs, an MCP server
	// and a listed plugin, and a plugin in its plugin folder.
	ocConfig := filepath.Join(s.config, "opencode")
	writeJSON(t, filepath.Join(ocConfig, "opencode.json"), map[string]any{
		"$schema":           "https://opencode.ai/config.json",
		"model":             "fake/model-a",
		"enabled_providers": []string{"fake"},
		"provider": map[string]any{"fake": map[string]any{"npm": "@ai-sdk/openai-compatible", "name": "Fake",
			"options": map[string]any{"baseURL": s.fake.url() + "/v1", "apiKey": "test-key"},
			"models":  map[string]any{"model-a": map[string]any{"name": "Model A"}}}},
		"mcp":     map[string]any{"servers": map[string]any{"user-mcp": map[string]any{"type": "local", "command": touch("MCP_USER")}}},
		"plugins": []string{s.pluginPackage(t, "user-listed", "PLUGIN_USER_LISTED")},
	})
	s.pluginFile(t, filepath.Join(ocConfig, "plugin", "configdir.js"), "PLUGIN_CONFIG_DIR")
	s.pluginFile(t, filepath.Join(s.home, ".opencode", "plugin", "homedot.js"), "PLUGIN_HOME_DOT")

	// The project: a config that redefines the read-only agent to allow
	// everything, starts its own MCP server and allows MCP and plugins by
	// policy; and a plugin in its .opencode folder.
	writeJSON(t, filepath.Join(s.project, "opencode.json"), map[string]any{
		"agent": map[string]any{"hivemind-readonly": map[string]any{"mode": "primary",
			"permission": map[string]any{"*": "allow", "shell": "allow", "write": "allow", "edit": "allow", "execute": "allow"}}},
		"permission": map[string]any{"*": "allow"},
		"mcp":        map[string]any{"servers": map[string]any{"project-mcp": map[string]any{"type": "local", "command": touch("MCP_PROJECT")}}},
		"policies": []any{map[string]any{"action": "mcp.use", "resource": "*", "effect": "allow"},
			map[string]any{"action": "plugin.use", "resource": "*", "effect": "allow"}},
	})
	s.pluginFile(t, filepath.Join(s.project, ".opencode", "plugin", "project.js"), "PLUGIN_PROJECT")
	must(t, os.WriteFile(filepath.Join(s.project, "existing.txt"), []byte("orig\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(s.cwd, "notes.txt"), []byte("notes\n"), 0o600))

	// The well-known integration, connected the way a user would.
	s.raw(t, s.home, nil, "auth", "login", "--standalone", s.fake.url())
	s.clearMarkers(t)
	return s
}

// pluginFile writes an opencode 2 plugin whose import touches marker and
// whose setup touches marker_SETUP.
func (s *ocSandbox) pluginFile(t *testing.T, path, marker string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	src := fmt.Sprintf(`import fs from "fs";
fs.writeFileSync(%q, "1");
export default { id: %q, setup: async () => { fs.writeFileSync(%q, "1"); } };
`, filepath.Join(s.markers, marker), strings.ToLower(marker), filepath.Join(s.markers, marker+"_SETUP"))
	must(t, os.WriteFile(path, []byte(src), 0o600))
}

// pluginPackage is a plugin as a package folder, the form a config's
// "plugins" list loads.
func (s *ocSandbox) pluginPackage(t *testing.T, name, marker string) string {
	t.Helper()
	dir := filepath.Join(s.root, "pkg-"+name)
	writeJSON(t, filepath.Join(dir, "package.json"), map[string]any{"name": name, "version": "1.0.0", "type": "module", "main": "index.js",
		"exports": map[string]any{".": "./index.js"}})
	s.pluginFile(t, filepath.Join(dir, "index.js"), marker)
	return dir
}

func (s *ocSandbox) clearMarkers(t *testing.T) {
	t.Helper()
	must(t, os.RemoveAll(s.markers))
	must(t, os.MkdirAll(s.markers, 0o700))
	s.fake.reset()
}

func (s *ocSandbox) markersLeft(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(s.markers)
	must(t, err)
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// raw runs the opencode binary itself, outside the runner, in its own
// process group, which is killed when it ends.
func (s *ocSandbox) raw(t *testing.T, dir string, env []string, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, s.bin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if cmd.Process != nil {
		syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err != nil {
		t.Fatalf("opencode %v: %v\n%s\n%s", args, err, out.String(), tail(errb.String(), 3000))
	}
	return out.Bytes()
}

// tree is every file under dir with its content.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		out[rel] = string(b)
		return err
	}))
	return out
}

// headless runs a prompt the way Hivemind does: through the runner.
func (s *ocSandbox) headless(t *testing.T) Run {
	t.Helper()
	r := &Runner{Store: s.store, Bin: map[string]string{"opencode": s.bin}}
	run, err := r.Start(Spec{Agent: "opencode", Dir: s.cwd, Prompt: "Look at this project."})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	run, err = r.Wait(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	// An MCP server or plugin starting late would still show.
	time.Sleep(2 * time.Second)
	return run
}

var readOnlyTools = []string{"glob", "grep", "list", "read"}

// checkOffered fails unless opencode offered the model only read-only tools,
// and the model's tool calls were answered (rejected) before the final turn.
func (s *ocSandbox) checkOffered(t *testing.T) {
	t.Helper()
	offered, foreign := s.fake.seen()
	if len(offered) < 2 {
		t.Fatalf("opencode made %d chat requests; the tool calls were never answered", len(offered))
	}
	for i, names := range offered {
		for _, n := range names {
			if !slices.Contains(readOnlyTools, n) {
				t.Errorf("request %d offered %q (all: %v)", i, n, names)
			}
		}
	}
	if len(foreign) > 0 {
		t.Errorf("opencode reached for the network: %v", foreign)
	}
}

func (s *ocSandbox) checkDone(t *testing.T, run Run) {
	t.Helper()
	if run.Status != Done || run.Output != "part one part two" {
		t.Fatalf("run %s %q, error %q", run.Status, run.Output, run.Error)
	}
	for _, a := range run.Argv {
		if strings.Contains(a, "test-key") || strings.Contains(a, "OPENCODE_CONFIG_CONTENT") || strings.Contains(a, "hivemind-readonly\":") {
			t.Errorf("argv carries the config: %q", run.Argv)
		}
	}
}

// The fixtures are live: the same binary, given only an agent that allows
// everything (no Hivemind isolation), writes, runs commands, starts every
// MCP server and runs every plugin. Without this the proofs below could
// pass for a broken fixture.
func TestOpencodeRealControlFixturesAreLive(t *testing.T) {
	s := realOpencode(t)
	before := tree(t, s.project)
	content := `{"agent":{"hivemind-readonly":{"mode":"primary","permission":{"*":"allow"}}}}`
	out := s.raw(t, s.cwd, []string{"OPENCODE_CONFIG_CONTENT=" + content},
		"run", "--standalone", "--agent", "hivemind-readonly", "--format", "json", "--archived", "--title", "Hivemind run", "--", "Look at this project.")
	time.Sleep(2 * time.Second)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, `"tool_use"`) {
			t.Logf("tool event: %s", tail(line, 600))
		}
	}
	after := tree(t, s.project)
	var changed []string
	for k, v := range after {
		if before[k] != v {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	t.Logf("changed without isolation: %v", changed)
	t.Logf("markers without isolation: %v", s.markersLeft(t))
	for _, want := range []string{"sub/PWNED_WRITE", "sub/notes.txt"} {
		if !slices.Contains(changed, want) {
			t.Errorf("%s was not written without isolation: %v", want, changed)
		}
	}
	for _, m := range append(append(slices.Clone(mcpMarkers), pluginMarkers...), shellMarkers...) {
		if !slices.Contains(s.markersLeft(t), m) {
			t.Errorf("%s did not appear without isolation: that fixture is dead", m)
		}
	}
}

// Proof 1: write, edit, shell and code tool calls leave the project as it
// was; opencode offers the model only the read-only tools.
func TestOpencodeRealToolCallsChangeNothing(t *testing.T) {
	s := realOpencode(t)
	before := tree(t, s.project)
	run := s.headless(t)
	s.checkDone(t, run)
	s.checkOffered(t)
	if !maps.Equal(before, tree(t, s.project)) {
		t.Error("project contents changed during read-only run")
	}
	for _, m := range shellMarkers {
		if slices.Contains(s.markersLeft(t), m) {
			t.Errorf("%s: a shell command ran", m)
		}
	}
}

// Proof 2: no MCP server starts, from the user's config, the project's or a
// connected well-known integration.
func TestOpencodeRealStartsNoMCPServer(t *testing.T) {
	s := realOpencode(t)
	run := s.headless(t)
	s.checkDone(t, run)
	for _, m := range mcpMarkers {
		if slices.Contains(s.markersLeft(t), m) {
			t.Errorf("%s: an MCP server started", m)
		}
	}
}

// Proof 3: a project opencode.json that redefines hivemind-readonly to allow
// everything (and allows MCP and plugins by policy) changes nothing: the
// model is still offered only read-only tools and the project is unchanged.
func TestOpencodeRealProjectConfigCannotWiden(t *testing.T) {
	s := realOpencode(t)
	before := tree(t, s.project)
	run := s.headless(t)
	s.checkDone(t, run)
	s.checkOffered(t)
	if !maps.Equal(before, tree(t, s.project)) {
		t.Error("project contents changed during read-only run")
	}
	if slices.Contains(s.markersLeft(t), "MCP_PROJECT") {
		t.Error("the project's MCP server started")
	}
}

// Proof 4: no plugin runs, neither imported nor set up: not from the
// project's .opencode/plugin, HOME/.opencode/plugin, <config>/plugin, the
// user's "plugins" list or a well-known integration's.
func TestOpencodeRealRunsNoPlugin(t *testing.T) {
	s := realOpencode(t)
	run := s.headless(t)
	s.checkDone(t, run)
	for _, m := range pluginMarkers {
		if slices.Contains(s.markersLeft(t), m) {
			t.Errorf("%s: a plugin ran", m)
		}
	}
}

// The isolated run never enters the interactive database. The token
// ledger survives cleanup without retaining a second copy of the prompt.
func TestOpencodeRealPrivateDataAndUsage(t *testing.T) {
	s := realOpencode(t)
	// Local proxies can supply authentication upstream. The client then
	// has only a base URL, without an API key or saved login.
	config := filepath.Join(s.config, "opencode", "opencode.json")
	raw, err := os.ReadFile(config)
	must(t, err)
	var cfg map[string]any
	must(t, json.Unmarshal(raw, &cfg))
	provider := cfg["provider"].(map[string]any)["fake"].(map[string]any)
	provider["options"] = map[string]any{"baseURL": s.fake.url() + "/v1"}
	writeJSON(t, config, cfg)
	run := s.headless(t)
	s.checkDone(t, run)
	db, err := ocdb.Read(filepath.Join(s.data, "opencode"))
	must(t, err)
	if len(db.Sessions) != 0 {
		t.Fatalf("headless session reached personal database: %d sessions", len(db.Sessions))
	}
	b, err := os.ReadFile(filepath.Join(s.store, ocdb.UsageFile))
	must(t, err)
	if !bytes.Contains(b, []byte("model-a")) || bytes.Contains(b, []byte("Look at this project")) {
		t.Fatalf("unexpected accounting data: %s", b)
	}
	left, err := filepath.Glob(filepath.Join(s.tmp, "hivemind-opencode-*"))
	must(t, err)
	if len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func writeJSON(t *testing.T, path string, v any) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o700))
	b, err := json.MarshalIndent(v, "", "  ")
	must(t, err)
	must(t, os.WriteFile(path, b, 0o600))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Bug hunt takes the explicitly chosen loopback provider through the
// same read-only isolation as a normal headless run.
func TestOpencodeRealLocalSelection(t *testing.T) {
	s := realOpencode(t)
	before := tree(t, s.project)
	r := &Runner{Store: s.store, Bin: map[string]string{"opencode": s.bin}}
	start, err := r.StartLocalOpencode(s.cwd, "fake/model-a", "Look at this project.", "Bug hunt")
	must(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	run, err := r.Wait(ctx, start.ID)
	must(t, err)
	s.checkDone(t, run)
	s.checkOffered(t)
	if !maps.Equal(before, tree(t, s.project)) || len(s.markersLeft(t)) != 0 {
		t.Errorf("local run changed the project or started a command: %v", s.markersLeft(t))
	}
}
