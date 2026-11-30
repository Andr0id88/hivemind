package copilot

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

type exportParser struct {
	base    *parser
	session string
	tools   map[string]string
}

func NewExportParser(session string) agent.Parser {
	return &exportParser{base: &parser{session: session, fullText: true}, session: session, tools: map[string]string{}}
}
func (p *exportParser) Line(b []byte) ([]agent.Event, error) {
	var d struct {
		Type, ID  string
		Timestamp time.Time
		Data      struct {
			SessionID, ToolCallID, ToolName, Content string
			Success                                  *bool
			Result                                   struct{ Content json.RawMessage }
			Error                                    *struct{ Message string }
			ShellExecution                           *struct{ ExitCode int }
		}
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	if d.Type == "session.start" && d.Data.SessionID != "" && d.Data.SessionID != p.session {
		return nil, fmt.Errorf("transcript belongs to a different session")
	}
	if (d.Type == "user.message" || d.Type == "assistant.message") && d.ID == "" {
		return nil, fmt.Errorf("conversation message is missing its identity")
	}
	evs, err := p.base.Line(b)
	if err != nil {
		return nil, err
	}
	v := d.Data
	if d.Type == "assistant.message" {
		kept := evs[:0]
		for _, event := range evs {
			if _, ok := event.(agent.Answer); !ok {
				kept = append(kept, event)
			}
		}
		evs = kept
		evs = append(evs, agent.Answer{Agent: "copilot", Key: p.session + "/" + d.ID, Session: p.session, Project: p.base.cwd, At: d.Timestamp, Text: v.Content})
	}
	switch d.Type {
	case "tool.execution_start":
		if v.ToolCallID == "" {
			return nil, fmt.Errorf("tool call is missing its identity")
		}
		p.tools[v.ToolCallID] = v.ToolName
	case "tool.execution_complete":
		name, ok := p.tools[v.ToolCallID]
		if !ok {
			return nil, fmt.Errorf("tool output has no matching call")
		}
		text := ""
		var err error
		if len(v.Result.Content) > 0 {
			text, err = agent.ExportText(v.Result.Content)
		} else if v.Error != nil {
			text = v.Error.Message
		} else {
			return nil, fmt.Errorf("tool completion contains no supported output")
		}
		if err != nil {
			return nil, err
		}
		failed := v.Success != nil && !*v.Success || v.ShellExecution != nil && v.ShellExecution.ExitCode != 0
		evs = append(evs, agent.ToolOutput{Agent: "copilot", Key: p.session + "/" + v.ToolCallID, Session: p.session, Tool: name, At: d.Timestamp, Text: text, Failed: failed})
	}
	return evs, nil
}
