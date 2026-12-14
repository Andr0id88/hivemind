package approvals

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Lossless container spans: only a selected value is replaced. Unknown keys,
// whitespace and string escapes outside that value are never serialized again.
type jsonSpan struct {
	start, end  int
	memberStart int
	props       map[string]*jsonSpan
	elems       []*jsonSpan
}

func jsonTree(text string) (*jsonSpan, error) {
	if !json.Valid([]byte(text)) {
		return nil, errors.New("malformed JSON or unsupported JSONC; source remains read-only")
	}
	at := 0
	skip := func() {
		for at < len(text) && strings.ContainsRune(" \r\n\t", rune(text[at])) {
			at++
		}
	}
	var value func(int) (*jsonSpan, error)
	value = func(depth int) (*jsonSpan, error) {
		if depth > 64 {
			return nil, errors.New("JSON nesting limit exceeded")
		}
		skip()
		n := &jsonSpan{start: at}
		stringValue := func() (string, error) {
			start := at
			at++
			for at < len(text) {
				if text[at] == '\\' {
					at += 2
					continue
				}
				if text[at] == '"' {
					at++
					break
				}
				at++
			}
			var s string
			err := json.Unmarshal([]byte(text[start:at]), &s)
			return s, err
		}
		switch text[at] {
		case '{':
			at++
			n.props = map[string]*jsonSpan{}
			skip()
			for text[at] != '}' {
				memberStart := at
				key, err := stringValue()
				if err != nil {
					return nil, err
				}
				if _, ok := n.props[key]; ok {
					return nil, errors.New("duplicate JSON key; source remains read-only")
				}
				skip()
				at++
				child, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				child.memberStart = memberStart
				n.props[key] = child
				skip()
				if text[at] != ',' {
					break
				}
				at++
				skip()
			}
			at++
		case '[':
			at++
			n.elems = []*jsonSpan{}
			skip()
			for text[at] != ']' {
				child, err := value(depth + 1)
				if err != nil {
					return nil, err
				}
				n.elems = append(n.elems, child)
				skip()
				if text[at] != ',' {
					break
				}
				at++
				skip()
			}
			at++
		case '"':
			if _, err := stringValue(); err != nil {
				return nil, err
			}
		default:
			for at < len(text) && !strings.ContainsRune(",]} \r\n\t", rune(text[at])) {
				at++
			}
		}
		n.end = at
		return n, nil
	}
	return value(0)
}
func encode(v any) string { b, _ := json.Marshal(v); return string(b) }
func patchJSON(text string, path []string, change func(string) (string, error)) (string, error) {
	tree, err := jsonTree(text)
	if err != nil {
		return "", err
	}
	node := tree
	for i, key := range path {
		if node.props == nil {
			return "", errors.New("expected JSON object; source remains read-only")
		}
		child, ok := node.props[key]
		if !ok {
			raw, err := change("")
			if err != nil {
				return "", err
			}
			for j := len(path) - 1; j > i; j-- {
				raw = "{" + encode(path[j]) + ":" + raw + "}"
			}
			prefix := ""
			if len(node.props) > 0 {
				prefix = ","
			}
			at := node.end - 1
			return text[:at] + prefix + encode(key) + ":" + raw + text[at:], nil
		}
		node = child
	}
	replacement, err := change(text[node.start:node.end])
	if err != nil {
		return "", err
	}
	return text[:node.start] + replacement + text[node.end:], nil
}
func rawArray(raw string) ([]json.RawMessage, error) {
	if raw == "" {
		return []json.RawMessage{}, nil
	}
	if !strings.HasPrefix(strings.TrimSpace(raw), "[") {
		return nil, errors.New("expected array; source remains read-only")
	}
	var rows []json.RawMessage
	err := json.Unmarshal([]byte(raw), &rows)
	return rows, err
}
func changeStrings(raw string, index int, pattern string, remove bool) (string, error) {
	rows, err := rawArray(raw)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		var s string
		if json.Unmarshal(row, &s) != nil || s == "" {
			return "", errors.New("permission list must contain nonempty strings")
		}
	}
	if index >= 0 {
		if index >= len(rows) {
			return "", errors.New("rule no longer exists")
		}
		if remove {
			rows = append(rows[:index], rows[index+1:]...)
		} else {
			rows[index] = json.RawMessage(encode(pattern))
		}
	} else {
		rows = append(rows, json.RawMessage(encode(pattern)))
	}
	parts := make([]string, len(rows))
	for i, row := range rows {
		parts[i] = string(row)
	}
	return "[" + strings.Join(parts, ",") + "]", nil
}
func editClaude(text string, op EditOperation) (string, error) {
	if strings.TrimSpace(text) == "" {
		text = "{}"
	}
	if _, err := jsonTree(text); err != nil {
		return "", err
	}
	source := Source{Text: text}
	if err := parsePermissions(&source); err != nil {
		return "", err
	}
	if op.Kind != "remove" && op.Pattern != "Bash" && (!strings.HasPrefix(op.Pattern, "Bash(") || !strings.HasSuffix(op.Pattern, ")") || len(op.Pattern) <= 6) {
		return "", errors.New("use a native Bash(command pattern) rule")
	}
	if op.Kind == "add" {
		return patchJSON(text, []string{"permissions", op.Decision}, func(raw string) (string, error) { return changeStrings(raw, -1, op.Pattern, false) })
	}
	var prior *Rule
	for i := range source.Rules {
		if source.Rules[i].Locator == op.Locator {
			prior = &source.Rules[i]
		}
	}
	if prior == nil || !(prior.Pattern == "Bash" || strings.HasPrefix(prior.Pattern, "Bash(")) {
		return "", errors.New("only supported Bash command rules can be changed")
	}
	var index int
	if _, err := fmt.Sscanf(op.Locator, "permissions."+prior.Decision+"[%d]", &index); err != nil {
		return "", err
	}
	removing := op.Kind == "remove" || prior.Decision != op.Decision
	out, err := patchJSON(text, []string{"permissions", prior.Decision}, func(raw string) (string, error) { return changeStrings(raw, index, op.Pattern, removing) })
	if err == nil && op.Kind != "remove" && prior.Decision != op.Decision {
		out, err = patchJSON(out, []string{"permissions", op.Decision}, func(raw string) (string, error) { return changeStrings(raw, -1, op.Pattern, false) })
	}
	return out, err
}
func editCopilot(text, location string, op EditOperation) (string, error) {
	if location == "" || location == "global" {
		return "", errors.New("choose a project; saved Copilot command approvals are per location")
	}
	if op.Kind != "remove" && op.Decision != "allow" {
		return "", errors.New("saved Copilot command approvals support Allow only")
	}
	if strings.TrimSpace(text) == "" {
		text = `{"locations":{}}`
	}
	if _, err := jsonTree(text); err != nil {
		return "", err
	}
	source := Source{Text: text}
	if err := parseCopilot(&source, location); err != nil || source.Status == "unsupported" {
		if err == nil {
			err = errors.New(source.Message)
		}
		return "", err
	}
	var selected *Rule
	if op.Kind != "add" {
		for i := range source.Rules {
			if source.Rules[i].Locator == op.Locator && source.Rules[i].Project == location {
				selected = &source.Rules[i]
			}
		}
		if selected == nil {
			return "", errors.New("rule no longer exists or is unsupported")
		}
	}
	return patchJSON(text, []string{"locations", location, "tool_approvals"}, func(raw string) (string, error) {
		rows, err := rawArray(raw)
		if err != nil {
			return "", err
		}
		chosen, index := -1, -1
		for i, row := range rows {
			m, err := object(string(row))
			if err != nil {
				return "", err
			}
			var kind string
			json.Unmarshal(m["kind"], &kind)
			if kind != "commands" || len(m) != 2 {
				continue
			}
			if selected != nil {
				var a, b int
				suffix, ok := strings.CutPrefix(op.Locator, fmt.Sprintf("locations[%q].tool_approvals[", location))
				if !ok {
					return "", errors.New("selected rule belongs to another location")
				}
				if _, err = fmt.Sscanf(suffix, "%d].commandIdentifiers[%d]", &a, &b); err != nil {
					return "", err
				}
				if a == i {
					chosen, index = i, b
					break
				}
			} else {
				chosen = i
				break
			}
		}
		if chosen < 0 {
			if selected != nil {
				return "", errors.New("selected command entry disappeared")
			}
			rows = append(rows, json.RawMessage(`{"kind":"commands","commandIdentifiers":[]}`))
			chosen = len(rows) - 1
		}
		changed, err := patchJSON(string(rows[chosen]), []string{"commandIdentifiers"}, func(raw string) (string, error) { return changeStrings(raw, index, op.Pattern, op.Kind == "remove") })
		if err != nil {
			return "", err
		}
		rows[chosen] = json.RawMessage(changed)
		parts := make([]string, len(rows))
		for i, row := range rows {
			parts[i] = string(row)
		}
		return "[" + strings.Join(parts, ",") + "]", nil
	})
}

