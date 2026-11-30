// Package claude reads Claude Code's transcripts for token usage, and the
// statusline tap's file for quota.
//
// Claude Code does not write its plan limits to disk. It hands them to the
// statusline command on stdin, which is where internal/tap picks them up and
// appends one line per refresh to a file of Hivemind's own. That file is a
// Source here like any transcript.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/shellcmd"
)

// Adapter is Claude Code.
type Adapter struct {
	// Home is Claude Code's data directory, normally ~/.claude.
	Home string
	// TapPath is the file internal/tap appends to. Empty means no quota.
	TapPath string
}

// New returns the adapter for this user, honouring CLAUDE_CONFIG_DIR.
func New(tapPath string) *Adapter {
	home := os.Getenv("CLAUDE_CONFIG_DIR")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".claude")
		}
	}
	return &Adapter{Home: home, TapPath: tapPath}
}

func (a *Adapter) ID() string   { return "claude" }
func (a *Adapter) Name() string { return agent.DisplayName("claude") }

func (a *Adapter) Probe(ctx context.Context) agent.Probe {
	bin, ver := agent.FindBinary(ctx, "claude")
	_, err := os.Stat(filepath.Join(a.Home, "projects"))
	return agent.Probe{Found: bin != "" || err == nil, Binary: bin, Version: ver, DataDir: a.Home}
}

// Sources is every transcript under projects/, subagent transcripts
// included -- they are real usage -- plus the tap file if it exists.
func (a *Adapter) Sources() ([]agent.Source, error) {
	var out []agent.Source
	root := filepath.Join(a.Home, "projects")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return nil // an unreadable subdirectory costs only itself
		}
		if !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			out = append(out, agent.Source{Path: path, NewParser: newTranscriptParser})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// history.jsonl is already one line per prompt typed, with the session
	// and the directory.
	if hist := filepath.Join(a.Home, "history.jsonl"); fileExists(hist) {
		out = append(out, agent.Source{Path: hist, NewParser: newHistoryParser})
	}
	if a.TapPath != "" {
		if _, err := os.Stat(a.TapPath); err == nil {
			out = append(out, agent.Source{Path: a.TapPath, NewParser: newTapParser})
		}
	}
	return out, nil
}

