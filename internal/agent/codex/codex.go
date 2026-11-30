// Package codex reads Codex CLI's rollout files for token usage and quota.
//
// Both come from event_msg/token_count lines. Usage there is a running total
// for the session, so each event's usage is its difference from the previous
// total in the same file. Quota is the rate_limits object beside it.
package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// Adapter is Codex CLI.
type Adapter struct {
	Home string // normally ~/.codex
}

// New returns the adapter for this user, honouring CODEX_HOME.
func New() *Adapter {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".codex")
		}
	}
	return &Adapter{Home: home}
}

func (a *Adapter) ID() string   { return "codex" }
func (a *Adapter) Name() string { return agent.DisplayName("codex") }

func (a *Adapter) Probe(ctx context.Context) agent.Probe {
	bin, ver := agent.FindBinary(ctx, "codex")
	_, err := os.Stat(filepath.Join(a.Home, "sessions"))
	return agent.Probe{Found: bin != "" || err == nil, Binary: bin, Version: ver, DataDir: a.Home}
}

func (a *Adapter) Sources() ([]agent.Source, error) {
	var out []agent.Source
	root := filepath.Join(a.Home, "sessions")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if path == root && errors.Is(err, fs.ErrNotExist) {
				return filepath.SkipAll
			}
			return nil
		}
		if !d.IsDir() && strings.HasPrefix(d.Name(), "rollout-") && strings.HasSuffix(path, ".jsonl") {
			p := path
			out = append(out, agent.Source{Path: p, NewParser: func() agent.Parser { return newParser(p) }, Stateful: true})
		}
		return nil
	})
	if idx := filepath.Join(a.Home, "session_index.jsonl"); err == nil {
		if _, serr := os.Stat(idx); serr == nil {
			out = append(out, agent.Source{Path: idx, NewParser: func() agent.Parser { return indexParser{} }})
		}
	}
	return out, err
}

// indexParser reads session_index.jsonl, where a thread the user named keeps
// its name.
type indexParser struct{}

func (indexParser) Line(b []byte) ([]agent.Event, error) {
	var e struct {
		ID         string    `json:"id"`
		ThreadName string    `json:"thread_name"`
		UpdatedAt  time.Time `json:"updated_at"`
	}
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(e.ThreadName)
	if e.ID == "" || name == "" {
		return nil, nil
	}
	return []agent.Event{agent.Title{Agent: "codex", Session: e.ID, Title: name, Rank: agent.RankUser, At: e.UpdatedAt.UTC()}}, nil
}

// injected matches the messages codex itself sends under the user role:
// "# AGENTS.md instructions for ...", <environment_context>, <turn_aborted>.
var injected = regexp.MustCompile(`\A(?:#\s+\S+\.md instructions\b|<[a-z_]+>)`)

var uuidInName = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

type totals struct {
	Input     int64 `json:"input_tokens"`
	Cached    int64 `json:"cached_input_tokens"`
	Output    int64 `json:"output_tokens"`
	Reasoning int64 `json:"reasoning_output_tokens"`
	Total     int64 `json:"total_tokens"`
}

type window struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

