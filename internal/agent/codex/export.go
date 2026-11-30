package codex

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/shellcmd"
)

type exportParser struct {
	line    int
	base    *parser
	session string
	tools   map[string]string
}

func NewExportParser(session string) agent.Parser {
	return &exportParser{base: &parser{session: session, fullText: true}, session: session, tools: map[string]string{}}
}
func (p *exportParser) Line(b []byte) ([]agent.Event, error) {
	p.line++
	var d struct {
		Type      string
		Timestamp time.Time
		Payload   struct {
			Type, ID, Role, Channel, Name string
			CallID                        string `json:"call_id"`
			Content, Output               json.RawMessage
		}
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	v := d.Payload
	if d.Type == "session_meta" && v.ID != "" && v.ID != p.session {
		return nil, fmt.Errorf("transcript belongs to a different session")
	}
	if d.Type == "response_item" && v.Type == "message" && (v.Role == "user" || v.Role == "assistant" && (v.Channel == "final" || v.Channel == "" || v.Channel == "commentary")) {
		if _, err := agent.ExportText(v.Content); err != nil {
			return nil, err
		}
	}
	evs, err := p.base.Line(b)
	if err != nil {
		return nil, err
	}
	for i, event := range evs {
		if prompt, ok := event.(agent.Prompt); ok {
			key := v.ID
			if key == "" {
				key = fmt.Sprintf("line-%d", p.line)
			}
			prompt.Key = p.session + "/" + key
			evs[i] = prompt
		}
	}
	if d.Type != "response_item" {
		return evs, nil
	}
	if v.Type == "message" && v.Role == "assistant" && (v.Channel == "final" || v.Channel == "" || v.Channel == "commentary") {
		text, err := agent.ExportText(v.Content)
		if err != nil {
			return nil, err
		}
		// Replace the base parser's final-only event with the full visible turn.
		kept := evs[:0]
		for _, event := range evs {
			if _, ok := event.(agent.Answer); !ok {
				kept = append(kept, event)
			}
		}
		evs = kept
		key := v.ID
		if key == "" {
			key = fmt.Sprintf("line-%d", p.line)
		}
		evs = append(evs, agent.Answer{Agent: "codex", Key: p.session + "/" + key, Session: p.session, Project: p.base.cwd, At: d.Timestamp, Text: text})
	}
	switch v.Type {
	case "function_call", "custom_tool_call", "local_shell_call":
		name := v.Name
		if name == "" {
			name = "shell"
		}
		if v.CallID == "" {
			return nil, fmt.Errorf("tool call is missing its identity")
		}
		p.tools[v.CallID] = name
	case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
		name, ok := p.tools[v.CallID]
		if !ok {
			return nil, fmt.Errorf("tool output has no matching call")
		}
		text, err := agent.ExportText(v.Output)
		if err != nil {
			return nil, err
		}
		_, failed, _ := shellcmd.CodexExit(name, text)
		evs = append(evs, agent.ToolOutput{Agent: "codex", Key: p.session + "/" + v.CallID, Session: p.session, Tool: name, At: d.Timestamp, Text: text, Failed: failed})
	}
	return evs, nil
}
