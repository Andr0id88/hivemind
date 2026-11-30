package contextwindow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var clock = time.Date(2026, 11, 3, 2, 0, 0, 0, time.UTC)

func transcript(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestCodexCurrentContextIsNotCumulativeUsage(t *testing.T) {
	p := transcript(t, `{"timestamp":"2026-11-03T01:59:00Z","type":"turn_context","payload":{"model":"fixture-model"}}
{"timestamp":"2026-11-03T01:59:01Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":9000000},"last_token_usage":{"total_tokens":64000},"model_context_window":128000}}}
{"timestamp":"2026-11-03T01:59:02Z","type":"event_msg","payload":{"type":"token_count","info":null}}
`)
	got := Read("codex", p, "s", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 64000 || got.Limit == nil || *got.Limit != 128000 || got.Stale || got.Model != "fixture-model" {
		t.Fatalf("snapshot=%+v", got)
	}
	// No delta or cumulative fallback when the vendor omits the current reading.
	p = transcript(t, `{"timestamp":"2026-11-03T01:59:00Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":9000000},"model_context_window":128000}}}`)
	got = Read("codex", p, "s", clock.Add(-time.Hour), clock)
	if got.Tokens != nil {
		t.Fatalf("cumulative usage became current context: %+v", got)
	}
}
func TestCompactionInvalidatesEarlierContext(t *testing.T) {
	for _, agent := range []string{"claude", "codex", "copilot"} {
		t.Run(agent, func(t *testing.T) {
			var text string
			switch agent {
			case "claude":
				text = `{"type":"assistant","sessionId":"s","timestamp":"2026-11-03T01:58:00Z","message":{"model":"fixture","usage":{"input_tokens":100,"cache_creation_input_tokens":10000,"cache_read_input_tokens":100000,"output_tokens":500}}}` + "\n" + `{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-03T01:59:00Z"}`
			case "codex":
				text = `{"timestamp":"2026-11-03T01:58:00Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":100000},"model_context_window":128000}}}` + "\n" + `{"timestamp":"2026-11-03T01:59:00Z","type":"compacted","payload":{}}`
			case "copilot":
				text = `{"type":"session.usage_info","timestamp":"2026-11-03T01:58:00Z","data":{"currentTokens":100000,"tokenLimit":128000}}` + "\n" + `{"type":"session.compaction_complete","timestamp":"2026-11-03T01:59:00Z","data":{}}`
			}
			got := Read(agent, transcript(t, text), "s", clock.Add(-time.Hour), clock)
			if got.Tokens != nil || !strings.Contains(got.Reason, "compaction") {
				t.Fatalf("pre-compaction snapshot retained: %+v", got)
			}
		})
	}
}
func TestClaudeUsesLastMainRequestInputAndCacheOnly(t *testing.T) {
	text := `{"type":"assistant","sessionId":"s","timestamp":"2026-11-03T01:58:00Z","message":{"model":"fixture-model","usage":{"input_tokens":100,"cache_creation_input_tokens":1000,"cache_read_input_tokens":10000,"output_tokens":9000}}}` + "\n" + `{"type":"assistant","sessionId":"s","isSidechain":true,"timestamp":"2026-11-03T01:59:00Z","message":{"usage":{"input_tokens":99999}}}`
	got := Read("claude", transcript(t, text), "s", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 11100 || got.Limit != nil || !strings.Contains(got.Source, "request input") {
		t.Fatalf("snapshot=%+v", got)
	}
	if got := Read("claude", transcript(t, text), "other", clock.Add(-time.Hour), clock); got.Tokens != nil {
		t.Fatalf("another session's usage: %+v", got)
	}
}
func TestCopilotOnlyExplicitWindowUsage(t *testing.T) {
	p := transcript(t, `{"type":"model.model_call_success","timestamp":"2026-11-03T01:59:00Z","data":{"responseUsage":{"prompt_tokens":100000,"total_tokens":150000}}}`)
	if got := Read("copilot", p, "s", clock.Add(-time.Hour), clock); got.Tokens != nil {
		t.Fatalf("call usage became live context: %+v", got)
	}
	p = transcript(t, `{"type":"session.usage_info","timestamp":"2026-11-03T01:59:00Z","data":{"currentTokens":0,"tokenLimit":128000}}`)
	got := Read("copilot", p, "s", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 0 || got.Limit == nil {
		t.Fatalf("valid zero must remain known: %+v", got)
	}
}
func TestUnknownMalformedStaleFutureAndPreviousProcess(t *testing.T) {
	for _, test := range []struct {
		name, line   string
		start, now   time.Time
		known, stale bool
	}{
		{"stale", `{"type":"session.usage_info","timestamp":"2026-11-03T01:00:00Z","data":{"currentTokens":100,"tokenLimit":1000}}`, clock.Add(-2 * time.Hour), clock, true, true},
		{"future", `{"type":"session.usage_info","timestamp":"2026-11-03T02:10:00Z","data":{"currentTokens":100,"tokenLimit":1000}}`, clock.Add(-time.Hour), clock, false, false},
		{"previous process", `{"type":"session.usage_info","timestamp":"2026-11-03T01:00:00Z","data":{"currentTokens":100,"tokenLimit":1000}}`, clock.Add(-time.Minute), clock, true, true},
		{"negative", `{"type":"session.usage_info","timestamp":"2026-11-03T01:59:00Z","data":{"currentTokens":-1,"tokenLimit":1000}}`, clock.Add(-time.Hour), clock, false, false},
		{"null", `{"type":"session.usage_info","timestamp":"2026-11-03T01:59:00Z","data":{"currentTokens":null,"tokenLimit":1000}}`, clock.Add(-time.Hour), clock, false, false},
		{"no timestamp", `{"type":"session.usage_info","data":{"currentTokens":100,"tokenLimit":1000}}`, clock.Add(-time.Hour), clock, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := Read("copilot", transcript(t, test.line), "s", test.start, test.now)
			if (got.Tokens != nil) != test.known || got.Stale != test.stale {
				t.Fatalf("snapshot=%+v", got)
			}
		})
	}
	if got := Read("claude", filepath.Join(t.TempDir(), "missing"), "s", clock, clock); got.Error == "" || got.Tokens != nil {
		t.Fatalf("failed read must stay visible: %+v", got)
	}
}
func TestBoundedReadDoesNotParseCutOffPrefix(t *testing.T) {
	text := `{"type":"session.usage_info","timestamp":"2026-11-03T01:59:00Z","data":{"currentTokens":123,"tokenLimit":1000}}` + "\n" + strings.Repeat("x", TailBytes+10) + "\n"
	got := Read("copilot", transcript(t, text), "s", clock.Add(-time.Hour), clock)
	if got.Tokens != nil {
		t.Fatalf("reading must be bounded, got %+v", got)
	}
}

func TestClaudeSyntheticErrorDoesNotReplaceObservedInput(t *testing.T) {
	text := `{"type":"assistant","sessionId":"s","timestamp":"2026-11-03T01:58:00Z","message":{"model":"fixture","usage":{"input_tokens":64000}}}` + "\n" + `{"type":"assistant","sessionId":"s","timestamp":"2026-11-03T01:59:00Z","message":{"model":"<synthetic>","usage":{"input_tokens":0,"output_tokens":0}}}`
	got := Read("claude", transcript(t, text), "s", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 64000 {
		t.Fatalf("synthetic error replaced observation: %+v", got)
	}
}
func TestCodexModelChangeInvalidatesContextEvenWhenEarlierMetadataWasOutsideTail(t *testing.T) {
	text := `{"type":"event_msg","timestamp":"2026-11-03T01:58:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":64000},"model_context_window":128000}}}` + "\n" + `{"type":"turn_context","timestamp":"2026-11-03T01:59:00Z","payload":{"model":"different-model"}}`
	got := Read("codex", transcript(t, text), "s", clock.Add(-time.Hour), clock)
	if got.Tokens != nil {
		t.Fatalf("context attributed to model without observation: %+v", got)
	}
}
