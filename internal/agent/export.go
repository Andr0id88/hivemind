package agent

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ToolOutput is emitted only by on-demand export parsers, never normal ingestion.
type ToolOutput struct {
	Agent, Key, Session, Tool, Text string
	At                              time.Time
	Failed                          bool
}

func (ToolOutput) isEvent() {}

// ToolResultText extracts a string or the text in tool result blocks for
// ingestion and digests. Full transcript exports require the stricter ExportText.
func ToolResultText(raw json.RawMessage) string {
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

// ExportText decodes complete textual content without dropping non-text blocks.
// Unsupported content is an explicit error rather than a successful partial archive.
func ExportText(raw json.RawMessage) (string, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil && string(raw) != "null" {
		return text, nil
	}
	var parts []struct {
		Type string  `json:"type"`
		Text *string `json:"text"`
	}
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &parts) != nil {
		return "", errors.New("unsupported transcript content: expected text or text blocks")
	}
	var texts []string
	for _, p := range parts {
		if p.Text == nil || (p.Type != "" && p.Type != "text" && p.Type != "output_text" && p.Type != "input_text") {
			return "", errors.New("unsupported non-text transcript content")
		}
		texts = append(texts, *p.Text)
	}
	return strings.Join(texts, "\n"), nil
}

// HumanPrompt excludes the agent-generated user messages also omitted by the
// existing timeline reader. Export never treats tool results as user prompts.
func HumanPrompt(s string) bool {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"<command-", "<local-command-", "[Request interrupted", "<system-reminder>", "<bash-", "<task-notification"} {
		if strings.HasPrefix(s, prefix) {
			return false
		}
	}
	return s != ""
}
