package knowledge

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var modelName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,127}$`)
var skillName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$`)
var projectFacts = regexp.MustCompile("(?im)(/home/|/Users/|[A-Z]:\\\\|(?:^|[ `])(?:npm run|pnpm |yarn |go test|cargo test|make test)|(?:this|the|our) (?:project|repository|repo) (?:uses|is|has)|(?:src|internal|frontend)/[a-zA-Z])")
var personalPath = regexp.MustCompile(`(/home/|/Users/|[A-Z]:\\)`)
var scalarLiteral = regexp.MustCompile(`(?i)^(true|false|null|~|yes|no|on|off|[-+]?[0-9][0-9.eE+-]*)$`)
var resourceMention = regexp.MustCompile("`((?:references|scripts|assets)/[^`\\n]+)`")
var vendorTool = regexp.MustCompile(`(?i)(mcp__|functions\.[a-z_]+|\b(?:Bash|Read|Write|Edit)\(|\b(?:TaskCreate|TodoWrite|AskUserQuestion)\b)`)

func validateProposal(j *proposalJob, body string) ProposalReview {
	v := ProposalReview{Text: body, Errors: []string{}, Warnings: []string{}}
	if strings.TrimSpace(body) == "" || len(body) > maxProposalText || !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		v.Errors = append(v.Errors, "Use nonempty UTF-8 Markdown up to 48 KiB, without NUL characters.")
		return v
	}
	if j.Scope == "global" && ((j.Kind == "instructions" && projectFacts.MatchString(body)) || personalPath.MatchString(body)) {
		v.Errors = append(v.Errors, "Project paths, build commands or repository facts belong in project scope. Remove them from this global draft.")
	}
	if j.Kind == "skill" {
		validateSkill(j, body, &v)
	} else {
		v.Warnings = append(v.Warnings, "Check scope and meaning: automated checks cannot prove that every rule is general or resolve every semantic conflict.")
	}
	if vendorTool.MatchString(body) {
		v.Errors = append(v.Errors, "Agent-specific tool names are not portable across "+everyAgent()+". Describe the operation without vendor tool names.")
	}
	// Exact duplicates and simple opposing rules supplement the agent's semantic
	// review. Keep these advisory: a source-to-target copy is expected under sync.
	type occurrence struct {
		path, line string
		negative   bool
	}
	contextRules := map[string][]occurrence{}
	for _, d := range j.context {
		seen := map[string]bool{}
		for _, line := range strings.Split(d.Text, "\n") {
			key, negative := ruleKey(line)
			if key != "" && !seen[key] && len(contextRules[key]) < 40 {
				contextRules[key] = append(contextRules[key], occurrence{d.Path, strings.TrimSpace(line), negative})
				seen[key] = true
			}
		}
	}
	rules := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		key, negative := ruleKey(line)
		if key == "" {
			continue
		}
		marker := fmt.Sprint(negative)
		if prev, ok := rules[key]; ok {
			label := "Duplicated rule in draft"
			if prev != marker {
				label = "Conflicting rules in draft"
			}
			v.Warnings = append(v.Warnings, label+": "+strings.TrimSpace(line))
		}
		rules[key] = marker
		for _, old := range contextRules[key] {
			label := "Repeated rule"
			if old.negative != negative {
				label = "Potentially conflicting rule"
			}
			v.Warnings = append(v.Warnings, fmt.Sprintf("%s in %s: %s. Consolidate instructions in the shared source, then review adoption/sync; do not add another competing file.", label, old.path, old.line))
			if len(v.Warnings) > 40 {
				break
			}
		}
		if len(v.Warnings) > 40 {
			v.Warnings = append(v.Warnings, "Further overlaps omitted; review the context files.")
			break
		}
	}
	return v
}
func ruleKey(line string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(line))
	if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, "---") {
		return "", false
	}
	s = strings.Trim(s, "-*0123456789. \t")
	negative := false
	words := strings.Fields(s)
	kept := []string{}
	for _, w := range words {
		w = strings.Trim(w, ".,;:!`")
		if slices.Contains([]string{"never", "not", "don't", "avoid"}, w) {
			negative = true
			continue
		}
		if slices.Contains([]string{"always", "do", "must", "should", "please"}, w) {
			continue
		}
		kept = append(kept, w)
	}
	if len(kept) < 3 {
		return "", false
	}
	return strings.Join(kept, " "), negative
}
func validateSkill(j *proposalJob, body string, v *ProposalReview) {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		v.Errors = append(v.Errors, "SKILL.md must start with YAML front matter containing name and description.")
		return
	}
	head, rest, ok := strings.Cut(normalized[4:], "\n---\n")
	if !ok || strings.TrimSpace(rest) == "" {
		v.Errors = append(v.Errors, "Close the YAML front matter with --- and include a workflow body.")
		return
	}
	fields := map[string]string{}
	for _, line := range strings.Split(head, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		k, val, found := strings.Cut(line, ":")
		if !found || (k != "name" && k != "description") {
			v.Errors = append(v.Errors, "Portable proposals support only single-line name and description metadata. Remove unsupported agent-specific fields.")
			continue
		}
		if _, exists := fields[k]; exists {
			v.Errors = append(v.Errors, "Duplicate metadata field: "+k)
		}
		val = strings.TrimSpace(val)
		switch {
		case strings.HasPrefix(val, `"`):
			var decoded string
			if json.Unmarshal([]byte(val), &decoded) != nil {
				v.Errors = append(v.Errors, "Invalid quoted metadata: "+k)
			} else {
				val = decoded
			}
		case strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'") && len(val) >= 2:
			val = strings.ReplaceAll(val[1:len(val)-1], "''", "'")
		default:
			if scalarLiteral.MatchString(val) || strings.Contains(val, ": ") || strings.Contains(val, " #") || strings.ContainsAny(val, "\n\r{}[]&*!|>\"'") {
				v.Errors = append(v.Errors, "Quote metadata as a single-line string: "+k)
			}
		}
		fields[k] = val
	}
	name := fields["name"]
	if !skillName.MatchString(name) || strings.Contains(name, "--") || name != filepath.Base(filepath.Dir(j.Base.Path)) {
		v.Errors = append(v.Errors, "Skill name must match its folder and use 1–64 lowercase letters, digits and single hyphens.")
	}
	if d := fields["description"]; strings.TrimSpace(d) == "" || len(d) > 1024 || strings.ContainsAny(d, "\r\n") {
		v.Errors = append(v.Errors, "Provide a single-line description (1–1024 bytes) explaining when to use the skill.")
	}
	root := filepath.Dir(j.Base.Path)
	checked := map[string]bool{}
	check := func(ref string) {
		if checked[ref] {
			return
		}
		checked[ref] = true
		u, err := url.Parse(ref)
		if err != nil {
			v.Errors = append(v.Errors, "Invalid reference: "+ref)
			return
		}
		if u.Scheme == "https" || u.Scheme == "http" {
			return
		}
		if u.Scheme != "" || u.Host != "" {
			v.Errors = append(v.Errors, "Unsupported reference: "+ref)
			return
		}
		if u.Path == "" {
			return
		}
		path := filepath.Join(root, filepath.FromSlash(u.Path))
		if filepath.IsAbs(u.Path) || !proposalWithin(root, path) {
			v.Errors = append(v.Errors, "Reference escapes the skill: "+ref)
			return
		}
		st, err := os.Stat(path)
		if err != nil || !st.Mode().IsRegular() {
			v.Errors = append(v.Errors, "Missing supporting file: "+ref+". This proposal edits SKILL.md only.")
		}
	}
	tree := goldmark.DefaultParser().Parse(text.NewReader([]byte(rest)))
	_ = ast.Walk(tree, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch n := n.(type) {
			case *ast.Link:
				check(string(n.Destination))
			case *ast.Image:
				check(string(n.Destination))
			}
		}
		return ast.WalkContinue, nil
	})
	for _, m := range resourceMention.FindAllStringSubmatch(rest, -1) {
		check(m[1])
	}
	v.Warnings = append(v.Warnings, "Portable metadata checked for "+everyAgent()+". Verify workflow tool availability before sharing; CLI and hosted surfaces can differ.")
}
