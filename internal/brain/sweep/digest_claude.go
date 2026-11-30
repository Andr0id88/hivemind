package sweep

import (
	"encoding/json"
	"strings"
	"time"
)

type claudeBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Name    string          `json:"name"`
	Input   json.RawMessage `json:"input"`
	IsError bool            `json:"is_error"`
	Content json.RawMessage `json:"content"`
}

type claudeLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	IsMeta    bool      `json:"isMeta"`
	Sidechain bool      `json:"isSidechain"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

const (
	claudeInterrupt = "[Request interrupted by user"
	claudeRejected  = "The user doesn't want to proceed with this tool use"
)

func readClaude(line []byte, w *writer) {
	var l claudeLine
	if json.Unmarshal(line, &l) != nil || l.IsMeta || l.Sidechain || (l.Type != "user" && l.Type != "assistant") {
		return
	}
	w.at(l.Timestamp)
	var s string
	if json.Unmarshal(l.Message.Content, &s) == nil {
		claudeText(l.Type, s, w)
		return
	}
	var blocks []claudeBlock
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	for _, b := range blocks {
		switch b.Type {
		case "text":
			claudeText(l.Type, b.Text, w)
		case "tool_use":
			w.tool(b.Name, toolArg(b.Input))
		case "tool_result":
			out := resultText(b.Content)
			switch {
			case strings.HasPrefix(out, claudeRejected):
				w.mark("[you rejected]")
			case b.IsError:
				w.failed(out)
			default:
				w.ok(out)
			}
		}
	}
}

func claudeText(role, s string, w *writer) {
	switch {
	case strings.HasPrefix(s, claudeInterrupt):
		w.mark("[you interrupted]")
		if rest := strings.TrimSpace(s[strings.Index(s, "]")+1:]); rest != "" {
			w.user(rest) // "[Request interrupted] but first, …"
		}
	case strings.HasPrefix(strings.TrimSpace(s), "<command-") || strings.HasPrefix(strings.TrimSpace(s), "<local-command-"):
	case role == "user":
		w.user(s)
	default:
		w.assistant(s)
	}
}

// toolArg is the one thing worth seeing of a tool call: its command, or
// the file it touched, else its input cut short.
func toolArg(raw json.RawMessage) string {
	var in map[string]any
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	for _, k := range []string{"command", "cmd", "file_path", "path", "pattern", "url", "description"} {
		if v, ok := in[k].(string); ok && v != "" {
			return v
		}
	}
	return string(raw)
}

// resultText is a tool result: a string, or text parts.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	json.Unmarshal(raw, &parts)
	var out []string
	for _, p := range parts {
		out = append(out, p.Text)
	}
	return strings.Join(out, "\n")
}
