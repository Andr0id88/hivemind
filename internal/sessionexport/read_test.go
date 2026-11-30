package sessionexport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTranscript(t *testing.T, rows ...any) string {
	t.Helper()
	var b strings.Builder
	for _, r := range rows {
		v, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(v)
		b.WriteByte('\n')
	}
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(b.String()), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestReadFullCodexTranscript(t *testing.T) {
	long := strings.Repeat("ordinary text ", 900) + "END-OF-FULL-TEXT"
	out := strings.Repeat("line of tool output\n", 30) + "OUTPUT-END token=secret-at-end"
	path := writeTranscript(t,
		map[string]any{"type": "session_meta", "payload": map[string]any{"id": "s", "cwd": "/fixture"}},
		map[string]any{"timestamp": "2026-01-01T00:00:00Z", "type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": long}}}},
		map[string]any{"timestamp": "2026-01-01T00:00:01Z", "type": "response_item", "payload": map[string]any{"type": "function_call", "name": "exec_command", "call_id": "c", "arguments": `{"cmd":"echo ` + long + `"}`}},
		map[string]any{"timestamp": "2026-01-01T00:00:02Z", "type": "response_item", "payload": map[string]any{"type": "function_call_output", "call_id": "c", "output": "Process exited with code 7\nOutput:\n" + out}},
		map[string]any{"timestamp": "2026-01-01T00:00:03Z", "type": "response_item", "payload": map[string]any{"type": "message", "role": "assistant", "channel": "final", "content": []any{map[string]any{"type": "output_text", "text": long}}}},
	)
	doc, err := Read("codex", "s", path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(p.Markdown, "END-OF-FULL-TEXT") != 3 {
		t.Fatal("turn/command text truncated")
	}
	if !strings.Contains(p.Markdown, "OUTPUT-END") || !strings.Contains(p.Markdown, "Exit code: 7") {
		t.Fatal("lost output or exit")
	}
	if strings.Contains(p.Markdown, "secret-at-end") {
		t.Fatal("unmasked tail")
	}
}

