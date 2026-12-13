// Package timeline is a session step by step: each prompt, assistant turn
// and tool call, with its time, tokens, cost (Claude only), the files it
// touched and whether it failed. It reads each agent's transcript
// formats, and keeps only the first lines of a tool's output: they can hold
// secrets, and the timeline never leaves the machine.
package timeline

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/shellcmd"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/takeover"
)

type Kind string

const (
	Prompt Kind = "prompt"
	Turn   Kind = "turn"
	Tool   Kind = "tool"
)

// Row is one step.
type Row struct {
	At         time.Time `json:"at"`
	Kind       Kind      `json:"kind"`
	Text       string    `json:"text"`           // a prompt's or turn's start; what a tool call does
	Tool       string    `json:"tool,omitempty"` // the tool's name
	Files      []string  `json:"files,omitempty"`
	Failed     bool      `json:"failed,omitempty"`
	Input      int64     `json:"input,omitempty"` // not counting cache reads
	Output     int64     `json:"output,omitempty"`
	CacheRead  int64     `json:"cacheRead,omitempty"`
	CacheWrite int64     `json:"cacheWrite,omitempty"`
	Cost       float64   `json:"cost,omitempty"`
	HasCost    bool      `json:"hasCost,omitempty"`
	Detail     string    `json:"detail,omitempty"` // the first lines of a tool's output

	id    string // a tool call's id, to match its result; a turn's message id
	msg   string // the Claude message a tool call was made in
	model string
	w1h   int64
}

const (
	maxText    = 400
	maxDetail  = 300
	nDetail    = 3
	maxRows    = 5000
	maxRecord  = 64 << 20
	readBuffer = 1 << 20
)