type line struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Payload   struct {
		Type    string `json:"type"`
		ID      string `json:"id"`
		Role    string `json:"role"`
		Channel string `json:"channel"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Cwd            string          `json:"cwd"`
		Model          string          `json:"model"`
		Originator     string          `json:"originator"`
		Source         json.RawMessage `json:"source"`
		ParentThreadID string          `json:"parent_thread_id"`
		Info           *struct {
			Total totals `json:"total_token_usage"`
		} `json:"info"`
		RateLimits *struct {
			LimitID   string  `json:"limit_id"`
			LimitName string  `json:"limit_name"`
			Primary   *window `json:"primary"`
			Secondary *window `json:"secondary"`
			PlanType  string  `json:"plan_type"`
		} `json:"rate_limits"`
	} `json:"payload"`
}

// parser carries what a rollout says once and later lines rely on: the
// session, directory and model, and the previous running total.
type parser struct {
	formatValidated     bool
	fullText            bool
	session, cwd, model string
	automated           bool // Codex's own run: a sub-agent or codex exec
	prev                totals
	// The shell commands seen, by call id: one key, or a code-mode script's
	// several. Still-running ones wait here by their cell or session id for
	// the wait or write_stdin that ends them.
	calls   map[string][]string
	tools   map[string]string   // call id -> tool name
	running map[string][]string // "cell 12", "session 3" -> keys
	follow  map[string]string   // a wait or write_stdin call id -> what it follows
}

func newParser(path string) agent.Parser {
	return &parser{session: uuidInName.FindString(filepath.Base(path))}
}

var wanted = [][]byte{[]byte(`"token_count"`), []byte(`"session_meta"`), []byte(`"turn_context"`), []byte(`"role":"user"`), []byte(`"role":"assistant"`)}

var callMarkers = [][]byte{[]byte(`"function_call`), []byte(`"custom_tool_call`), []byte(`"local_shell_call`)}

func (p *parser) Line(b []byte) ([]agent.Event, error) {
	p.formatValidated = false
	for _, m := range callMarkers {
		if bytes.Contains(b, m) {
			// A line that only mentions one (a prompt about this code)
			// goes on to be read as what it is.
			if evs, handled, err := p.command(b); handled || err != nil {
				p.formatValidated = handled && err == nil
				return evs, err
			}
			break
		}
	}
	hit := false
	for _, w := range wanted {
		if bytes.Contains(b, w) {
			hit = true
			break
		}
	}
	if !hit {
		if !json.Valid(b) {
			return nil, errors.New("not JSON")
		}
		return nil, nil
	}
	var l line
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	switch {
	case l.Type == "session_meta":
		if l.Payload.ID != "" {
			p.session = l.Payload.ID
		}
		p.cwd = l.Payload.Cwd
		// Codex's own runs: a sub-agent (a Guardian review) has a source
		// object naming it and a parent thread; codex exec says so as its
		// originator. A session the user drives has source "vscode".
		pl := l.Payload
		p.automated = pl.ParentThreadID != "" || pl.Originator == "codex_exec" ||
			(len(pl.Source) > 0 && pl.Source[0] == '{' && bytes.Contains(pl.Source, []byte(`"subagent"`)))
		return nil, nil
	case l.Type == "turn_context":
		if l.Payload.Model != "" {
			p.model = l.Payload.Model
		}
		if l.Payload.Cwd != "" {
			p.cwd = l.Payload.Cwd
		}
		return nil, nil
	case l.Type == "response_item" && l.Payload.Type == "message" && l.Payload.Role == "assistant" && (l.Payload.Channel == "final" || l.Payload.Channel == ""):
		var parts []string
		for _, c := range l.Payload.Content {
			if c.Type == "output_text" {
				parts = append(parts, c.Text)
			}
		}
		text := strings.TrimSpace(strings.Join(parts, "\n"))
		if text == "" {
			return nil, nil
		}
		key := l.Payload.ID
		if key == "" {
			key = l.Timestamp.UTC().Format(time.RFC3339Nano)
		}
		return []agent.Event{agent.Answer{Agent: "codex", Key: p.session + "/" + key, Session: p.session, Project: p.cwd, At: l.Timestamp.UTC(), Text: p.text(text)}}, nil
	case l.Type == "response_item" && l.Payload.Role == "user":
		return p.prompt(l), nil
	case l.Type != "event_msg" || l.Payload.Type != "token_count":
		return nil, nil
	}

	at := l.Timestamp.UTC()
	var out []agent.Event
	if info := l.Payload.Info; info != nil {
		cur := info.Total
		base := p.prev
		if cur.Total < base.Total {
			base = totals{} // the counter restarted: a new baseline
		}
		if d := cur.Total - base.Total; d > 0 {
			cached := cur.Cached - base.Cached
			out = append(out, agent.Usage{
				Agent: "codex", Session: p.session, Project: p.cwd, Model: p.model, At: at,
				// The running total identifies the turn within the session and
				// is the same on every read of the file.
				Key:       p.session + "#" + strconv.FormatInt(cur.Total, 10) + "@" + at.Format(time.RFC3339Nano),
				Input:     (cur.Input - base.Input) - cached,
				CacheRead: cached,
				Output:    cur.Output - base.Output,
				Reasoning: cur.Reasoning - base.Reasoning,
			})
		}
		p.prev = cur
	}
	// The main limit is "codex"; others limit one model. They are keyed by
	// their limit id, which is stable, and labelled with the model's name
	// ("GPT-5.3-Codex-Spark · 5h"), which some events leave out.
	if rl := l.Payload.RateLimits; rl != nil && rl.LimitID != "" {
		family, label := "", ""
		if rl.LimitID != "codex" {
			family = rl.LimitID + agent.FamilySep
			if rl.LimitName != "" {
				label = rl.LimitName + agent.FamilySep
			}
		}
		for _, w := range []*window{rl.Primary, rl.Secondary} {
			if w == nil {
				continue
			}
			q := agent.Quota{Agent: "codex", Window: family + agent.WindowName(w.WindowMinutes), ObservedAt: at,
				UsedPct: w.UsedPercent, Plan: rl.PlanType}
			if label != "" {
				q.Label = label + agent.WindowName(w.WindowMinutes)
			}
			if w.ResetsAt > 0 {
				q.ResetsAt = time.Unix(w.ResetsAt, 0).UTC()
			}
			out = append(out, q)
		}
	}
	return out, nil
}

func (p *parser) prompt(l line) []agent.Event {
	var parts []string
	for _, c := range l.Payload.Content {
		if c.Text != "" {
			parts = append(parts, c.Text)
		}
	}
	text := strings.TrimSpace(strings.Join(parts, "\n"))
	if text == "" || injected.MatchString(text) {
		return nil
	}
	at := l.Timestamp.UTC()
	return []agent.Event{agent.Prompt{
		Agent: "codex", Key: p.session + "@" + at.Format(time.RFC3339Nano), Session: p.session,
		Project: p.cwd, At: at, Text: p.text(text), Automated: p.automated,
	}}
}

// command is a shell command Codex ran, or how one ended. Its output is
// read for the exit only. handled is false for a line that is no call or
// output at all.
func (p *parser) command(b []byte) (evs []agent.Event, handled bool, err error) {
	var l struct {
		Timestamp time.Time `json:"timestamp"`
		Type      string    `json:"type"`
		Payload   struct {
			Type      string          `json:"type"`
			Name      string          `json:"name"`
			CallID    string          `json:"call_id"`
			Arguments string          `json:"arguments"`
			Input     string          `json:"input"`
			Output    json.RawMessage `json:"output"`
			Action    struct {
				Command []string `json:"command"`
			} `json:"action"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, false, err
	}
	pl := l.Payload
	switch pl.Type {
	case "function_call", "custom_tool_call", "local_shell_call",
		"function_call_output", "custom_tool_call_output", "local_shell_call_output":
	default:
		return nil, false, nil
	}
	if l.Type != "response_item" || pl.CallID == "" {
		return nil, true, nil
	}
	if p.calls == nil {
		p.calls, p.tools, p.running, p.follow = map[string][]string{}, map[string]string{}, map[string][]string{}, map[string]string{}
	}
	at := l.Timestamp.UTC()
	cmd := func(key, text, dir, tool string) agent.Event {
		if dir == "" {
			dir = p.cwd
		}
		p.calls[pl.CallID] = append(p.calls[pl.CallID], key)
		p.tools[pl.CallID] = tool
		return agent.Command{Agent: "codex", Key: key, Session: p.session, Dir: dir, At: at, Text: text, Tool: tool}
	}
	key := p.session + "/" + pl.CallID
	writes := func(patch, dir string) {
		if dir == "" {
			dir = p.cwd
		}
		for i, f := range shellcmd.PatchFiles(patch) {
			evs = append(evs, agent.FileWrite{Agent: "codex", Key: fmt.Sprintf("%s@%d", key, i), Session: p.session,
				Path: shellcmd.Abs(f, dir), At: at, Tool: "apply_patch"})
		}
	}
	switch pl.Type {
	case "local_shell_call":
		if len(pl.Action.Command) >= 2 && pl.Action.Command[0] == "apply_patch" {
			writes(pl.Action.Command[1], "")
		} else if patch, dir, ok := shellcmd.Patch(strings.Join(pl.Action.Command, " "), p.cwd); ok {
			writes(patch, dir) // bash -lc "apply_patch …"
		}
		if t := shellcmd.Text(pl.Action.Command); strings.TrimSpace(t) != "" {
			return append(evs, cmd(key, t, "", "shell")), true, nil
		}
	case "function_call":
		var a struct {
			Cmd       string          `json:"cmd"`
			Command   json.RawMessage `json:"command"`
			Workdir   string          `json:"workdir"`
			CellID    json.RawMessage `json:"cell_id"`
			SessionID json.RawMessage `json:"session_id"`
		}
		json.Unmarshal([]byte(pl.Arguments), &a)
		switch pl.Name {
		case "apply_patch":
			var ap struct {
				Input string `json:"input"`
			}
			json.Unmarshal([]byte(pl.Arguments), &ap)
			writes(ap.Input, "")
			return evs, true, nil
		case "exec_command", "shell", "shell_command", "container.exec":
			text := a.Cmd
			var argv []string
			if text == "" && json.Unmarshal(a.Command, &argv) == nil {
				text = shellcmd.Text(argv)
			} else if text == "" {
				json.Unmarshal(a.Command, &text)
			}
			wd := a.Workdir
			if wd == "" {
				wd = p.cwd
			}
			if patch, dir, ok := shellcmd.Patch(text, wd); ok {
				writes(patch, dir)
			}
			if strings.TrimSpace(text) != "" {
				return append(evs, cmd(key, text, a.Workdir, pl.Name)), true, nil
			}
		case "wait": // a code-mode script that was still running
			p.follow[pl.CallID] = "cell " + strings.Trim(string(a.CellID), `"`)
		case "write_stdin": // an exec_command that was still running
			p.follow[pl.CallID] = "session " + strings.Trim(string(a.SessionID), `"`)
		}
	case "custom_tool_call":
		if pl.Name == "apply_patch" {
			writes(pl.Input, "")
			return evs, true, nil
		}
		if pl.Name == "exec" {
			// Code mode: a script that may run several shell commands, or
			// none (then it is no command at all).
			for i, in := range shellcmd.Script(pl.Input) {
				evs = append(evs, cmd(fmt.Sprintf("%s#%d", key, i), in.Text, in.Workdir, "exec"))
			}
			return evs, true, nil
		}
	default: // an output
		out := outputText(pl.Output)
		keys, tool := p.calls[pl.CallID], p.tools[pl.CallID]
		if f, ok := p.follow[pl.CallID]; ok {
			keys, tool = p.running[f], "wait"
			if strings.HasPrefix(f, "session ") {
				tool = "exec_command"
			}
		}
		if len(keys) == 0 {
			return nil, true, nil
		}
		if id, still := shellcmd.Running(out); still {
			kind := "cell "
			if tool == "exec_command" {
				kind = "session "
			}
			p.running[kind+id] = keys
			return nil, true, nil
		}
		// A script's commands each have their exit, in order; when they
		// do not add up, only the whole is known.
		if codes := shellcmd.ExitCodes(out); (tool == "exec" || tool == "wait") && len(keys) > 1 && len(codes) == len(keys) {
			for i, k := range keys {
				evs = append(evs, agent.CommandResult{Agent: "codex", Key: k, Exit: codes[i], Failed: codes[i] != 0})
			}
			return evs, true, nil
		}
		if exit, failed, ok := shellcmd.CodexExit(tool, out); ok {
			for _, k := range keys {
				evs = append(evs, agent.CommandResult{Agent: "codex", Key: k, Exit: exit, Failed: failed})
			}
		}
	}
	return evs, true, nil
}

// outputText is a tool output: a string, or text parts.
func outputText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Text string `json:"text"`
	}
	json.Unmarshal(raw, &parts)
	var out []string
	for _, p := range parts {
		out = append(out, p.Text)
	}
	return strings.Join(out, "\n")
}

func (p *parser) text(s string) string {
	if p.fullText {
		return s
	}
	return agent.Cap(s)
}
