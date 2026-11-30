package approvals

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Detect duplicate keys instead of silently picking one policy interpretation.
func object(text string) (map[string]json.RawMessage, error) {
	if !json.Valid([]byte(text)) {
		return nil, errors.New("Malformed JSON")
	}
	d := json.NewDecoder(strings.NewReader(text))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return nil, errors.New("Expected a JSON object")
	}
	m := map[string]json.RawMessage{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, err
		}
		name, ok := key.(string)
		if !ok {
			return nil, errors.New("Expected an object key")
		}
		if _, exists := m[name]; exists {
			return nil, fmt.Errorf("Ambiguous JSON: duplicate key %q", name)
		}
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return nil, err
		}
		m[name] = raw
	}
	return m, nil
}
func stringsValue(raw json.RawMessage) ([]string, error) {
	var values []string
	if string(raw) == "null" {
		return nil, errors.New("expected an array of strings, found null")
	}
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, errors.New("expected an array of strings")
	}
	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			return nil, errors.New("empty permission pattern")
		}
	}
	return values, nil
}
func decisionText(decision string) string {
	switch decision {
	case "allow":
		return "Requests permission to run without an individual approval."
	case "ask":
		return "Requests approval before a matching action."
	default:
		return "Requests that matching actions be blocked."
	}
}
func parsePermissions(s *Source) error {
	m, err := object(s.Text)
	if err != nil {
		return err
	}
	s.Message = "Only permissions.allow, permissions.ask and permissions.deny are interpreted. Other keys remain in the source. Deny takes priority over Ask, then Allow. No effective session decision is calculated."
	raw, ok := m["permissions"]
	if !ok {
		return nil
	}
	permissions, err := object(string(raw))
	if err != nil {
		return fmt.Errorf("permissions: %w", err)
	}
	for _, d := range []string{"deny", "ask", "allow"} {
		raw, ok := permissions[d]
		if !ok {
			continue
		}
		values, err := stringsValue(raw)
		if err != nil {
			return fmt.Errorf("permissions.%s: %w", d, err)
		}
		for n, p := range values {
			explanation := decisionText(d)
			if p == "Bash" || p == "Bash(*)" || p == "Shell" || p == "Shell(*)" {
				explanation += " Covers all shell commands, including interpreters and repository scripts."
			} else if strings.HasPrefix(p, "Bash(") || strings.HasPrefix(p, "Shell(") || strings.HasPrefix(p, "PowerShell(") {
				explanation += " Shell command pattern; the agent handles wildcards, command parsing and compound commands."
			} else {
				explanation += " Tool permission pattern, which may cover non-command actions; interpreted by the agent."
			}
			s.Rules = append(s.Rules, Rule{Pattern: p, Decision: d, NativeDecision: d, Explanation: explanation, Locator: fmt.Sprintf("permissions.%s[%d]", d, n)})
		}
	}
	for _, key := range []string{"defaultMode", "disableBypassPermissionsMode", "allowManagedPermissionRulesOnly"} {
		if v, ok := permissions[key]; ok {
			s.Context = append(s.Context, Context{Key: "permissions." + key, Value: string(v)})
		}
	}
	if s.Agent == "claude" {
		if v, ok := m["allowManagedPermissionRulesOnly"]; ok {
			s.Context = append(s.Context, Context{Key: "allowManagedPermissionRulesOnly", Value: string(v)})
		}
	}
	if s.Agent == "copilot" {
		s.Message = "Managed permission lists: Deny precedes Ask, then Allow. Multiple managed Allow lists intersect. This file is a policy source, not proof that the host accepted it; ownership checks and remote policy are not evaluated."
	}
	return nil
}

// parseGemini reads agy's settings.json: permissions.allow, .ask and .deny,
// lists of patterns such as command(gh pr list), read_file(<path>),
// write_file(<path>), mcp(<server>/<tool>) and read_url(<domain>).
func parseGemini(s *Source) error {
	m, err := object(s.Text)
	if err != nil {
		return fmt.Errorf("Settings JSON is malformed or uses comments or trailing commas, which Hivemind does not read: %w", err)
	}
	s.Message = "Only permissions.allow, permissions.ask and permissions.deny are interpreted. Hivemind does not edit them; change them in agy with /permissions. Project rules agy keeps in ~/.gemini/config/projects take precedence and are not shown. No effective session decision is calculated."
	raw, ok := m["permissions"]
	if !ok {
		return nil
	}
	permissions, err := object(string(raw))
	if err != nil {
		return fmt.Errorf("permissions: %w", err)
	}
	for _, d := range []string{"deny", "ask", "allow"} {
		raw, ok := permissions[d]
		if !ok {
			continue
		}
		values, err := stringsValue(raw)
		if err != nil {
			return fmt.Errorf("permissions.%s: %w", d, err)
		}
		for n, p := range values {
			explanation := decisionText(d)
			switch {
			case p == "command(*)":
				explanation += " Covers all shell commands, including interpreters and repository scripts."
			case strings.HasPrefix(p, "command("):
				explanation += " Command prefix; agy matches the binary and subcommand."
			default:
				explanation += " Tool permission pattern (files, URLs or MCP tools); interpreted by agy."
			}
			s.Rules = append(s.Rules, Rule{Pattern: p, Decision: d, NativeDecision: d, Explanation: explanation, Locator: fmt.Sprintf("permissions.%s[%d]", d, n)})
		}
	}
	return nil
}

