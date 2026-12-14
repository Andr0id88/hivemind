package sweep

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/shellcmd"
)

// codexInjected are messages codex itself sends under the user role.
var codexInjected = regexp.MustCompile(`\A(?:#\s+\S+\.md instructions\b|<[a-z_]+>)`)

type codexLine struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Payload   struct {
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Name    string          `json:"name"`
		Args    string          `json:"arguments"`
		Input   string          `json:"input"`
		CallID  string          `json:"call_id"`
		Output  json.RawMessage `json:"output"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"payload"`
}

func readCodex(line []byte, w *writer) {
	var l codexLine
	if json.Unmarshal(line, &l) != nil || l.Type != "response_item" {
		return
	}
	w.at(l.Timestamp)
	p := l.Payload
	switch p.Type {
	case "message":
		var parts []string
		for _, c := range p.Content {
			parts = append(parts, c.Text)
		}
		text := strings.TrimSpace(strings.Join(parts, "\n"))
		switch {
		case p.Role == "user" && strings.HasPrefix(text, "<turn_aborted>"):
			w.mark("[you interrupted]")
		case p.Role == "user" && codexInjected.MatchString(text):
		case p.Role == "user":
			w.user(text)
		case p.Role == "assistant":
			w.assistant(text)
		}
	case "function_call":
		w.codexCall(p.CallID, p.Name)
		w.tool(p.Name, toolArg(json.RawMessage(p.Args)))
	case "custom_tool_call":
		w.codexCall(p.CallID, p.Name)
		w.tool(p.Name, firstLine(p.Input))
	case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
		out := agent.ToolResultText(p.Output)
		name := w.calls[p.CallID]
		if name == "" {
			name = "exec_command"
		}
		if _, failed, ok := shellcmd.CodexExit(name, out); ok && failed {
			w.failed(out)
		} else {
			w.ok(out) // only the session's last 20 reach the digest
		}
	}
}

// codexCall remembers which tool a call id belongs to: CodexExit reads
// exec_command and exec outputs differently.
func (w *writer) codexCall(id, name string) {
	if id == "" {
		return
	}
	if w.calls == nil {
		w.calls = map[string]string{}
	}
	w.calls[id] = name
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}
