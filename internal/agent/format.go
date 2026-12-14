package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

// FormatParser identifies an on-disk envelope understood by an adapter. The
// optional interface keeps custom/test parsers compatible. Diagnostics retain
// fixed reasons and counters only, never raw event names or transcript payloads.
type FormatParser interface{ FormatKind() string }

// ParserRevision invalidates successful file parses after adapter/catalog changes.
// The store commits this revision only with the replacement events and diagnostics.
const ParserRevision = 2 // OpenCode excludes unfinished writes and tool preambles.

type FormatStats struct {
	Agent                string `json:"agent"`
	UsageRecords         int64  `json:"usageRecords"`
	SupplementaryRecords int64  `json:"supplementaryRecords"`
	MissingAccounting    bool   `json:"missingAccounting"`
	Lines                int64  `json:"lines"`
	Parsed               int64  `json:"parsed"`
	Malformed            int64  `json:"malformed"`
	Oversized            int64  `json:"oversized"`
	Unknown              int64  `json:"unknown"`
	// Unread are well-formed records of a kind the adapter knows exists
	// but does not read (Gemini's other step types): said in the detail,
	// never a warning.
	Unread          int64 `json:"unread"`
	UnreadableShape int64 `json:"unreadableShape"`
	HadActivity     bool  `json:"hadActivity"`
	ZeroAfterPrior  bool  `json:"zeroAfterPrior"`
}

func (s *FormatStats) Add(other FormatStats) {
	s.UsageRecords += other.UsageRecords
	s.SupplementaryRecords += other.SupplementaryRecords
	s.MissingAccounting = s.MissingAccounting || other.MissingAccounting
	s.Lines += other.Lines
	s.Parsed += other.Parsed
	s.Malformed += other.Malformed
	s.Oversized += other.Oversized
	s.Unknown += other.Unknown
	s.Unread += other.Unread
	s.UnreadableShape += other.UnreadableShape
	s.HadActivity = s.HadActivity || other.HadActivity
	s.ZeroAfterPrior = s.ZeroAfterPrior || other.ZeroAfterPrior
}
func (s FormatStats) Warns() bool {
	return s.Malformed+s.Oversized+s.Unknown+s.UnreadableShape > 0 || s.ZeroAfterPrior || s.MissingAccounting
}
func (s FormatStats) Warning() string {
	if !s.Warns() {
		return ""
	}
	reasons := []string{}
	recordCount := func(n int64, description string) string {
		unit := "records"
		if n == 1 {
			unit = "record"
		}
		return fmt.Sprintf("%d %s %s", n, description, unit)
	}
	if s.MissingAccounting {
		reasons = append(reasons, "supplementary accounting without a supported usage record")
	}
	if s.Unknown > 0 {
		reasons = append(reasons, recordCount(s.Unknown, "unrecognized"))
	}
	if s.UnreadableShape > 0 {
		reasons = append(reasons, fmt.Sprintf("%d records with unexpected fields", s.UnreadableShape))
	}
	if s.Malformed > 0 {
		reasons = append(reasons, recordCount(s.Malformed, "malformed"))
	}
	if s.Oversized > 0 {
		reasons = append(reasons, fmt.Sprintf("%d records over the size limit", s.Oversized))
	}
	if s.ZeroAfterPrior {
		reasons = append(reasons, "no parsed events in a changed file that previously had activity")
	}
	return strings.Join(reasons, "; ") + ". Possible local format change or incomplete data; readings may be incomplete. This does not establish that a CLI update caused it."
}

