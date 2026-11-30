package approvals

import (
	"errors"
	"fmt"
	"strings"
)

type EditOperation struct {
	Kind     string `json:"kind"`
	Locator  string `json:"locator"`
	Pattern  string `json:"pattern"`
	Decision string `json:"decision"`
}

func editText(format, text, location string, op EditOperation) (string, error) {
	if op.Kind != "add" && op.Kind != "edit" && op.Kind != "remove" {
		return "", errors.New("choose add, edit or remove")
	}
	if op.Kind != "remove" {
		if op.Decision != "allow" && op.Decision != "ask" && op.Decision != "deny" {
			return "", errors.New("choose Allow, Ask or Deny")
		}
		if strings.TrimSpace(op.Pattern) == "" || len(op.Pattern) > 4096 || strings.ContainsRune(op.Pattern, 0) || (format != "codex" && strings.ContainsAny(op.Pattern, "\r\n")) {
			return "", errors.New("provide a single-line command pattern up to 4096 bytes")
		}
	}
	var out string
	var err error
	switch format {
	case "claude":
		out, err = editClaude(text, op)
	case "copilot":
		out, err = editCopilot(text, location, op)
	case "codex":
		out, err = editCodex(text, op)
	default:
		return "", errors.New("this format remains read-only")
	}
	if len(out) > maxBytes {
		return "", errors.New("edited policy exceeds 256 KiB")
	}
	return out, err
}

type literalSpan struct {
	start, end    int
	fields        map[string][2]int
	callEnd       int
	trailingComma bool
}

func codexSpans(text string) ([]literalSpan, error) {
	source := Source{Text: text}
	if err := parseCodex(&source); err != nil {
		return nil, err
	}
	r := reader{text: text}
	r.next()
	var spans []literalSpan
	for r.tok.kind != "eof" {
		span := literalSpan{start: r.tok.start, fields: map[string][2]int{}}
		r.next()
		r.take("(")
		for r.tok.kind != ")" {
			key := r.tok.value
			r.next()
			r.take("=")
			start := r.tok.start
			// Walk the validated literal's tokens to retain its exact closing offset,
			// excluding trailing comments skipped by the inspector's lexer.
			end := r.tok.end
			if r.tok.kind == "[" {
				depth := 0
				for {
					if r.tok.kind == "[" {
						depth++
					}
					if r.tok.kind == "]" {
						depth--
					}
					end = r.tok.end
					r.next()
					if depth == 0 {
						break
					}
				}
			} else {
				r.next()
			}
			span.fields[key] = [2]int{start, end}
			span.trailingComma = r.take(",")
			if !span.trailingComma {
				break
			}
		}
		span.callEnd = r.tok.start
		span.end = r.tok.end
		r.next()
		spans = append(spans, span)
	}
	return spans, nil
}
func editCodex(text string, op EditOperation) (string, error) {
	spans, err := codexSpans(text)
	if err != nil {
		return "", err
	}
	native := map[string]string{"allow": "allow", "ask": "prompt", "deny": "forbidden"}[op.Decision]
	rule := "prefix_rule(pattern = " + op.Pattern + ", decision = " + encode(native) + ")"
	if op.Kind != "remove" {
		r := reader{text: op.Pattern}
		r.next()
		_, ok := r.literal(0)
		if !ok || r.err != nil || r.tok.kind != "eof" {
			return "", errors.New("pattern must be one literal argument list")
		}
		s := Source{Text: rule}
		if err = parseCodex(&s); err != nil {
			return "", errors.New("use a literal argument list, for example [\"npm\", \"test\"]")
		}
	}
	if op.Kind == "add" {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		return text + rule + "\n", nil
	}
	for _, span := range spans {
		locator := fmt.Sprintf("line %d", strings.Count(text[:span.start], "\n")+1)
		if locator != op.Locator {
			continue
		}
		if op.Kind == "remove" {
			old := text[span.start:span.end]
			return text[:span.start] + "# " + strings.ReplaceAll(old, "\n", "\n# ") + text[span.end:], nil
		}
		pattern := span.fields["pattern"]
		old := text[pattern[0]:pattern[1]]
		if old != op.Pattern {
			if strings.Contains(old, "#") || span.fields["match"] != [2]int{} || span.fields["not_match"] != [2]int{} {
				return "", errors.New("pattern contains comments or checked examples; edit its decision here or update the pattern and examples in the source")
			}
		}
		type patch struct {
			start, end int
			value      string
		}
		patches := []patch{}
		if old != op.Pattern {
			patches = append(patches, patch{pattern[0], pattern[1], op.Pattern})
		}
		if d, ok := span.fields["decision"]; ok {
			patches = append(patches, patch{d[0], d[1], encode(native)})
		} else {
			separator := ", "
			if span.trailingComma {
				separator = " "
			}
			patches = append(patches, patch{span.callEnd, span.callEnd, separator + "decision = " + encode(native)})
		}
		if len(patches) == 2 && patches[0].start < patches[1].start {
			patches[0], patches[1] = patches[1], patches[0]
		}
		for _, p := range patches {
			text = text[:p.start] + p.value + text[p.end:]
		}
		checked := Source{Text: text}
		if err = parseCodex(&checked); err != nil {
			return "", err
		}
		return text, nil
	}
	return "", errors.New("selected rule no longer exists")
}