func short(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxText {
		return s
	}
	n := maxText
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// firstLines is the start of a tool's output: three lines, 300 bytes.
func firstLines(s string) string {
	ls := strings.SplitN(strings.TrimSpace(s), "\n", nDetail+1)
	more := len(ls) > nDetail
	if more {
		ls = ls[:nDetail]
	}
	out := strings.Join(ls, "\n")
	if len(out) > maxDetail {
		n := maxDetail
		for n > 0 && !utf8.RuneStart(out[n]) {
			n--
		}
		out, more = out[:n], true
	}
	if more {
		out += " …"
	}
	return out
}

type reader struct {
	rows   []Row
	dir    string
	prices *pricing.Table
	agent  string
	calls  map[string]int // tool call id → row
	turns  map[string]int // Claude message id → row
	// Codex's running totals: each token_count is its change from the
	// last, as the ingest reads them; a repeated total is no new call.
	prev codexTotals
	// Copilot reports a call's usage before the turn it made: it waits
	// here for the next step.
	pending *usage
}

type codexTotals struct {
	Input  int64 `json:"input_tokens"`
	Cached int64 `json:"cached_input_tokens"`
	Output int64 `json:"output_tokens"`
	Total  int64 `json:"total_tokens"`
}

type usage struct {
	at              time.Time
	in, cached, out int64
}

func (r *reader) add(row Row) int {
	r.rows = append(r.rows, row)
	i := len(r.rows) - 1
	if u := r.pending; u != nil && row.Kind != Prompt {
		r.pending = nil
		r.charge(i, *u)
	}
	return i
}

func (r *reader) charge(i int, u usage) {
	row := &r.rows[i]
	row.Input += max(0, u.in-u.cached)
	row.CacheRead += u.cached
	row.Output += u.out
}

func (r *reader) file(row *Row, p string) {
	p = strings.TrimSpace(p)
	if p == "" {
		return
	}
	if filepath.IsAbs(p) && r.dir != "" {
		if rel, err := filepath.Rel(r.dir, p); err == nil && !strings.HasPrefix(rel, "..") {
			p = rel
		}
	}
	for _, f := range row.Files {
		if f == p {
			return
		}
	}
	row.Files = append(row.Files, p)
}

// tokens puts a model call's usage on the step it made: the last row, or a
// turn of its own when the last row is a prompt.
func (r *reader) tokens(u usage) {
	i := len(r.rows) - 1
	if i < 0 || r.rows[i].Kind == Prompt {
		r.rows = append(r.rows, Row{At: u.at, Kind: Turn})
		i = len(r.rows) - 1
	}
	r.charge(i, u)
}

func (r *reader) price() {
	if r.agent != "claude" || r.prices == nil {
		return
	}
	for i := range r.rows {
		row := &r.rows[i]
		if row.model == "" {
			continue
		}
		row.Cost, row.HasCost = r.prices.Cost(agent.Usage{Model: row.model, Input: row.Input, Output: row.Output,
			CacheRead: row.CacheRead, CacheWrite: row.CacheWrite, CacheWrite1h: row.w1h})
	}
}

// Result is a transcript's steps, oldest first: the newest 5000, how many
// older ones were left out, and Note, when set, a line on the steps that
// are not rows at all (Gemini's tool calls).
type Result struct {
	Rows    []Row
	Dropped int
	Note    string
}

// ReadSteps reads a transcript's steps.
func ReadSteps(agentID, path, dir string, prices *pricing.Table) (Result, error) {
	switch agentID {
	case "gemini":
		return readAntigravity(path)
	case "opencode":
		return readOpencode(path, dir)
	}
	rows, dropped, err := readTranscript(agentID, path, dir, prices)
	return Result{Rows: rows, Dropped: dropped}, err
}

// Read is a transcript's steps, oldest first: the newest 5000, and how many
// older ones were left out.
func Read(agentID, path, dir string, prices *pricing.Table) ([]Row, int, error) {
	r, err := ReadSteps(agentID, path, dir, prices)
	return r.Rows, r.Dropped, err
}

func readTranscript(agentID, path, dir string, prices *pricing.Table) ([]Row, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	r := &reader{dir: dir, prices: prices, agent: agentID, calls: map[string]int{}, turns: map[string]int{}}
	var line func([]byte)
	switch agentID {
	case "claude":
		line = r.claude
	case "codex":
		line = r.codex
	case "copilot":
		line = r.copilot
	default:
		return nil, 0, errors.New("unknown agent " + agentID)
	}
	wanted := markers[agentID]
	br := bufio.NewReaderSize(f, readBuffer)
	for {
		b, err := br.ReadBytes('\n')
		if len(b) > 0 && len(b) <= maxRecord && wants(b, wanted) {
			line(b)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
	}
	if u := r.pending; u != nil && len(r.rows) > 0 {
		r.tokens(*u)
	}
	if agentID == "claude" {
		r.fold()
	}
	r.price()
	dropped := max(0, len(r.rows)-maxRows)
	return r.rows[dropped:], dropped, nil
}

// readAgy reads an Antigravity conversation; a test stands in for agy.
var readAgy = antigravity.ReadForView

// readAntigravity is an Antigravity conversation's prompts and replies,
// read through the adapter. Its tool calls are not decoded (their payload
// has no published schema), and agy reports no tokens, so its rows carry
// neither; the note says how many steps are left out, as the export and the
// takeover do. A step that cannot be decoded is left out, as a line that
// does not parse is for the other agents; a database that cannot be read at
// all, or that agy kept writing, is an error.
func readAntigravity(path string) (Result, error) {
	c, err := readAgy(path)
	if err != nil && !antigravity.OnlyStepErrors(err) {
		// Not read, read partway, or agy was writing it: never shown as
		// a shorter conversation.
		return Result{}, err
	}
	var rows []Row
	for _, t := range c.Turns {
		kind := Turn
		if t.User {
			kind = Prompt
		}
		rows = append(rows, Row{At: t.At, Kind: kind, Text: short(t.Text)})
	}
	dropped := max(0, len(rows)-maxRows)
	r := Result{Rows: rows[dropped:], Dropped: dropped}
	if other := c.Steps - len(c.Turns); other > 0 {
		steps := "steps"
		if other == 1 {
			steps = "step"
		}
		r.Note = fmt.Sprintf("Only prompts and replies are shown for Gemini conversations: %d other %s (tool calls, their output, and steps Hivemind does not read) are not in this timeline.", other, steps)
	}
	return r, nil
}

// markers let most lines skip decoding: file snapshots, queue operations
// and progress lines are most of a big transcript and no step.
var markers = map[string][][]byte{
	"claude":  {[]byte(`"type":"user"`), []byte(`"type":"assistant"`), []byte(`"queued_command"`)},
	"codex":   {[]byte(`"response_item"`), []byte(`"user_message"`), []byte(`"token_count"`)},
	"copilot": {[]byte(`"user.message"`), []byte(`"assistant.message"`), []byte(`"tool.execution_`), []byte(`"model.model_call_success"`)},
}

func wants(b []byte, ms [][]byte) bool {
	for _, m := range ms {
		if bytes.Contains(b, m) {
			return true
		}
	}
	return false
}

// readLike are tools whose output is a file's contents: the first lines of
// a .env or a kubeconfig are the secret, so they keep no detail unless the
// call failed (then the output is the error).
func readLike(row Row) bool {
	switch row.Tool {
	case "Read", "NotebookRead", "view", "read", "read_file":
		return true
	}
	for _, p := range []string{"reading ", "running cat", "running head", "running tail", "running less", "running bat", "running sed"} {
		if strings.HasPrefix(row.Text, p) {
			return true
		}
	}
	return false
}

// result sets a tool row's outcome and the first lines of its output.
func (r *reader) result(i int, failed bool, out string) {
	row := &r.rows[i]
	row.Failed = failed
	if readLike(*row) && !failed {
		row.Detail = ""
		return
	}
	row.Detail = firstLines(out)
}

// fold drops a Claude turn that said nothing and only called tools: its
// tokens go to the first tool call it made, which is the step they paid
// for. A turn that only thought stays, as "(thinking)".
func (r *reader) fold() {
	out := r.rows[:0]
	for i := 0; i < len(r.rows); i++ {
		row := r.rows[i]
		if row.Kind == Turn && row.Text == "" && row.id != "" {
			for j := i + 1; j < len(r.rows); j++ {
				if r.rows[j].Kind == Tool && r.rows[j].msg == row.id {
					t := &r.rows[j]
					t.Input, t.Output, t.CacheRead, t.CacheWrite, t.w1h, t.model = row.Input, row.Output, row.CacheRead, row.CacheWrite, row.w1h, row.model
					row.Kind = "" // folded
					break
				}
			}
		}
		if row.Kind != "" {
			out = append(out, row)
		}
	}
	r.rows = out
}

func ts(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

// notPrompt is what Claude writes in a user turn that I did not type.
func notPrompt(t string) bool { return !agent.HumanPrompt(t) }

// resultText is a tool result's content: a string, or text parts.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	json.Unmarshal(raw, &parts)
	var out []string
	for _, p := range parts {
		if p.Type == "text" || p.Type == "output_text" || p.Type == "input_text" || p.Type == "" {
			out = append(out, p.Text)
		}
	}
	return strings.Join(out, "\n")
}

func (r *reader) claude(b []byte) {
	var d struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Sidechain bool   `json:"isSidechain"`
		Meta      bool   `json:"isMeta"`
		Summary   bool   `json:"isCompactSummary"`
		APIError  bool   `json:"isApiErrorMessage"`
		// Who wrote a user line: "human", or a peer, a coordinator, a task
		// notification. Only mine are prompts.
		Origin *struct {
			Kind string `json:"kind"`
		} `json:"origin"`
		// A prompt typed while Claude was busy waits as a queued command.
		Attachment *struct {
			Type   string `json:"type"`
			Mode   string `json:"commandMode"`
			Prompt string `json:"prompt"`
		} `json:"attachment"`
		Message struct {
			ID      string          `json:"id"`
			Model   string          `json:"model"`
			Content json.RawMessage `json:"content"`
			Usage   *struct {
				Input         int64 `json:"input_tokens"`
				Output        int64 `json:"output_tokens"`
				CacheRead     int64 `json:"cache_read_input_tokens"`
				CacheCreation int64 `json:"cache_creation_input_tokens"`
				Split         struct {
					OneHour int64 `json:"ephemeral_1h_input_tokens"`
				} `json:"cache_creation"`
			} `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(b, &d) != nil || d.Sidechain || d.Meta || d.Summary {
		return
	}
	at := ts(d.Timestamp)
	var text string
	var parts []struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Text      string          `json:"text"`
		Input     map[string]any  `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
		IsError   bool            `json:"is_error"`
		Content   json.RawMessage `json:"content"`
	}
	if json.Unmarshal(d.Message.Content, &text) != nil {
		json.Unmarshal(d.Message.Content, &parts)
	}
	switch d.Type {
	case "attachment":
		if a := d.Attachment; a != nil && a.Type == "queued_command" && a.Mode == "prompt" {
			if t := strings.TrimSpace(a.Prompt); !notPrompt(t) && (d.Origin == nil || d.Origin.Kind == "human") {
				r.add(Row{At: at, Kind: Prompt, Text: short(t)})
			}
		}
	case "user":
		var typed []string
		if text != "" {
			typed = append(typed, text)
		}
		for _, p := range parts {
			switch p.Type {
			case "text":
				typed = append(typed, p.Text)
			case "tool_result":
				if i, ok := r.calls[p.ToolUseID]; ok {
					r.result(i, p.IsError, resultText(p.Content))
				}
			}
		}
		if t := strings.TrimSpace(strings.Join(typed, "\n")); !notPrompt(t) && (d.Origin == nil || d.Origin.Kind == "human") {
			r.add(Row{At: at, Kind: Prompt, Text: short(t)})
		}
	case "assistant":
		if d.APIError || d.Message.Model == "<synthetic>" {
			return
		}
		// One API message streams over several lines with the same id: one
		// turn, with the usage of its last line.
		i, ok := r.turns[d.Message.ID]
		if !ok || d.Message.ID == "" {
			i = r.add(Row{At: at, Kind: Turn, id: d.Message.ID, model: d.Message.Model})
			r.turns[d.Message.ID] = i
		}
		if u := d.Message.Usage; u != nil {
			row := &r.rows[i]
			row.Input, row.Output, row.CacheRead, row.CacheWrite, row.w1h = u.Input, u.Output, u.CacheRead, u.CacheCreation, u.Split.OneHour
		}
		for _, p := range parts {
			switch p.Type {
			case "text":
				if t := strings.TrimSpace(p.Text); t != "" {
					row := &r.rows[i]
					row.Text = short(strings.TrimSpace(row.Text + "\n" + t))
				}
			case "tool_use":
				if _, seen := r.calls[p.ID]; seen {
					continue
				}
				row := Row{At: at, Kind: Tool, Tool: p.Name, Text: attention.Describe(p.Name, p.Input), id: p.ID, msg: d.Message.ID}
				switch p.Name {
				case "Edit", "Write", "MultiEdit":
					f, _ := p.Input["file_path"].(string)
					r.file(&row, f)
				case "NotebookEdit":
					f, _ := p.Input["notebook_path"].(string)
					r.file(&row, f)
				}
				r.calls[p.ID] = r.add(row)
			}
		}
	}
}

// codexFailed reads a command's exit from its output, as the command
// index does.
func codexFailed(tool, out string) bool {
	_, failed, _ := shellcmd.CodexExit(tool, out)
	return failed
}

// codexOutput is what a command printed: exec_command's output follows a
// header of chunk id, wall time and exit.
func codexOutput(out string) string {
	if _, after, ok := strings.Cut(out, "\nOutput:\n"); ok {
		return after
	}
	return out
}

func (r *reader) codex(b []byte) {
	var d struct {
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Payload   struct {
			Type      string          `json:"type"`
			Role      string          `json:"role"`
			Name      string          `json:"name"`
			CallID    string          `json:"call_id"`
			Arguments string          `json:"arguments"`
			Input     string          `json:"input"`
			Message   string          `json:"message"`
			Output    json.RawMessage `json:"output"`
			Action    struct {
				Command []any `json:"command"`
			} `json:"action"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			Info *struct {
				Total codexTotals `json:"total_token_usage"`
			} `json:"info"`
		} `json:"payload"`
	}
	if json.Unmarshal(b, &d) != nil {
		return
	}
	at, p := ts(d.Timestamp), d.Payload
	switch {
	case d.Type == "event_msg" && p.Type == "user_message":
		// The prompt as typed; the response_item user message carries the
		// injected context too.
		if t := strings.TrimSpace(p.Message); t != "" {
			r.add(Row{At: at, Kind: Prompt, Text: short(t)})
		}
	case d.Type == "event_msg" && p.Type == "token_count" && p.Info != nil:
		cur, base := p.Info.Total, r.prev
		if cur.Total < base.Total {
			base = codexTotals{} // the counter restarted
		}
		if cur.Total > base.Total {
			r.tokens(usage{at: at, in: cur.Input - base.Input, cached: cur.Cached - base.Cached, out: cur.Output - base.Output})
		}
		r.prev = cur
	case d.Type != "response_item":
	case p.Type == "message" && p.Role == "assistant":
		var text []string
		for _, c := range p.Content {
			if c.Type == "output_text" {
				text = append(text, c.Text)
			}
		}
		if t := strings.TrimSpace(strings.Join(text, "\n")); t != "" {
			r.add(Row{At: at, Kind: Turn, Text: short(t)})
		}
	case p.Type == "function_call" || p.Type == "custom_tool_call":
		row := Row{At: at, Kind: Tool, Tool: p.Name, Text: attention.DescribeCodex(p.Name, p.Arguments, p.Input), id: p.CallID}
		patch := p.Input
		if p.Name == "apply_patch" && patch == "" {
			var a struct {
				Input string `json:"input"`
			}
			json.Unmarshal([]byte(p.Arguments), &a)
			patch = a.Input
		} else if p.Name != "apply_patch" {
			var a struct {
				Cmd string `json:"cmd"`
			}
			json.Unmarshal([]byte(p.Arguments), &a)
			patch = ""
			if strings.HasPrefix(strings.TrimSpace(a.Cmd), "apply_patch") {
				patch = a.Cmd
			}
		}
		takeover.PatchFiles(patch, func(f string) { r.file(&row, f) })
		r.calls[p.CallID] = r.add(row)
	case p.Type == "local_shell_call":
		row := Row{At: at, Kind: Tool, Tool: "shell", Text: attention.Describe("shell", map[string]any{"command": p.Action.Command}), id: p.CallID}
		if len(p.Action.Command) >= 2 && p.Action.Command[0] == "apply_patch" {
			if s, ok := p.Action.Command[1].(string); ok {
				takeover.PatchFiles(s, func(f string) { r.file(&row, f) })
			}
		}
		r.calls[p.CallID] = r.add(row)
	case p.Type == "function_call_output" || p.Type == "custom_tool_call_output" || p.Type == "local_shell_call_output":
		if i, ok := r.calls[p.CallID]; ok {
			out := resultText(p.Output)
			r.result(i, codexFailed(r.rows[i].Tool, out), codexOutput(out))
		}
	}
}

func (r *reader) copilot(b []byte) {
	var d struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Data      struct {
			Content    string          `json:"content"`
			ToolCallID string          `json:"toolCallId"`
			ToolName   string          `json:"toolName"`
			Arguments  json.RawMessage `json:"arguments"`
			Success    *bool           `json:"success"`
			Result     struct {
				Content string `json:"content"`
			} `json:"result"`
			Shell *struct {
				ExitCode int `json:"exitCode"`
			} `json:"shellExecution"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
			CallID string `json:"callId"`
			Usage  struct {
				Prompt     int64 `json:"prompt_tokens"`
				Completion int64 `json:"completion_tokens"`
				Details    struct {
					Cached int64 `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
			} `json:"responseUsage"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &d) != nil {
		return
	}
	at := ts(d.Timestamp)
	switch d.Type {
	case "user.message":
		if t := strings.TrimSpace(d.Data.Content); t != "" {
			r.add(Row{At: at, Kind: Prompt, Text: short(t)})
		}
	case "assistant.message":
		if t := strings.TrimSpace(d.Data.Content); t != "" {
			r.add(Row{At: at, Kind: Turn, Text: short(t)})
		}
	case "model.model_call_success":
		// The usage of the call that makes the next turn or tool call: it
		// is written before them. As the ingest, only a real call (callId).
		if d.Data.CallID == "" {
			return
		}
		u := d.Data.Usage
		next := usage{at: at, in: u.Prompt, cached: u.Details.Cached, out: u.Completion}
		if r.pending != nil {
			r.tokens(*r.pending) // two calls in a row: the first on the last step
		}
		r.pending = &next
	case "tool.execution_start":
		row := Row{At: at, Kind: Tool, Tool: d.Data.ToolName, Text: attention.DescribeRaw(d.Data.ToolName, d.Data.Arguments), id: d.Data.ToolCallID}
		var patch string
		if json.Unmarshal(d.Data.Arguments, &patch) != nil {
			var a struct {
				Path, FilePath, Input, Command string
			}
			var m map[string]any
			if json.Unmarshal(d.Data.Arguments, &m) == nil {
				a.Path, _ = m["path"].(string)
				a.FilePath, _ = m["file_path"].(string)
				a.Input, _ = m["input"].(string)
				a.Command, _ = m["command"].(string)
			}
			switch d.Data.ToolName {
			case "apply_patch":
				patch = a.Input
			case "edit", "create", "write", "str_replace_editor", "str_replace", "insert":
				if a.Command != "view" {
					r.file(&row, a.Path+a.FilePath)
				}
			}
		}
		if d.Data.ToolName == "apply_patch" {
			takeover.PatchFiles(patch, func(f string) { r.file(&row, f) })
		}
		r.calls[d.Data.ToolCallID] = r.add(row)
	case "tool.execution_complete":
		if i, ok := r.calls[d.Data.ToolCallID]; ok {
			// A shell command that exited non-zero still reports success.
			failed := d.Data.Success != nil && !*d.Data.Success || d.Data.Shell != nil && d.Data.Shell.ExitCode != 0
			out := d.Data.Result.Content
			if out == "" && d.Data.Error != nil {
				out = d.Data.Error.Message
			}
			r.result(i, failed, out)
		}
	}
}
