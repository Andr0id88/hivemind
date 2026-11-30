// Package prompts is the saved prompts: Markdown files in a folder of the
// user's (often their dotfiles), each with a little front matter and a body
// that may have named blanks, {{name}} or {{name=default}}, filled in when
// the prompt is used.
package prompts

import (
	"regexp"
	"slices"
	"strings"
)

// Blank is one named blank, as the fill-in form asks for it.
type Blank struct {
	Name    string `json:"name"`
	Default string `json:"default"`
}

// blankRE finds {{...}} with no braces inside; group 1 is a "\" (an escape)
// or a "$" (a GitHub Actions expression), which make it text.
var (
	blankRE = regexp.MustCompile(`(\\|\$)?\{\{([^{}]*)\}\}`)
	nameRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_ -]{0,39}$`)
)

// parseBlank is the blank inside the braces, or false when it is text. A
// blank sits tight against its braces: {{ end }}, {{- if }} and {{ .Name }}
// are template code (Go, Helm, Jinja), and stay as written.
func parseBlank(inner string) (Blank, bool) {
	if inner == "" || strings.ContainsRune(" \t\r\n", rune(inner[0])) || strings.ContainsRune(" \t\r\n", rune(inner[len(inner)-1])) {
		return Blank{}, false
	}
	name, def, _ := strings.Cut(inner, "=")
	name = strings.TrimSpace(name)
	if !nameRE.MatchString(name) {
		return Blank{}, false
	}
	return Blank{Name: name, Default: strings.TrimSpace(def)}, true
}

// Blanks is each blank in text once, in the order of first appearance, with
// the first default any of its appearances gives.
func Blanks(text string) []Blank {
	var out []Blank
	for _, m := range blankRE.FindAllStringSubmatch(text, -1) {
		if m[1] != "" {
			continue
		}
		b, ok := parseBlank(m[2])
		if !ok {
			continue
		}
		i := slices.IndexFunc(out, func(x Blank) bool { return x.Name == b.Name })
		switch {
		case i < 0:
			out = append(out, b)
		case out[i].Default == "":
			out[i].Default = b.Default
		}
	}
	return out
}

// Fill puts values into the blanks: a value, else the blank's default, else
// nothing, and then its name is in empty. Text that is not a blank stays as
// written; an escaped \{{x}} loses its backslash.
func Fill(text string, values map[string]string) (string, []string) {
	defaults := map[string]string{}
	for _, b := range Blanks(text) {
		defaults[b.Name] = b.Default
	}
	var empty []string
	out := blankRE.ReplaceAllStringFunc(text, func(s string) string {
		m := blankRE.FindStringSubmatch(s)
		switch m[1] {
		case `\`:
			return s[1:]
		case "$":
			return s
		}
		b, ok := parseBlank(m[2])
		if !ok {
			return s
		}
		v := strings.TrimSpace(values[b.Name])
		if v == "" {
			v = defaults[b.Name]
		}
		if v == "" && !slices.Contains(empty, b.Name) {
			empty = append(empty, b.Name)
		}
		return v
	})
	return out, empty
}

// TemplateTokens keeps exact template syntax, including escaped blanks and
// other engines' expressions. Wording proposals must not rewrite these tokens.
func TemplateTokens(text string) []string {
	tokens := blankRE.FindAllString(text, -1)
	// Keep unmatched delimiters too: otherwise a proposal could introduce a
	// malformed {{placeholder without changing the recognized token list.
	rest := blankRE.ReplaceAllString(text, "")
	for _, delimiter := range []string{"{{", "}}"} {
		for range strings.Count(rest, delimiter) {
			tokens = append(tokens, delimiter)
		}
	}
	return tokens
}