func parseTOML(s *Source) error {
	var m map[string]any
	if err := toml.Unmarshal([]byte(s.Text), &m); err != nil {
		return fmt.Errorf("Malformed TOML: %w", err)
	}
	s.Message = "Configuration context, not command rules. Profiles, trust and permission tables remain in the source; their effective values are not evaluated."
	for _, key := range []string{"approval_policy", "sandbox_mode", "approvals_reviewer", "profile", "allowed_approval_policies", "allowed_sandbox_modes"} {
		if v, ok := m[key]; ok {
			b, _ := json.Marshal(v)
			s.Context = append(s.Context, Context{Key: key, Value: string(b)})
		}
	}
	if s.Format == "requirements" {
		s.Status = "unsupported"
		s.Message = "Managed TOML source. Requirements and embedded rule tables are not interpreted by this view; they may constrain or override local permissions."
	}
	return nil
}
func parseCopilotSettings(s *Source) error {
	m, err := object(s.Text)
	if err != nil {
		return fmt.Errorf("Settings JSON is malformed or uses unsupported JSONC syntax: %w", err)
	}
	s.Message = "Settings context only. Saved command decisions live in permissions-config.json. Unknown keys and JSONC are available as source; no command decisions are inferred here."
	for _, key := range []string{"defaultPermissionMode", "permissions", "sandbox", "allowedUrls", "deniedUrls"} {
		if v, ok := m[key]; ok {
			s.Context = append(s.Context, Context{Key: key, Value: string(v)})
		}
	}
	return nil
}
func parseCopilot(s *Source, scope string) error {
	m, err := object(s.Text)
	if err != nil {
		return err
	}
	s.Message = "Saved project approvals only support Allow. Deny and Ask may come from launch flags or managed policy. Directory and non-command approvals remain in the source."
	raw, ok := m["locations"]
	if !ok {
		s.Status = "unsupported"
		s.Message = "No recognized locations object. No saved command decisions were inferred; inspect the source."
		return nil
	}
	locations, err := object(string(raw))
	if err != nil {
		return fmt.Errorf("locations: %w", err)
	}
	keys := make([]string, 0, len(locations))
	for k := range locations {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	root := scope
	if scope != "global" {
		root = permissionRoot(scope)
	}
	unknown := false
	for _, project := range keys {
		if !filepath.IsAbs(project) {
			return errors.New("Copilot location keys must be absolute paths")
		}
		entry, err := object(string(locations[project]))
		if err != nil {
			return fmt.Errorf("location %q: %w", project, err)
		}
		if scope != "global" && filepath.Clean(project) != root {
			continue
		}
		raw, ok := entry["tool_approvals"]
		if !ok {
			continue
		}
		var approvals []json.RawMessage
		if string(raw) == "null" {
			return errors.New("tool_approvals must be an array")
		}
		if err := json.Unmarshal(raw, &approvals); err != nil {
			return errors.New("tool_approvals must be an array of objects")
		}
		for n, rawApproval := range approvals {
			a, err := object(string(rawApproval))
			if err != nil {
				return err
			}
			var kind string
			if err := json.Unmarshal(a["kind"], &kind); err != nil {
				return errors.New("tool_approvals entry requires a kind")
			}
			if kind != "commands" {
				unknown = true
				continue
			}
			raw, ok := a["commandIdentifiers"]
			if !ok {
				return errors.New("commands approval is missing commandIdentifiers")
			}
			// Extra fields might constrain a future format; never discard their meaning.
			if len(a) != 2 {
				unknown = true
				continue
			}
			ids, err := stringsValue(raw)
			if err != nil {
				return err
			}
			for j, p := range ids {
				explanation := "Allows this literal command identifier for the named project location. General wildcards and regular expressions are not supported."
				if strings.HasSuffix(p, ":*") {
					explanation = "Allows the command stem " + strings.TrimSuffix(p, ":*") + " alone or followed by a space and arguments for the named project location."
				}
				s.Rules = append(s.Rules, Rule{Pattern: p, Decision: "allow", NativeDecision: "allow", Explanation: explanation, Project: project, Locator: fmt.Sprintf("locations[%q].tool_approvals[%d].commandIdentifiers[%d]", project, n, j)})
			}
		}
	}
	if unknown {
		s.Message += " Unrecognized or non-command approval entries were left uninterpreted; inspect the source."
	}
	if scope != "global" {
		s.Message += " Showing the saved location " + root + " only. Other locations remain in the source."
	}
	return nil
}

// Resolve the normal Git root (including a linked worktree's common root)
// without invoking Git, hooks, shells or an agent. Unusual layouts remain
// explicitly subject to the agent's own location matching.
func permissionRoot(dir string) string {
	if p, err := filepath.EvalSymlinks(dir); err == nil {
		dir = p
	}
	for p := dir; ; p = filepath.Dir(p) {
		git := filepath.Join(p, ".git")
		if st, err := os.Stat(git); err == nil {
			if st.IsDir() {
				return p
			}
			if b, err := readFile(git); err == nil && strings.HasPrefix(string(b), "gitdir: ") {
				gd := strings.TrimSpace(strings.TrimPrefix(string(b), "gitdir: "))
				if !filepath.IsAbs(gd) {
					gd = filepath.Join(p, gd)
				}
				if b, err := readFile(filepath.Join(gd, "commondir")); err == nil {
					common := strings.TrimSpace(string(b))
					if !filepath.IsAbs(common) {
						common = filepath.Join(gd, common)
					}
					if filepath.Base(filepath.Clean(common)) == ".git" {
						return filepath.Dir(filepath.Clean(common))
					}
				}
				return p
			}
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	return dir
}