type transcriptLine struct {
	Type        string    `json:"type"`
	IsSidechain bool      `json:"isSidechain"`
	SessionID   string    `json:"sessionId"`
	Cwd         string    `json:"cwd"`
	RequestID   string    `json:"requestId"`
	Timestamp   time.Time `json:"timestamp"`
	Message     struct {
		ID         string          `json:"id"`
		StopReason string          `json:"stop_reason"`
		Model      string          `json:"model"`
		Content    json.RawMessage `json:"content"`
		Usage      *struct {
			Input         int64 `json:"input_tokens"`
			CacheCreation int64 `json:"cache_creation_input_tokens"`
			CacheSplit    struct {
				OneHour int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
			CacheRead     int64 `json:"cache_read_input_tokens"`
			Output        int64 `json:"output_tokens"`
			OutputDetails struct {
				Thinking int64 `json:"thinking_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	} `json:"message"`
}

type transcriptParser struct{ fullText bool }

func newTranscriptParser() agent.Parser { return transcriptParser{} }

// assistantMarker lets most lines skip JSON decoding entirely: user turns and
// tool results are the bulk of a transcript and carry no usage.
var assistantMarker = []byte(`"type":"assistant"`)

// titleMarkers find the events that name a session: custom-title, ai-title
// and agent-name.
var titleMarkers = [][]byte{[]byte(`-title"`), []byte(`"agent-name"`)}

func (p transcriptParser) Line(b []byte) ([]agent.Event, error) {
	// No whole-line json.Valid: it read every byte of every line, most of
	// which carry nothing, and the lines that are decoded are checked by
	// json.Unmarshal anyway. An object's braces still catch a line cut off
	// while it was written, or one that is no JSON at all.
	if len(b) < 2 || b[0] != '{' || b[len(b)-1] != '}' {
		return nil, errors.New("not JSON")
	}
	for _, m := range titleMarkers {
		if bytes.Contains(b, m) {
			return titleEvent(b)
		}
	}
	if bytes.Contains(b, toolResultMarker) && bytes.Contains(b, userMarker) {
		return toolResults(b)
	}
	if !bytes.Contains(b, assistantMarker) {
		return nil, nil
	}
	var l transcriptLine
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	if l.Type != "assistant" {
		return nil, nil
	}
	cmds := commands(l)
	// Text-only final messages are answers. Tool rounds and thinking blocks are
	// deliberately excluded; older transcripts may omit stop_reason.
	if !l.IsSidechain && l.Message.ID != "" && (l.Message.StopReason == "" || l.Message.StopReason == "end_turn" || l.Message.StopReason == "stop_sequence") {
		var parts []struct{ Type, Text string }
		if json.Unmarshal(l.Message.Content, &parts) == nil {
			var texts []string
			tools := false
			for _, part := range parts {
				if part.Type == "tool_use" {
					tools = true
				}
				if part.Type == "text" {
					texts = append(texts, part.Text)
				}
			}
			if text := strings.TrimSpace(strings.Join(texts, "\n")); !tools && text != "" {
				cmds = append(cmds, agent.Answer{Agent: "claude", Key: l.Message.ID + "/" + l.RequestID, Session: l.SessionID, Project: l.Cwd, At: l.Timestamp.UTC(), Text: p.text(text)})
			}
		}
	}
	u := l.Message.Usage
	if u == nil || l.Message.ID == "" {
		return cmds, nil
	}
	if u.Input+u.Output+u.CacheCreation+u.CacheRead == 0 {
		return nil, nil // synthetic messages: errors, interruptions
	}
	// One API message is written across several lines while it streams, all
	// with the same id and request; the key makes ingest keep one row.
	return append(cmds, agent.Usage{
		Agent: "claude", Key: l.Message.ID + "/" + l.RequestID,
		Session: l.SessionID, Project: l.Cwd, Model: l.Message.Model, At: l.Timestamp.UTC(),
		Input: u.Input, Output: u.Output, CacheRead: u.CacheRead, CacheWrite: u.CacheCreation, CacheWrite1h: u.CacheSplit.OneHour,
		Reasoning: u.OutputDetails.Thinking,
	}), nil
}

var (
	toolResultMarker = []byte(`"tool_result"`)
	userMarker       = []byte(`"type":"user"`)
)

// shells are Claude's tools that run a shell command, writers those that
// write a file.
var (
	shells  = map[string]bool{"Bash": true, "Monitor": true}
	writers = map[string]bool{"Write": true, "Edit": true, "MultiEdit": true, "NotebookEdit": true}
)

// commands are the shell commands an assistant line asks to run. A tool
// call id is unique, so a session resumed or forked into a second file
// does not count a command twice.
func commands(l transcriptLine) []agent.Event {
	var parts []struct {
		Type  string `json:"type"`
		ID    string `json:"id"`
		Name  string `json:"name"`
		Input struct {
			Command      string `json:"command"`
			FilePath     string `json:"file_path"`
			NotebookPath string `json:"notebook_path"`
		} `json:"input"`
	}
	if json.Unmarshal(l.Message.Content, &parts) != nil {
		return nil
	}
	var out []agent.Event
	for _, p := range parts {
		if p.Type != "tool_use" || p.ID == "" {
			continue
		}
		switch {
		case shells[p.Name] && strings.TrimSpace(p.Input.Command) != "":
			out = append(out, agent.Command{Agent: "claude", Key: p.ID, Session: l.SessionID,
				Dir: l.Cwd, At: l.Timestamp.UTC(), Text: p.Input.Command, Tool: p.Name})
		case writers[p.Name] && p.Input.FilePath+p.Input.NotebookPath != "":
			out = append(out, agent.FileWrite{Agent: "claude", Key: p.ID, Session: l.SessionID,
				Path: shellcmd.Abs(p.Input.FilePath+p.Input.NotebookPath, l.Cwd), At: l.Timestamp.UTC(), Tool: p.Name})
		}
	}
	return out
}

var exitPrefix = regexp.MustCompile(`^Exit code (-?\d+)`)

// toolResults are how tool calls ended: from is_error and the first bytes
// of the result alone ("Exit code 1"), never what the command printed. A
// failure without an exit code never ran (a permission, a rejection, a
// hook). A command started in the background has not ended. A result for
// a call that was no command changes nothing in the store.
func toolResults(b []byte) ([]agent.Event, error) {
	// One decode of the line: the parts straight into their struct, and
	// each result's content kept raw, since only its first bytes matter.
	var l struct {
		Type    string `json:"type"`
		Message struct {
			Content []struct {
				Type      string          `json:"type"`
				ToolUseID string          `json:"tool_use_id"`
				IsError   bool            `json:"is_error"`
				Content   json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		var te *json.UnmarshalTypeError
		if !errors.As(err, &te) {
			return nil, err
		}
		return nil, nil // content as a plain string: a prompt, no results
	}
	if l.Type != "user" {
		return nil, nil
	}
	var out []agent.Event
	for _, p := range l.Message.Content {
		if p.Type != "tool_result" || p.ToolUseID == "" {
			continue
		}
		head := resultHead(p.Content)
		if strings.HasPrefix(head, "Command running in background") {
			continue
		}
		r := agent.CommandResult{Agent: "claude", Key: p.ToolUseID}
		switch m := exitPrefix.FindStringSubmatch(head); {
		case m != nil:
			r.Exit, _ = strconv.Atoi(m[1])
			r.Failed = r.Exit != 0
		case p.IsError:
			r.Exit, r.Blocked = -1, true
		}
		out = append(out, r)
	}
	return out, nil
}

// headLen is how much of a result is looked at: enough for "Exit code N"
// and "Command running in background".
const headLen = 64

// resultHead is the first bytes of a tool result's text: a string, or the
// first text part. Only the head is decoded: a result can be megabytes.
func resultHead(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) > 0 && raw[0] == '[' {
		var parts []struct {
			Text json.RawMessage `json:"text"`
		}
		if json.Unmarshal(raw, &parts) != nil || len(parts) == 0 {
			return ""
		}
		raw = bytes.TrimSpace(parts[0].Text)
	}
	return stringHead(raw, headLen)
}

// stringHead is up to n bytes of a JSON string literal, decoded. Escapes
// are read as far as the head needs; a \u escape ends the head early,
// which no prefix the head is compared with contains.
func stringHead(raw []byte, n int) string {
	if len(raw) < 2 || raw[0] != '"' {
		return ""
	}
	var out []byte
	for i := 1; i < len(raw) && len(out) < n; i++ {
		c := raw[i]
		switch {
		case c == '"':
			return string(out)
		case c != '\\':
			out = append(out, c)
			continue
		}
		if i+1 >= len(raw) {
			break
		}
		i++
		switch raw[i] {
		case 'n':
			out = append(out, '\n')
		case 't':
			out = append(out, '\t')
		case 'r':
			out = append(out, '\r')
		case '"', '\\', '/':
			out = append(out, raw[i])
		default: // \u, \b, \f
			return string(out)
		}
	}
	return string(out)
}

func titleEvent(b []byte) ([]agent.Event, error) {
	var e struct {
		Type        string `json:"type"`
		SessionID   string `json:"sessionId"`
		CustomTitle string `json:"customTitle"`
		AITitle     string `json:"aiTitle"`
		AgentName   string `json:"agentName"`
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	var title string
	var rank int
	switch e.Type {
	case "custom-title":
		title, rank = e.CustomTitle, agent.RankUser
	case "agent-name":
		title, rank = e.AgentName, agent.RankAgent
	case "ai-title":
		title, rank = e.AITitle, agent.RankGenerated
	default:
		return nil, nil // a tool result that happens to contain the marker
	}
	title = strings.TrimSpace(title)
	if title == "" || e.SessionID == "" {
		return nil, nil
	}
	return []agent.Event{agent.Title{Agent: "claude", Session: e.SessionID, Title: title, Rank: rank}}, nil
}

type historyParser struct{}

func newHistoryParser() agent.Parser { return historyParser{} }

func (historyParser) Line(b []byte) ([]agent.Event, error) {
	var h struct {
		Display   *string `json:"display"`
		Timestamp int64   `json:"timestamp"`
		Project   string  `json:"project"`
		SessionID string  `json:"sessionId"`
	}
	if err := json.Unmarshal(b, &h); err != nil {
		return nil, err
	}
	// Old history lines predate session ids and cannot be resumed.
	if h.SessionID == "" || h.Display == nil || h.Timestamp == 0 {
		return nil, nil
	}
	return []agent.Event{agent.Prompt{
		Agent: "claude", Key: h.SessionID + "@" + strconv.FormatInt(h.Timestamp, 10),
		Session: h.SessionID, Project: h.Project, At: time.UnixMilli(h.Timestamp).UTC(),
		Text: agent.Cap(*h.Display),
	}}, nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// TapLine is one line of the tap file. internal/tap writes it; it is defined
// here, beside the parser that reads it, so the two cannot drift.
type TapLine struct {
	At         time.Time                  `json:"at"`
	Model      string                     `json:"model,omitempty"`
	RateLimits map[string]json.RawMessage `json:"rate_limits"`
}

// tapWindows maps the statusline's window keys to display names, in the
// order they are shown. Keys not listed (spend_limit, oauth apps) are skipped.
var tapWindows = []struct{ key, name string }{
	{"five_hour", "5h"},
	{"seven_day", "7d"},
	{"seven_day_opus", "7d Opus"},
	{"seven_day_sonnet", "7d Sonnet"},
}

type tapParser struct{}

func newTapParser() agent.Parser { return tapParser{} }

func (tapParser) Line(b []byte) ([]agent.Event, error) {
	var l TapLine
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	var out []agent.Event
	for _, w := range tapWindows {
		raw, ok := l.RateLimits[w.key]
		if !ok || string(raw) == "null" {
			continue
		}
		var v struct {
			Used     *float64 `json:"used_percentage"`
			ResetsAt float64  `json:"resets_at"`
		}
		if err := json.Unmarshal(raw, &v); err != nil || v.Used == nil {
			continue
		}
		q := agent.Quota{Agent: "claude", Window: w.name, ObservedAt: l.At.UTC(), UsedPct: *v.Used}
		if v.ResetsAt > 0 {
			q.ResetsAt = time.Unix(int64(v.ResetsAt), 0).UTC()
		}
		out = append(out, q)
	}
	return out, nil
}

func (p transcriptParser) text(s string) string {
	if p.fullText {
		return s
	}
	return agent.Cap(s)
}
