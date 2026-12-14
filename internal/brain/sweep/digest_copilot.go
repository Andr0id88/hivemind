package sweep

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

type copilotLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      struct {
		Content   string          `json:"content"`
		ToolName  string          `json:"toolName"`
		Arguments json.RawMessage `json:"arguments"`
		Success   *bool           `json:"success"`
		Error     struct {
			Message string `json:"message"`
		} `json:"error"`
		Shell *struct {
			ExitCode int `json:"exitCode"`
		} `json:"shellExecution"`
		Result struct {
			Kind    string          `json:"kind"` // permission.completed
			Content json.RawMessage `json:"content"`
		} `json:"result"`
	} `json:"data"`
}

// readCopilot feeds one events.jsonl line. A command that exited non-zero
// still reports success, so the exit code counts as well.
func readCopilot(line []byte, w *writer) {
	var l copilotLine
	if json.Unmarshal(line, &l) != nil {
		return
	}
	w.at(l.Timestamp)
	d := l.Data
	switch l.Type {
	case "user.message":
		w.user(d.Content)
	case "assistant.message":
		w.assistant(d.Content)
	case "tool.execution_start":
		w.tool(d.ToolName, toolArg(d.Arguments))
	case "tool.execution_complete":
		out := agent.ToolResultText(d.Result.Content)
		if (d.Success != nil && !*d.Success) || (d.Shell != nil && d.Shell.ExitCode != 0) {
			msg := strings.TrimSpace(d.Error.Message)
			if msg == "" {
				msg = strings.TrimSpace(out)
			}
			if msg == "" {
				msg = "failed"
			}
			w.failed(msg)
		} else {
			w.ok(out)
		}
	case "permission.completed":
		if strings.HasPrefix(d.Result.Kind, "denied") || strings.HasPrefix(d.Result.Kind, "rejected") {
			w.mark("[you rejected]")
		}
	}
}
