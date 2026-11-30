// Package launchpermissions previews local Codex permission configuration.
// It never changes policy, invokes a conversation, or claims host policy is known.
package launchpermissions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/sys/unix"
)

type Capability struct {
	Version   string `json:"version"`
	Supported bool   `json:"supported"`
	Problem   string `json:"problem"`
}

func Capabilities(version, help string) Capability {
	c := Capability{Version: strings.TrimSpace(version), Supported: true}
	for _, flag := range []string{"--approve-for-me", "--sandbox", "workspace-write", "--ask-for-approval", "on-request", "--config"} {
		if !strings.Contains(help, flag) {
			c.Supported = false
		}
	}
	if !c.Supported {
		c.Problem = "This Codex CLI does not advertise the permission flags required by Hivemind. Update Codex or use configured defaults."
	}
	return c
}

type Field struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Source string `json:"source"`
	State  string `json:"state"`
}
type Summary struct {
	Revision   string     `json:"revision"` // hash of inspected configuration, including profile details
	Mode       string     `json:"mode"`
	Source     string     `json:"source"`
	Fields     []Field    `json:"fields"`
	Warnings   []string   `json:"warnings"`
	Error      string     `json:"error"`
	Capability Capability `json:"capability"`
}
type Inspector struct {
	Codex, Dir, System string
	Requirements       []string
}
type value struct {
	data   any
	source string
}

