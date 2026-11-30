package knowledgebundle

import (
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Roots are explicit local paths. They are never serialized in the manifest.
type Roots struct{ Home, Project, Vault string }

var inlinePath = regexp.MustCompile("`([^`\\n]+)`")
var markdownPath = regexp.MustCompile(`\]\(([^\n)]+)\)`)

type replacement struct{ from, to string }

func replacements(r Roots, restore bool) []replacement {
	pairs := []replacement{{r.Vault, "{{HIVEMIND_VAULT}}"}, {r.Project, "{{HIVEMIND_PROJECT}}"}, {r.Home, "{{HIVEMIND_HOME}}"}}
	out := []replacement{}
	for _, p := range pairs {
		if p.from == "" {
			continue
		}
		p.from = filepath.Clean(p.from)
		if restore {
			p.from, p.to = p.to, p.from
		}
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b replacement) int { return len(b.from) - len(a.from) })
	return out
}
func replacePath(s string, pairs []replacement) string {
	angle := strings.HasPrefix(s, "<") && strings.HasSuffix(s, ">")
	if angle {
		s = s[1 : len(s)-1]
	}
	for _, p := range pairs {
		if s == p.from || strings.HasPrefix(s, p.from+"/") || strings.HasPrefix(s, p.from+"#") {
			s = p.to + strings.TrimPrefix(s, p.from)
			break
		}
	}
	if angle {
		return "<" + s + ">"
	}
	return s
}

// RemapMarkdown changes only Markdown link destinations and standalone inline
// code paths outside fenced code. Commands/scripts/unrelated prose are never
// rewritten. Unresolved old-root references require manual review, not guessing.
func RemapMarkdown(text string, roots Roots, restore bool) (string, error) {
	pairs := replacements(roots, restore)
	if !restore && strings.Contains(text, "{{HIVEMIND_") {
		return "", errors.New("reserved portable path marker already present")
	}
	lines := strings.SplitAfter(text, "\n")
	fence := ""
	for n, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			marker := trimmed[:3]
			if fence == "" {
				fence = marker
			} else if fence == marker {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if strings.Contains(line, "``") {
			continue
		}
		links := func(chunk string) string {
			return markdownPath.ReplaceAllStringFunc(chunk, func(match string) string {
				target := match[2 : len(match)-1]
				return "](" + replacePath(target, pairs) + ")"
			})
		}
		var mapped strings.Builder
		previous := 0
		for _, span := range inlinePath.FindAllStringIndex(line, -1) {
			mapped.WriteString(links(line[previous:span[0]]))
			mapped.WriteString("`" + replacePath(line[span[0]+1:span[1]-1], pairs) + "`")
			previous = span[1]
		}
		mapped.WriteString(links(line[previous:]))
		line = mapped.String()
		lines[n] = line
	}
	out := strings.Join(lines, "")
	for _, p := range pairs {
		if strings.Contains(out, p.from) {
			return "", errors.New("an absolute machine path occurs outside supported Markdown path references")
		}
	}
	if restore && strings.Contains(out, "{{HIVEMIND_") {
		return "", errors.New("bundle needs a missing path mapping")
	}
	return out, nil
}
func HasMachinePath(text string, roots Roots) bool {
	for _, p := range replacements(roots, false) {
		if strings.Contains(text, p.from) {
			return true
		}
	}
	return false
}

// ExcludedName is deliberately conservative for portable knowledge roots.
func ExcludedName(name string) bool {
	for _, part := range strings.Split(strings.ToLower(name), "/") {
		if strings.HasPrefix(part, ".") {
			return true
		}
		switch part {
		case "node_modules", "__pycache__", "cache", "caches", "plugins", "sessions", "conversations", "credentials", "credentials.json", "auth.json", "permissions-config.json", "id_rsa", "id_ed25519", "id_ecdsa", "secrets", "secrets.json", "token.json", "tokens.json":
			return true
		}
		for _, suffix := range []string{".pem", ".key", ".p12", ".pfx", ".rules"} {
			if strings.HasSuffix(part, suffix) {
				return true
			}
		}
	}
	return false
}
