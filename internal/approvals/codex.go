package approvals

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// A deliberately small, non-evaluating reader for literal prefix_rule calls.
// Variables, expressions, other functions and future fields fall back to source.
// Never execute Starlark (or a repository binary) to inspect a configuration.
type token struct {
	kind, value string
	start, end  int
}
type reader struct {
	text string
	at   int
	tok  token
	err  error
}

func (r *reader) next() {
	for r.at < len(r.text) {
		c := r.text[r.at]
		if c == '#' {
			for r.at < len(r.text) && r.text[r.at] != '\n' {
				r.at++
			}
			continue
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			r.at++
			continue
		}
		break
	}
	start := r.at
	if start == len(r.text) {
		r.tok = token{kind: "eof", start: start, end: start}
		return
	}
	c := r.text[r.at]
	r.at++
	if c == '"' || c == '\'' {
		var b strings.Builder
		for r.at < len(r.text) && r.text[r.at] != c {
			ch, _, tail, err := strconv.UnquoteChar(r.text[r.at:], c)
			if err != nil || r.text[r.at] == '\n' || r.text[r.at] == '\r' {
				r.err = fmt.Errorf("unsupported string at byte %d", start)
				r.tok = token{kind: "error"}
				return
			}
			r.at = len(r.text) - len(tail)
			b.WriteRune(ch)
		}
		if r.at == len(r.text) {
			r.err = fmt.Errorf("unterminated string at byte %d", start)
			r.tok = token{kind: "error"}
			return
		}
		r.at++
		r.tok = token{kind: "string", value: b.String(), start: start, end: r.at}
		return
	}
	if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
		for r.at < len(r.text) && (unicode.IsLetter(rune(r.text[r.at])) || r.text[r.at] == '_' || r.text[r.at] >= '0' && r.text[r.at] <= '9') {
			r.at++
		}
		r.tok = token{kind: "id", value: r.text[start:r.at], start: start, end: r.at}
		return
	}
	r.tok = token{kind: string(c), start: start, end: r.at}
}
func (r *reader) take(kind string) bool {
	if r.tok.kind != kind {
		return false
	}
	r.next()
	return true
}
func (r *reader) literal(depth int) (any, bool) {
	if depth > 3 {
		return nil, false
	}
	if r.tok.kind == "string" {
		v := r.tok.value
		r.next()
		return v, true
	}
	if !r.take("[") {
		return nil, false
	}
	list := []any{}
	for r.tok.kind != "]" {
		v, ok := r.literal(depth + 1)
		if !ok {
			return nil, false
		}
		list = append(list, v)
		if !r.take(",") {
			break
		}
	}
	if !r.take("]") {
		return nil, false
	}
	return list, true
}
func parseCodex(s *Source) error {
	r := reader{text: s.Text}
	r.next()
	for r.tok.kind != "eof" {
		line := strings.Count(s.Text[:r.tok.start], "\n") + 1
		bad := func() error {
			return fmt.Errorf("unsupported or malformed Codex syntax near line %d (only literal prefix_rule calls are understood)", line)
		}
		// Top-level calls must begin a statement, not be adjacent expressions or
		// an indented body whose controlling statement we did not interpret.
		if r.tok.start != strings.LastIndex(s.Text[:r.tok.start], "\n")+1 {
			return bad()
		}
		if r.tok.kind != "id" || r.tok.value != "prefix_rule" {
			return bad()
		}
		r.next()
		if !r.take("(") {
			return bad()
		}
		fields := map[string]any{}
		pattern := ""
		for r.tok.kind != ")" {
			if r.tok.kind != "id" {
				return bad()
			}
			key := r.tok.value
			r.next()
			if _, exists := fields[key]; exists {
				return bad()
			}
			switch key {
			case "pattern", "decision", "justification", "match", "not_match":
			default:
				return bad()
			}
			if !r.take("=") {
				return bad()
			}
			start := r.tok.start
			value, ok := r.literal(0)
			if !ok || r.err != nil {
				return bad()
			}
			fields[key] = value
			if key == "pattern" {
				pattern = strings.TrimSpace(s.Text[start:r.tok.start])
			}
			if !r.take(",") {
				break
			}
		}
		if !r.take(")") {
			return bad()
		}
		parts, ok := fields["pattern"].([]any)
		if !ok || len(parts) == 0 {
			return bad()
		}
		for _, part := range parts {
			switch p := part.(type) {
			case string:
				if p == "" {
					return bad()
				}
			case []any:
				if len(p) == 0 {
					return bad()
				}
				for _, v := range p {
					if str, ok := v.(string); !ok || str == "" {
						return bad()
					}
				}
			default:
				return bad()
			}
		}
		native := "allow"
		if v, exists := fields["decision"]; exists {
			var ok bool
			native, ok = v.(string)
			if !ok {
				return bad()
			}
		}
		decision := map[string]string{"allow": "allow", "prompt": "ask", "forbidden": "deny"}[native]
		if decision == "" {
			return bad()
		}
		for _, key := range []string{"match", "not_match"} {
			if v, exists := fields[key]; exists {
				a, ok := v.([]any)
				if !ok {
					return bad()
				}
				for _, v := range a {
					if _, ok := v.(string); !ok {
						return bad()
					}
				}
			}
		}
		explanation := decisionText(decision) + " Matches leading command arguments exactly; nested lists are alternatives for one argument. Additional arguments are allowed by this prefix."
		if v, exists := fields["justification"]; exists {
			reason, ok := v.(string)
			if !ok || reason == "" {
				return bad()
			}
			explanation += " Stated reason: " + reason
		}
		s.Rules = append(s.Rules, Rule{Pattern: pattern, Decision: decision, NativeDecision: native, Explanation: explanation, Locator: fmt.Sprintf("line %d", line)})
	}
	if r.err != nil {
		return r.err
	}
	s.Message = "Literal command prefixes. The most restrictive matching decision wins: Deny (forbidden), Ask (prompt), then Allow. Inline examples and actual command matches are not evaluated here."
	return nil
}