func rawTranscript(t *testing.T, rows ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(rows, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func quote(s string) string { b, _ := json.Marshal(s); return string(b) }
func TestFullClaudeAndCopilot(t *testing.T) {
	full := strings.Repeat("text ", 2000) + "FULL-TAIL"
	output := strings.Repeat("output line\n", 100) + "RESULT-TAIL token=private-tail"
	for _, who := range []string{"claude", "copilot"} {
		t.Run(who, func(t *testing.T) {
			var rows []string
			if who == "claude" {
				rows = []string{
					`{"type":"user","uuid":"p","sessionId":"s","timestamp":"2026-01-01T00:00:00Z","message":{"content":` + quote(full) + `}}`,
					`{"type":"assistant","sessionId":"s","timestamp":"2026-01-01T00:00:01Z","message":{"id":"tools","content":[{"type":"tool_use","id":"read","name":"Read","input":{"file_path":"/fixture/text"}},{"type":"tool_use","id":"shell","name":"Bash","input":{"command":` + quote(full) + `}}]}}`,
					`{"type":"user","sessionId":"s","timestamp":"2026-01-01T00:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"read","content":` + quote(output) + `},{"type":"tool_result","tool_use_id":"shell","is_error":true,"content":"Exit code 2\nfailed command"}]}}`,
					`{"type":"assistant","sessionId":"s","timestamp":"2026-01-01T00:00:03Z","message":{"id":"answer","stop_reason":"end_turn","content":[{"type":"text","text":"older streamed revision"}]}}`,
					`{"type":"assistant","sessionId":"s","timestamp":"2026-01-01T00:00:03Z","message":{"id":"answer","stop_reason":"end_turn","content":[{"type":"text","text":` + quote(full) + `}]}}`,
				}
			} else {
				rows = []string{
					`{"type":"session.start","data":{"sessionId":"s","context":{"cwd":"/fixture"}}}`,
					`{"type":"user.message","id":"p","timestamp":"2026-01-01T00:00:00Z","data":{"content":` + quote(full) + `}}`,
					`{"type":"tool.execution_start","timestamp":"2026-01-01T00:00:01Z","data":{"toolCallId":"r","toolName":"view","arguments":{"path":"/fixture/text"}}}`,
					`{"type":"tool.execution_complete","timestamp":"2026-01-01T00:00:02Z","data":{"toolCallId":"r","success":true,"result":{"content":` + quote(output) + `}}}`,
					`{"type":"tool.execution_start","timestamp":"2026-01-01T00:00:02Z","data":{"toolCallId":"c","toolName":"bash","arguments":{"command":` + quote(full) + `}}}`,
					`{"type":"tool.execution_complete","timestamp":"2026-01-01T00:00:03Z","data":{"toolCallId":"c","success":true,"shellExecution":{"exitCode":2},"result":{"content":"failed command"}}}`,
					`{"type":"assistant.message","id":"answer","timestamp":"2026-01-01T00:00:04Z","data":{"content":` + quote(full) + `}}`,
				}
			}
			doc, err := Read(who, "s", rawTranscript(t, rows...))
			if err != nil {
				t.Fatal(err)
			}
			p, err := Render(doc)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(p.Markdown, "FULL-TAIL") != 3 {
				t.Fatal("full text missing")
			}
			if !strings.Contains(p.Markdown, "RESULT-TAIL") || !strings.Contains(p.Markdown, "Exit code: 2") {
				t.Fatal("output or status missing")
			}
			if strings.Contains(p.Markdown, "private-tail") || strings.Contains(p.Markdown, "older streamed revision") {
				t.Fatal("unmasked or obsolete content")
			}
		})
	}
}
func TestFullExportDoesNotDropOlderRows(t *testing.T) {
	rows := make([]string, 5002)
	for i := range rows {
		rows[i] = fmt.Sprintf(`{"type":"user.message","id":"p%d","timestamp":"2026-01-01T00:00:00Z","data":{"content":"prompt %d"}}`, i, i)
	}
	doc, err := Read("copilot", "s", rawTranscript(t, rows...))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Entries) != 5002 || doc.Entries[0].Text != "prompt 0" {
		t.Fatal("older entries dropped")
	}
}
func TestExportRejectsIncompleteOrUnsupportedSources(t *testing.T) {
	for _, tc := range []struct{ name, who, raw string }{
		{"malformed", "codex", `{"type":`},
		{"empty", "claude", ``},
		{"wrong session", "copilot", `{"type":"session.start","data":{"sessionId":"other"}}`},
		{"image content", "codex", `{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,fixture"}]}}`},
		{"orphan output", "codex", `{"type":"response_item","payload":{"type":"function_call_output","call_id":"missing","output":"lost context"}}`},
		{"unknown agent", "unsupported", `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Read(tc.who, "s", rawTranscript(t, tc.raw)); err == nil {
				t.Fatal("reported complete export")
			}
		})
	}
	if _, err := Read("codex", "s", ""); err == nil {
		t.Fatal("missing source accepted")
	}
	if _, err := Read("codex", "s", filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("failed read accepted")
	}
}
func TestExportCodexBackgroundCompletion(t *testing.T) {
	doc, err := Read("codex", "s", rawTranscript(t,
		`{"type":"response_item","timestamp":"2026-01-01T00:00:00Z","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"run checks"}]}}`,
		`{"type":"response_item","timestamp":"2026-01-01T00:00:01Z","payload":{"type":"function_call","name":"exec_command","call_id":"run","arguments":"{\"cmd\":\"go test\"}"}}`,
		`{"type":"response_item","timestamp":"2026-01-01T00:00:02Z","payload":{"type":"function_call_output","call_id":"run","output":"Process running with session ID 12\nOutput:\nfirst chunk"}}`,
		`{"type":"response_item","timestamp":"2026-01-01T00:00:03Z","payload":{"type":"function_call","name":"write_stdin","call_id":"follow","arguments":"{\"session_id\":12}"}}`,
		`{"type":"response_item","timestamp":"2026-01-01T00:00:04Z","payload":{"type":"function_call_output","call_id":"follow","output":"Process exited with code 9\nOutput:\nlast chunk"}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Exit code: 9", "first chunk", "last chunk"} {
		if !strings.Contains(p.Markdown, want) {
			t.Fatal("missing", want)
		}
	}
}

func TestClaudeFinalRevisionAndBlockedCommand(t *testing.T) {
	doc, err := Read("claude", "s", rawTranscript(t,
		`{"type":"user","uuid":"p","sessionId":"s","timestamp":"2026-01-01T00:00:00Z","message":{"content":"run a command"}}`,
		`{"type":"assistant","sessionId":"s","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m","content":[{"type":"text","text":"obsolete final candidate"}]}}`,
		`{"type":"assistant","sessionId":"s","timestamp":"2026-01-01T00:00:01Z","message":{"id":"m","stop_reason":"tool_use","content":[{"type":"text","text":"tool preamble"},{"type":"tool_use","id":"c","name":"Bash","input":{"command":"echo check"}}]}}`,
		`{"type":"user","sessionId":"s","timestamp":"2026-01-01T00:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"c","is_error":true,"content":"User refused execution"}]}}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Render(doc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.Markdown, "obsolete final candidate") || !strings.Contains(p.Markdown, "tool preamble") {
		t.Fatal("lost revised visible tool preamble or retained obsolete text")
	}
	if !strings.Contains(p.Markdown, "Blocked before execution") || !strings.Contains(p.Markdown, "Bash (failed)") {
		t.Fatal("lost refusal or tool failure")
	}
}
func TestExportLimitsFailInsteadOfTruncating(t *testing.T) {
	path := filepath.Join(t.TempDir(), "huge.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(maxTranscriptBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if _, err = Read("codex", "s", path); err == nil {
		t.Fatal("oversized transcript accepted")
	}
	if _, err = Render(Session{Entries: []Entry{{Kind: "prompt", Text: strings.Repeat("a", (8<<20)+1)}}}); err == nil {
		t.Fatal("oversized document silently shortened")
	}
}

func TestExportIncludesVisibleAssistantToolPreambles(t *testing.T) {
	for _, tc := range []struct{ who, line string }{
		{"codex", `{"type":"response_item","timestamp":"2026-01-01T00:00:01Z","payload":{"type":"message","id":"a","role":"assistant","channel":"commentary","content":[{"type":"output_text","text":"visible tool preamble"}]}}`},
		{"copilot", `{"type":"assistant.message","id":"a","timestamp":"2026-01-01T00:00:01Z","data":{"content":"visible tool preamble","toolRequests":[{"toolCallId":"c","name":"view","arguments":{}}]}}`},
	} {
		t.Run(tc.who, func(t *testing.T) {
			doc, err := Read(tc.who, "s", rawTranscript(t, tc.line))
			if err != nil {
				t.Fatal(err)
			}
			p, err := Render(doc)
			if err != nil || !strings.Contains(p.Markdown, "visible tool preamble") {
				t.Fatal("missing visible commentary", err)
			}
		})
	}
}
