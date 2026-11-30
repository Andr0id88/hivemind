package claude

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

type exportParser struct {
	base    transcriptParser
	session string
	tools   map[string]string
	line    int
}

func NewExportParser(session string) agent.Parser {
	return &exportParser{base: transcriptParser{fullText: true}, session: session, tools: map[string]string{}}
}
func (p *exportParser) Line(b []byte) ([]agent.Event, error) {
	p.line++
	var d struct {
		Type, SessionID, Cwd, UUID, RequestID                    string
		Timestamp                                                time.Time
		IsSidechain, IsMeta, IsCompactSummary, IsApiErrorMessage bool
		Origin                                                   *struct{ Kind string }
		Attachment                                               *struct{ Type, CommandMode, Prompt string }
		Message                                                  struct {
			Content    json.RawMessage
			Model, ID  string
			StopReason string `json:"stop_reason"`
		}
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	if d.IsSidechain || d.IsMeta || d.IsCompactSummary || d.IsApiErrorMessage || d.Message.Model == "<synthetic>" {
		return nil, nil
	}
	if d.SessionID != "" && d.SessionID != p.session {
		return nil, fmt.Errorf("transcript belongs to a different session")
	}
	evs, err := p.base.Line(b)
	if err != nil {
		return nil, err
	}
	kept := evs[:0]
	for _, event := range evs {
		if _, ok := event.(agent.Answer); !ok {
			kept = append(kept, event)
		}
	}
	evs = kept
	key := d.UUID
	if key == "" {
		key = fmt.Sprintf("%s/%d", p.session, p.line)
	}
	prompt := func(text string) {
		if agent.HumanPrompt(text) && (d.Origin == nil || d.Origin.Kind == "human") {
			evs = append(evs, agent.Prompt{Agent: "claude", Key: key, Session: p.session, Project: d.Cwd, At: d.Timestamp, Text: text})
		}
	}
	if d.Type == "attachment" && d.Attachment != nil && d.Attachment.Type == "queued_command" && d.Attachment.CommandMode == "prompt" {
		prompt(d.Attachment.Prompt)
	}
	if d.Type != "user" && d.Type != "assistant" {
		return evs, nil
	}
	var plain string
	if json.Unmarshal(d.Message.Content, &plain) == nil {
		if d.Type == "user" {
			prompt(plain)
		} else if plain != "" {
			return nil, fmt.Errorf("unsupported plain-string assistant content")
		}
		return evs, nil
	}
	var parts []struct {
		Type, ID, Name string
		ToolUseID      string `json:"tool_use_id"`
		IsError        bool   `json:"is_error"`
		Text           string
		Content        json.RawMessage
	}
	if err := json.Unmarshal(d.Message.Content, &parts); err != nil {
		return nil, err
	}
	var typed []string
	var visible []string
	for _, part := range parts {
		switch part.Type {
		case "tool_use":
			p.tools[part.ID] = part.Name
		case "tool_result":
			name, ok := p.tools[part.ToolUseID]
			if !ok {
				return nil, fmt.Errorf("tool result has no matching call")
			}
			text, err := agent.ExportText(part.Content)
			if err != nil {
				return nil, err
			}
			evs = append(evs, agent.ToolOutput{Agent: "claude", Key: part.ToolUseID, Session: p.session, Tool: name, At: d.Timestamp, Text: text, Failed: part.IsError})
		case "text":
			if d.Type == "assistant" && part.Text != "" && d.Message.ID == "" {
				return nil, fmt.Errorf("assistant message is missing its identity")
			}
			if d.Type == "user" {
				typed = append(typed, part.Text)
			} else {
				visible = append(visible, part.Text)
			}
		case "thinking", "redacted_thinking": // Deliberately exclude private reasoning.
		default:
			return nil, fmt.Errorf("unsupported Claude transcript block %q", part.Type)
		}
	}
	if len(typed) > 0 {
		prompt(strings.Join(typed, "\n"))
	}
	if d.Type == "assistant" && d.Message.ID != "" {
		// Export all visible text, including tool preambles; the last streamed
		// revision replaces earlier text without exposing private thinking.
		evs = append(evs, agent.Answer{Agent: "claude", Key: d.Message.ID + "/" + d.RequestID, Session: p.session, Project: d.Cwd, At: d.Timestamp, Text: strings.Join(visible, "\n")})
	}
	return evs, nil
}