// removeJSONMember removes one selected property while retaining other member
// text verbatim, including their spacing and escapes.
func removeJSONMember(text string, path []string) (string, error) {
	tree, err := jsonTree(text)
	if err != nil {
		return "", err
	}
	parent := tree
	for _, key := range path[:len(path)-1] {
		if parent.props == nil {
			return "", errors.New("expected JSON object")
		}
		next, ok := parent.props[key]
		if !ok {
			return text, nil
		}
		parent = next
	}
	if parent.props == nil {
		return "", errors.New("expected JSON object")
	}
	n, ok := parent.props[path[len(path)-1]]
	if !ok {
		return text, nil
	}
	start, end := n.memberStart, n.end
	at := end
	for at < len(text) && strings.ContainsRune(" \r\n\t", rune(text[at])) {
		at++
	}
	if at < len(text) && text[at] == ',' {
		end = at + 1
	} else {
		at = start - 1
		for at >= 0 && strings.ContainsRune(" \r\n\t", rune(text[at])) {
			at--
		}
		if at >= 0 && text[at] == ',' {
			start = at
		}
	}
	return text[:start] + text[end:], nil
}
func restoreCopilotLocation(current, before, location string) (string, error) {
	if strings.TrimSpace(current) == "" {
		current = `{"locations":{}}`
	}
	if strings.TrimSpace(before) == "" {
		before = `{}`
	}
	tree, err := jsonTree(before)
	if err != nil {
		return "", err
	}
	locations, ok := tree.props["locations"]
	if ok {
		if locations.props == nil {
			return "", errors.New("backup locations is not an object")
		}
		if saved, ok := locations.props[location]; ok {
			return patchJSON(current, []string{"locations", location}, func(string) (string, error) { return before[saved.start:saved.end], nil })
		}
	}
	return removeJSONMember(current, []string{"locations", location})
}
