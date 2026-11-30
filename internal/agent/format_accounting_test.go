package agent

import "testing"

func TestSupplementaryAccountingIsValidatedWithoutInventingUsage(t *testing.T) {
	for _, tc := range []struct {
		kind, line      string
		positive, valid bool
	}{
		{"codex-rollout", `{"type":"token_usage_record","payload":{"usage":{"input_tokens":4,"output_tokens":2,"total_tokens":6},"turn_token_usage":{"input_tokens":9,"output_tokens":3,"total_tokens":12},"thread_token_usage":{"input_tokens":50,"output_tokens":8,"total_tokens":58}}}`, true, true},
		{"codex-rollout", `{"type":"token_usage_record","payload":{"usage":{"new_counter":4}}}`, false, false},
		{"codex-rollout", `{"type":"token_usage_record","payload":{"usage":{"input_tokens":"4","output_tokens":2,"total_tokens":6}}}`, false, false},
		{"claude-transcript", `{"type":"cost-state","totalCostUSD":1.5,"modelUsage":{"fixture-model":{"inputTokens":6,"outputTokens":2,"cacheReadInputTokens":4}}}`, true, true},
		{"claude-transcript", `{"type":"cost-state","totalCostUSD":0,"modelUsage":{}}`, false, true},
		{"claude-transcript", `{"type":"cost-state","modelUsage":{"fixture-model":{"futureTokens":9}}}`, false, false},
		{"copilot-events", `{"type":"session.usage_checkpoint","data":{"totalNanoAiu":450,"totalPremiumRequests":0.5,"promptCacheBreakState":[]}}`, true, true},
		{"copilot-events", `{"type":"session.usage_checkpoint","data":{"totalNanoAiu":0}}`, false, true},
		{"copilot-events", `{"type":"session.usage_checkpoint","data":{"futureCredits":4}}`, false, false},
		{"copilot-events", `{"type":"session.usage_checkpoint","data":{"totalNanoAiu":-1}}`, false, false},
		{"copilot-events", `{"type":"model.message","data":{"message":{"outputTokens":12,"content":"fixture"}}}`, true, true},
		{"copilot-events", `{"type":"model.message","data":{"message":{"outputTokens":"unknown"}}}`, false, false},
	} {
		t.Run(tc.kind+tc.line, func(t *testing.T) {
			s := InspectFormat(formatFixture(tc.kind), []byte(tc.line), nil, nil)
			if (s.SupplementaryRecords > 0) != tc.positive || (s.UnreadableShape == 0) != tc.valid || s.Unknown != 0 || s.UsageRecords != 0 {
				t.Fatalf("unexpected diagnostics: %+v", s)
			}
		})
	}
}
func TestCurrentMetadataCatalogAndLedgerEnvelope(t *testing.T) {
	for kind, types := range map[string][]string{
		"claude-transcript": {"attachment", "api-request", "api-request-blob", "api-request-shape", "mode", "permission-mode", "session-owner", "atis-latch", "isolation-latch", "tools-used", "file-history-delta", "fork-context-ref", "relocated", "worktree-state", "launched"},
		"codex-rollout":     {"inter_agent_communication_metadata", "world_state"},
		"copilot-events":    {"session.binary_asset", "model.turn_started", "model.model_call_started", "model.captured_assignment_context", "model.turn_ended", "model.response", "model.messages_snapshot", "system.message", "system.notification", "model.turn_failed"},
	} {
		for _, typ := range types {
			s := InspectFormat(formatFixture(kind), []byte(`{"type":"`+typ+`"}`), nil, nil)
			if s.Warns() {
				t.Fatalf("known metadata %s: %+v", typ, s)
			}
		}
	}
	for _, typ := range []string{"started", "failed", "result"} {
		s := InspectFormat(formatFixture("claude-transcript"), []byte(`{"type":"`+typ+`","key":"fixture","agentId":"fixture-agent","result":{}}`), nil, nil)
		if s.Warns() {
			t.Fatal(s)
		}
	}
	s := InspectFormat(formatFixture("claude-transcript"), []byte(`{"type":"result","usage":{"new_counter":10}}`), nil, nil)
	if s.Unknown != 1 {
		t.Fatal("unfamiliar API result was confused with an agent-job ledger", s)
	}
	for _, typ := range []string{"additional_tools", "agent_message"} {
		s := InspectFormat(formatFixture("codex-rollout"), []byte(`{"type":"response_item","payload":{"type":"`+typ+`"}}`), nil, nil)
		if s.Warns() {
			t.Fatal(s)
		}
	}
}