// InspectFormat checks only the envelope and the fields that make an accounting
// record recognizable. Metadata, tool output and private reasoning envelopes are
// intentionally ignored. A new envelope is distinct from malformed JSON.
func InspectFormat(p Parser, b []byte, events []Event, parseErr error) FormatStats {
	s := FormatStats{Lines: 1, Parsed: int64(len(events))}
	for _, event := range events {
		if u, ok := event.(Usage); ok && u.Input+u.Output+u.CacheRead+u.CacheWrite > 0 {
			s.UsageRecords++
		}
	}
	if parseErr != nil {
		s.Malformed = 1
		return s
	}
	if validated, ok := p.(interface{ FormatValidated() bool }); ok && validated.FormatValidated() {
		return s
	}
	f, ok := p.(FormatParser)
	if !ok {
		return s
	}
	var envelope struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
		Message json.RawMessage `json:"message"`
		Data    json.RawMessage `json:"data"`
	}
	if json.Unmarshal(b, &envelope) != nil {
		s.Malformed = 1
		return s
	}
	unknown, shape := false, false
	supplementary := func(positive, valid bool) {
		shape = !valid
		if positive && valid {
			s.SupplementaryRecords = 1
		}
	}
	switch f.FormatKind() {
	case "claude-transcript":
		switch envelope.Type {
		case "started", "failed", "result":
			// Agent-job ledgers share the projects tree, but are not transcript or
			// API-result records. Require their identity envelope before ignoring them.
			var ledger struct {
				Key     string `json:"key"`
				AgentID string `json:"agentId"`
			}
			unknown = json.Unmarshal(b, &ledger) != nil || ledger.Key == "" || ledger.AgentID == ""
		case "cost-state":
			supplementary(claudeSupplement(b))
		case "assistant":
			var message struct {
				ID    string                     `json:"id"`
				Model string                     `json:"model"`
				Usage map[string]json.RawMessage `json:"usage"`
			}
			if json.Unmarshal(envelope.Message, &message) != nil {
				shape = true
				break
			}
			if len(message.Usage) > 0 && message.Model != "<synthetic>" {
				known := false
				for _, key := range []string{"input_tokens", "output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"} {
					if _, ok := message.Usage[key]; ok {
						known = true
					}
				}
				shape = !known
			}
		case "user", "system", "progress", "file-history-snapshot", "queue-operation", "summary", "custom-title", "ai-title", "agent-name", "last-prompt", "pr-link", "saved_hook_context", "hook_progress",
			"attachment", "api-request", "api-request-blob", "api-request-shape", "mode", "permission-mode", "session-owner", "atis-latch", "isolation-latch", "tools-used", "file-history-delta", "launched", "fork-context-ref", "relocated", "worktree-state":
		default:
			unknown = true
		}
	case "codex-rollout":
		switch envelope.Type {
		case "token_usage_record":
			supplementary(codexSupplement(envelope.Payload))
		case "session_meta", "turn_context", "compacted", "inter_agent_communication_metadata", "world_state":
		case "event_msg", "response_item":
			var payload struct {
				Type string          `json:"type"`
				Info json.RawMessage `json:"info"`
			}
			if json.Unmarshal(envelope.Payload, &payload) != nil {
				shape = true
				break
			}
			if envelope.Type == "event_msg" {
				switch payload.Type {
				case "token_count":
					if len(payload.Info) > 0 && string(payload.Info) != "null" {
						var info map[string]json.RawMessage
						if json.Unmarshal(payload.Info, &info) != nil {
							shape = true
						} else {
							raw, exists := info["total_token_usage"]
							shape = !exists || unfamiliarCounters(raw, "input_tokens", "output_tokens", "total_tokens", "cached_input_tokens", "reasoning_output_tokens")
						}
					}
					// Known lifecycle/tool envelopes from Codex protocol EventMsg are
					// listed at https://github.com/openai/codex/blob/main/codex-rs/protocol/src/protocol.rs.
					// They are
				// intentionally ignored here; accounting remains token_count.
				case "user_message", "agent_message", "agent_reasoning", "agent_reasoning_raw_content", "task_started", "task_complete", "turn_started", "turn_complete", "turn_aborted", "context_compacted", "item_started", "item_completed", "error", "warning", "shutdown_complete", "thread_name_updated", "session_configured", "entered_review_mode", "exited_review_mode", "collab_agent_spawn_begin", "collab_agent_spawn_end", "collab_agent_interaction_begin", "collab_agent_interaction_end", "collab_waiting_begin", "collab_waiting_end", "collab_close_begin", "collab_close_end",
					"auth_recovery_started", "auth_recovery_completed", "guardian_warning", "realtime_conversation_started", "realtime_conversation_realtime", "realtime_conversation_closed", "realtime_conversation_sdp", "model_reroute", "model_verification", "turn_moderation_metadata", "safety_buffering", "thread_rolled_back", "thread_settings_applied", "agent_reasoning_section_break", "environment_connected", "environment_disconnected", "thread_goal_updated", "thread_queue_changed", "mcp_startup_update", "mcp_startup_complete", "mcp_tool_call_begin", "mcp_tool_call_end", "web_search_begin", "web_search_end", "image_generation_begin", "image_generation_end", "exec_command_begin", "exec_command_output_delta", "terminal_interaction", "exec_command_end", "view_image_tool_call", "exec_approval_request", "request_permissions", "request_user_input", "dynamic_tool_call_request", "dynamic_tool_call_response", "elicitation_request", "elicitation_abandoned", "apply_patch_approval_request", "guardian_assessment", "deprecation_notice", "stream_error", "patch_apply_begin", "patch_apply_updated", "patch_apply_end", "turn_diff", "realtime_conversation_list_voices_response", "plan_update", "raw_response_item", "raw_response_completed", "hook_started", "hook_completed", "agent_message_content_delta", "plan_delta", "reasoning_content_delta", "reasoning_raw_content_delta", "collab_resume_begin", "collab_resume_end", "sub_agent_activity":
				default:
					unknown = true
				}
			} else {
				switch payload.Type {
				case "message", "reasoning", "function_call", "function_call_output", "custom_tool_call", "custom_tool_call_output", "local_shell_call", "local_shell_call_output", "web_search_call", "image_generation_call", "compaction", "additional_tools", "agent_message":
				default:
					unknown = true
				}
			}
		default:
			unknown = true
		}
	case "copilot-events":
		switch envelope.Type {
		case "session.usage_checkpoint":
			supplementary(copilotSupplement(envelope.Data))
		case "model.message":
			supplementary(copilotMessageAccounting(envelope.Data))
		case "model.model_call_success":
			var data map[string]json.RawMessage
			if json.Unmarshal(envelope.Data, &data) != nil {
				shape = true
				break
			}
			_, usage := data["responseUsage"]
			_, quota := data["quotaSnapshots"]
			shape = (!usage && !quota) || unfamiliarCounters(data["responseUsage"], "prompt_tokens", "completion_tokens", "prompt_tokens_details")
		case "session.usage_info", "session.start", "session.resume", "session.end", "session.idle", "session.error", "session.info", "session.warning", "session.truncation", "session.compaction_start", "session.compaction_complete", "session.shutdown", "session.model_change", "session.mode_changed", "session.plan_changed", "session.title_changed", "user.message", "assistant.message", "assistant.message_delta", "assistant.reasoning", "assistant.reasoning_delta", "assistant.turn_start", "assistant.turn_end", "assistant.usage", "assistant.intent", "tool.execution_start", "tool.execution_complete", "tool.execution_partial_result", "tool.execution_progress", "model.model_call_start", "model.model_call_failure", "pending_messages.modified", "skill.invoked", "subagent.started", "subagent.completed", "subagent.failed", "hook.start", "hook.end", "permission.requested", "permission.completed", "session.binary_asset", "model.turn_started", "model.model_call_started", "model.captured_assignment_context", "model.turn_ended", "model.response", "model.messages_snapshot", "system.message", "system.notification", "model.turn_failed":
		default:
			unknown = true
		}
	}
	if unknown {
		s.Unknown = 1
	}
	if shape {
		s.UnreadableShape = 1
	}
	return s
}

// Missing/null counters can mean accounting is not available yet. A nonempty
// object that has none of the supported counter fields is a different shape.
func unfamiliarCounters(raw json.RawMessage, known ...string) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var values map[string]json.RawMessage
	if json.Unmarshal(raw, &values) != nil {
		return true
	}
	if len(values) == 0 {
		return false
	}
	for _, name := range known {
		if _, ok := values[name]; ok {
			return false
		}
	}
	return true
}