func read(path string) (map[string]any, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 1<<20 {
		return nil, errors.New("expected a regular configuration file under 1 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, errors.New("configuration exceeds 1 MiB")
	}
	var m map[string]any
	if err = toml.Unmarshal(data, &m); err != nil {
		return nil, errors.New("configuration is malformed TOML")
	}
	return m, nil
}
func lookup(m map[string]any, key string) (any, bool) {
	parts := strings.Split(key, ".")
	var v any = m
	for _, p := range parts {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		v, ok = obj[p]
		if !ok {
			return nil, false
		}
	}
	return v, true
}

var keys = []string{"approvals_reviewer", "approval_policy", "sandbox_mode", "sandbox_workspace_write.network_access", "sandbox_workspace_write.writable_roots", "sandbox_workspace_write.exclude_slash_tmp", "sandbox_workspace_write.exclude_tmpdir_env_var", "features.guardian_approval", "profile", "default_permissions", "permissions"}

// projectPaths follows ordinary .git roots without invoking Git or hooks.
// Linked worktree trust matching can differ; callers label this a local preview.
func projectPaths(dir string) []string {
	paths := []string{}
	root := dir
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
			root = p
			break
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	for p := dir; ; p = filepath.Dir(p) {
		paths = append(paths, filepath.Join(p, ".codex", "config.toml"))
		if p == root || filepath.Dir(p) == p {
			break
		}
	}
	slices.Reverse(paths)
	return paths
}
func stringsList(v any) ([]string, bool) {
	xs, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}
func (i Inspector) Read(mode string) (out Summary) {
	digest := sha256.New()
	readSource := func(path string) (map[string]any, error) {
		m, err := read(path)
		encoded, _ := json.Marshal(m)
		fmt.Fprintf(digest, "%s\x00%s\x00", path, encoded)
		return m, err
	}
	defer func() { out.Revision = hex.EncodeToString(digest.Sum(nil)) }()
	out = Summary{Mode: mode, Fields: []Field{}, Warnings: []string{"Local preview only. Codex applies administrator, cloud, account and host restrictions at launch; those are not fully observable here. Login-shell overrides and resumed-session state can also affect the result."}}
	vals := map[string]value{}
	fail := func(message string) {
		if out.Error == "" {
			out.Error = message
		}
	}
	load := func(path, kind string) map[string]any {
		if path == "" {
			return nil
		}
		m, err := readSource(path)
		if err != nil {
			fail(kind + " " + path + ": " + err.Error())
			return nil
		}
		for _, key := range keys {
			if v, ok := lookup(m, key); ok {
				vals[key] = value{v, kind + ": " + path}
			}
		}
		return m
	}
	load(i.System, "System config")
	user := load(filepath.Join(i.Codex, "config.toml"), "User config")
	paths := projectPaths(i.Dir)
	trust := ""
	trustPath := ""
	if projects, ok := user["projects"].(map[string]any); ok {
		for p := i.Dir; ; p = filepath.Dir(p) {
			if entry, ok := projects[p].(map[string]any); ok {
				if v, ok := entry["trust_level"].(string); ok {
					trust = v
					trustPath = p
					break
				}
			}
			if filepath.Dir(p) == p {
				break
			}
		}
	}
	for _, path := range paths {
		if path == filepath.Join(i.Codex, "config.toml") {
			continue
		}
		m, err := readSource(path)
		if err != nil {
			if trust == "trusted" {
				fail("Project config " + path + ": " + err.Error())
			} else {
				out.Warnings = append(out.Warnings, "Project config "+path+" could not be read and is not applied while trust is unverified: "+err.Error())
			}
			continue
		}
		if m == nil {
			continue
		}
		if trust != "trusted" {
			out.Warnings = append(out.Warnings, "Project config "+path+" is not applied in this preview: project trust is "+map[bool]string{true: "untrusted", false: "unknown"}[trust == "untrusted"]+". Codex decides whether to load it.")
			continue
		}
		for _, key := range keys {
			if v, ok := lookup(m, key); ok {
				vals[key] = value{v, "Trusted project config: " + path}
			}
		}
	}
	if trustPath != "" {
		out.Warnings = append(out.Warnings, "Local trust declaration: "+trust+" at "+trustPath+". Managed trust can differ.")
	}
	for k, allowed := range map[string][]string{"approvals_reviewer": {"user", "auto_review"}, "sandbox_mode": {"read-only", "workspace-write", "danger-full-access"}} {
		if v, ok := vals[k]; ok {
			str, valid := v.data.(string)
			if !valid || !slices.Contains(allowed, str) {
				fail("Unsupported " + k + " in " + v.source)
			}
		}
	}
	if v, ok := vals["approval_policy"]; ok {
		switch policy := v.data.(type) {
		case string:
			if policy != "on-request" && policy != "never" {
				fail("Unsupported approval_policy in " + v.source)
			}
		case map[string]any:
			if _, exists := policy["granular"]; !exists {
				fail("Unsupported approval_policy table in " + v.source)
			}
		default:
			fail("Unsupported approval_policy type in " + v.source)
		}
	}
	for _, key := range []string{"sandbox_workspace_write.exclude_slash_tmp", "sandbox_workspace_write.exclude_tmpdir_env_var", "features.guardian_approval"} {
		if v, ok := vals[key]; ok {
			if _, valid := v.data.(bool); !valid {
				fail(key + " must be true or false in " + v.source)
			}
		}
	}
	complex := false
	for _, k := range []string{"profile", "default_permissions", "permissions"} {
		if _, ok := vals[k]; ok {
			complex = true
			out.Warnings = append(out.Warnings, k+" is present in "+vals[k].source+"; profile-based permissions are not resolved by this preview.")
		}
	}
	if complex && mode != "configured" {
		fail("A permission/profile configuration is present. Use configured defaults and review the active profile in Codex before choosing an explicit legacy sandbox mode.")
	}
	if mode != "configured" && mode != "ask" && mode != "automatic" {
		fail("Unknown Codex permission choice")
	}
	// Explicit choices become CLI flags only. Native files and managed constraints
	// remain unchanged, and no approval bypass/full-access flag is available.
	if mode == "ask" || mode == "automatic" {
		reviewer := "user"
		if mode == "automatic" {
			reviewer = "auto_review"
		}
		vals["approvals_reviewer"] = value{reviewer, "Hivemind session launch flags"}
		vals["approval_policy"] = value{"on-request", "Hivemind session launch flags"}
		vals["sandbox_mode"] = value{"workspace-write", "Hivemind session launch flags"}
	}
	add := func(key, label, native string, fallback string) {
		f := Field{Key: key, Label: label, Value: fallback, Source: "Codex runtime default / unobserved layers", State: "unknown"}
		if v, ok := vals[native]; ok {
			f.Value = fmt.Sprint(v.data)
			if _, table := v.data.(map[string]any); table {
				f.Value = "Granular approval policy (categories configured in source)"
			}
			f.Source = v.source
			f.State = "configured"
			if strings.HasPrefix(v.source, "Hivemind") {
				f.State = "requested"
			}
			if complex && f.State != "requested" {
				f.Value = "Unknown with active profile; local value: " + f.Value
				f.State = "unknown"
			}
		}
		out.Fields = append(out.Fields, f)
	}
	add("reviewer", "Approval reviewer", "approvals_reviewer", "Unknown before launch (documented native default: user)")
	add("approval", "When review is requested", "approval_policy", "Unknown before launch; project trust and configuration apply")
	add("sandbox", "Sandbox", "sandbox_mode", "Unknown before launch; project trust and configuration apply")
	network := Field{Key: "network", Label: "Network", Value: "Unknown before launch", Source: "Codex runtime / host policy", State: "unknown"}
	if v, ok := vals["sandbox_workspace_write.network_access"]; ok {
		if enabled, ok := v.data.(bool); ok {
			network.Value = "disabled"
			if enabled {
				network.Value = "enabled"
			}
			network.Source = v.source
			network.State = "configured"
		} else {
			fail("sandbox_workspace_write.network_access must be true or false")
		}
	}
	sandbox := ""
	if v, ok := vals["sandbox_mode"]; ok {
		sandbox, _ = v.data.(string)
	}
	if sandbox != "workspace-write" || complex {
		network.Value = "Unknown for active sandbox; workspace-write setting: " + network.Value
		network.State = "unknown"
	}
	out.Fields = append(out.Fields, network)
	writable := Field{Key: "writable", Label: "Writable folders", Value: "Unknown before launch", Source: "Codex runtime / host policy", State: "unknown"}
	if sandbox == "workspace-write" && !complex {
		roots := []string{i.Dir}
		source := "Workspace directory selected in Hivemind"
		if v, ok := vals["sandbox_workspace_write.writable_roots"]; ok {
			extra, valid := stringsList(v.data)
			if !valid {
				fail("sandbox_workspace_write.writable_roots must be a list of paths")
			} else {
				roots = append(roots, extra...)
				source += "; additional roots: " + v.source
			}
		}
		for _, tmp := range []struct{ key, path string }{{"sandbox_workspace_write.exclude_slash_tmp", "/tmp"}, {"sandbox_workspace_write.exclude_tmpdir_env_var", "$TMPDIR (runtime value)"}} {
			if v, ok := vals[tmp.key]; ok && v.data == true {
				continue
			}
			roots = append(roots, tmp.path)
		}
		writable.Value = strings.Join(roots, " · ") + "; unobserved cloud roots, protected subpaths and host restrictions may change this list"
		writable.Source = source
		writable.State = "configured"
	}
	out.Fields = append(out.Fields, writable)
	for _, path := range i.Requirements {
		m, err := readSource(path)
		if err != nil {
			fail("Cannot inspect managed policy " + path + ": " + err.Error())
			continue
		}
		if m == nil {
			continue
		}
		out.Warnings = append(out.Warnings, "Managed source: "+path+". Known allowlists are checked; other requirements remain enforced by Codex.")
		if filepath.Base(path) == "managed_config.toml" && mode != "configured" {
			fail("Legacy managed configuration is present in " + path + "; use configured defaults because its effective constraints cannot be resolved here")
		}
		for _, pair := range []struct{ allowed, key string }{{"allowed_approvals_reviewers", "approvals_reviewer"}, {"allowed_approval_policies", "approval_policy"}, {"allowed_sandbox_modes", "sandbox_mode"}} {
			raw, exists := m[pair.allowed]
			if !exists {
				continue
			}
			allowed, ok := stringsList(raw)
			if !ok {
				fail("Unsupported managed " + pair.allowed + " in " + path)
				continue
			}
			if selected, exists := vals[pair.key]; exists {
				if str, ok := selected.data.(string); ok && !slices.Contains(allowed, str) {
					fail(pair.key + "=" + str + " conflicts with " + pair.allowed + " in " + path)
				}
			}
		}
		if blocked, ok := lookup(m, "features.guardian_approval"); ok && blocked == false && mode == "automatic" {
			fail("Automatic review is disabled by managed policy " + path)
		}
		if _, ok := m["allowed_permission_profiles"]; ok && mode != "configured" {
			fail("Managed permission profiles are present in " + path + "; use configured defaults and review the allowed profile in Codex")
		}
	}
	if enabled, ok := vals["features.guardian_approval"]; ok && enabled.data == false && mode == "automatic" {
		fail("Automatic review is disabled in " + enabled.source)
	}
	out.Fields = append(out.Fields, Field{Key: "host", Label: "Administrator and host policy", Value: "Unknown in full; enforced by Codex at launch", Source: "Managed/cloud policy, login environment and OS sandbox", State: "unknown"})
	return out
}
