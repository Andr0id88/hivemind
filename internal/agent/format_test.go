package agent

import (
	"strings"
	"testing"
)

type formatFixture string

func (f formatFixture) FormatKind() string         { return string(f) }
func (formatFixture) Line([]byte) ([]Event, error) { return nil, nil }
func TestFormatDistinguishesKnownIgnoredUnknownAndChangedAccounting(t *testing.T) {
	for _, test := range []struct {
		kind, line                string
		unknown, shape, malformed int64
	}{
		{"claude-transcript", `{"type":"progress","data":{"anything":"ignored"}}`, 0, 0, 0},
		{"claude-transcript", `{"type":"user","message":{"content":"A prompt mentions future.event"}}`, 0, 0, 0},
		{"claude-transcript", `{"type":"vendor.future.private-name"}`, 1, 0, 0},
		{"claude-transcript", `{"type":"user",broken}`, 0, 0, 1},
		{"claude-transcript", `{"type":"assistant","message":{"usage":{"new_input_count":42}}}`, 0, 1, 0},
		{"codex-rollout", `{"type":"event_msg","payload":{"type":"agent_reasoning"}}`, 0, 0, 0},
		{"codex-rollout", `{"type":"response_item","payload":{"type":"function_call_output"}}`, 0, 0, 0},
		{"codex-rollout", `{"type":"response_item","payload":{"type":"local_shell_call_output"}}`, 0, 0, 0},
		{"codex-rollout", `{"type":"event_msg","payload":{"type":"exec_command_output_delta"}}`, 0, 0, 0},
		{"codex-rollout", `{"type":"event_msg","payload":{"type":"new_accounting"}}`, 1, 0, 0},
		{"codex-rollout", `{"type":"event_msg","payload":{"type":"token_count","info":{"new_total":42}}}`, 0, 1, 0},
		{"codex-rollout", `{"type":"event_msg","payload":{"type":"token_count","info":null}}`, 0, 0, 0},
		{"codex-rollout", `{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"new_counter":7}}}}`, 0, 1, 0},
		{"copilot-events", `{"type":"model.model_call_success","data":{"responseUsage":{"new_counter":7}}}`, 0, 1, 0},
		{"copilot-events", `{"type":"assistant.reasoning_delta"}`, 0, 0, 0},
		{"copilot-events", `{"type":"tool.execution_progress"}`, 0, 0, 0},
		{"copilot-events", `{"type":"model.future_usage","private":"not retained"}`, 1, 0, 0},
		{"copilot-events", `{"type":"model.model_call_success","data":{"newUsage":42}}`, 0, 1, 0},
	} {
		t.Run(test.kind+test.line, func(t *testing.T) {
			s := InspectFormat(formatFixture(test.kind), []byte(test.line), nil, nil)
			if s.Unknown != test.unknown || s.UnreadableShape != test.shape || s.Malformed != test.malformed {
				t.Fatal(s)
			}
			if strings.Contains(s.Warning(), "private-name") || strings.Contains(s.Warning(), "not retained") {
				t.Fatal("raw transcript data retained")
			}
		})
	}
}
