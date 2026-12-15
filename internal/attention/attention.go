// Package attention tells, from the end of a session's own file, whether
// the agent is working, has finished its turn, or is waiting for the user to
// allow something. Copilot CLI records a permission request; Claude Code and
// Codex do not, so for them a tool call left unanswered with nothing running
// is reported as a probable permission prompt, and marked as a guess.
// Antigravity's agy keeps no transcript; its run status says working or
// finished, and nothing says it waits for a permission (antigravity.go).
package attention

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/claudehook"
	"github.com/Andr0id88/hivemind/internal/contextwindow"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/progress"
	"github.com/Andr0id88/hivemind/internal/store"
)

type State string

const (
	Working    State = "working"
	Idle       State = "idle"       // the turn is over: the agent waits for the next prompt
	Pending    State = "pending"    // a tool call has no result yet: running, or waiting for a yes
	Permission State = "permission" // waiting for the user to allow a tool
	Ready      State = "ready"      // running, but no prompt yet: no transcript to read
)

// Status is what the end of the file says.
type Status struct {
	State State     `json:"state"`
	Tool  string    `json:"tool,omitempty"` // the tool, or the kind of permission asked
	Since time.Time `json:"since"`
	Exact bool      `json:"exact"` // the file said so; false when inferred
	Why   string    `json:"why"`
	// Activity is what it is doing, in a few words: "editing store.go",
	// "running go test", "thinking". Never a tool's arguments themselves.
	Activity string `json:"activity,omitempty"`
	// Background is how many tasks the session started in the background
	// (async subagents, background shells, monitors, workflows) have not
	// reported yet.
	Background int `json:"background,omitempty"`

	bg       []Launch // unreported background tasks; for Background
	launches []Launch // those Background counted
}

// TailBytes is how much of a session file is read: the end, where the
// current turn is. A huge transcript costs no more than this.
const TailBytes = 256 << 10

// Read classifies the tail of a session file.
func Read(agentID, path string) (Status, error) {
	ls, st, err := tail(path)
	if err != nil {
		return Status{}, err
	}
	return classify(agentID, ls, st), nil
}

func classify(agentID string, ls []string, st os.FileInfo) Status {
	out := Classify(agentID, ls)
	if out.Since.IsZero() { // nothing readable in the tail (one huge line): the file's own time
		out.Since = st.ModTime()
	}
	return out
}

// tail is the whole lines at the end of a session file, where the current
// turn is: a huge transcript costs no more than TailBytes.
func tail(path string) ([]string, os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	off := st.Size() - TailBytes
	if off < 0 {
		off = 0
	}
	b, err := io.ReadAll(io.NewSectionReader(f, off, st.Size()-off))
	if err != nil {
		return nil, nil, err
	}
	if off > 0 { // the first line is cut
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	var ls []string
	for _, l := range bytes.Split(b, []byte("\n")) {
		if len(bytes.TrimSpace(l)) > 0 {
			ls = append(ls, string(l))
		}
	}
	return ls, st, nil
}

func ts(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

type call struct {
	name string
	at   time.Time
	what string // describe()
}

// Classify reads one agent's lines, oldest first.
func Classify(agentID string, lines []string) Status {
	switch agentID {
	case "claude":
		return claude(lines)
	case "codex":
		return codex(lines)
	case "copilot":
		return copilot(lines)
	case "subagent": // a Claude subagent's own file, every line a sidechain
		return subagent(lines)
	}
	return Status{State: Working}
}

func finish(pending map[string]call, order []string, idle *time.Time, last time.Time) Status {
	for i := len(order) - 1; i >= 0; i-- {
		if c, ok := pending[order[i]]; ok {
			return Status{State: Pending, Tool: c.name, Since: c.at, Why: "waiting on " + c.name, Activity: c.what}
		}
	}
	if idle != nil {
		return Status{State: Idle, Since: *idle, Exact: true, Why: "finished its turn"}
	}
	return Status{State: Working, Since: last, Why: "working", Activity: "thinking"}
}

// Launch is a tool call that went on in the background after its result:
// it reports with a <task-notification> naming the call.
type Launch struct {
	Call string    // the tool_use id; its <task-notification> names it
	Tool string    // Agent, Bash, Monitor, …
	ID   string    // the task's own id (agentId, backgroundTaskId, taskId), which TaskStop names
	What string    // describe() of the call
	At   time.Time // when its result said it went to the background
}

// Launches are the background tasks Background counted, oldest first.
func (s Status) Launches() []Launch { return s.launches }

// notified is the call a <task-notification> reports on.
var notified = regexp.MustCompile(`<tool-use-id>([^<]+)</tool-use-id>`)

// notifiedTask is the task a <task-notification> reports on, by its own id.
var notifiedTask = regexp.MustCompile(`<task-id>([^<]+)</task-id>`)

// backgrounded is the id of the task a tool result says went on in the
// background, from Claude Code's own record of the result; "" if it did not.
func backgrounded(tool string, raw json.RawMessage) (string, bool) {
	var r struct {
		IsAsync    bool   `json:"isAsync"`
		Status     string `json:"status"`
		Background string `json:"backgroundTaskId"` // Bash: run_in_background, or backgrounded at its timeout
		Task       string `json:"taskId"`           // Workflow, Monitor (and TaskUpdate, the to-do list)
		Agent      string `json:"agentId"`
		Resumed    string `json:"resumedAgentId"` // SendMessage waking a subagent
	}
	if len(raw) == 0 || json.Unmarshal(raw, &r) != nil {
		return "", false
	}
	switch {
	case r.Background != "":
		return r.Background, true
	case r.IsAsync || r.Status == "async_launched" || r.Status == "forked":
		return r.Agent + r.Task, true
	case r.Resumed != "":
		return r.Resumed, true
	case r.Task != "" && tool == "Monitor":
		return r.Task, true
	}
	return "", false
}

func claude(lines []string) Status {
	pending := map[string]call{}
	var order []string
	var idle *time.Time
	var last time.Time
	bg := newTracker() // what went to the background, and its reports
	stop := func(at time.Time) { idle, last, pending = &at, at, map[string]call{} }
	for _, l := range lines {
		var d struct {
			Type      string `json:"type"`
			Subtype   string `json:"subtype"`
			Sidechain bool   `json:"isSidechain"`
			Meta      bool   `json:"isMeta"`
			Summary   bool   `json:"isCompactSummary"`
			Timestamp string `json:"timestamp"`
			Message   struct {
				StopReason string          `json:"stop_reason"`
				Content    json.RawMessage `json:"content"`
			} `json:"message"`
		}
		bg.line(l)
		// Subagents, Claude's own notes and compaction summaries are not
		// the session's turn.
		if json.Unmarshal([]byte(l), &d) != nil || d.Sidechain || d.Meta || d.Summary {
			continue
		}
		at := ts(d.Timestamp)
		var parts []struct {
			Type      string         `json:"type"`
			ID        string         `json:"id"`
			Name      string         `json:"name"`
			Text      string         `json:"text"`
			ToolUseID string         `json:"tool_use_id"`
			Input     map[string]any `json:"input"`
		}
		var text string
		if json.Unmarshal(d.Message.Content, &text) != nil {
			json.Unmarshal(d.Message.Content, &parts)
		}
		switch d.Type {
		case "assistant":
			last = at
			for _, p := range parts {
				if p.Type == "tool_use" {
					pending[p.ID] = call{p.Name, at, describe(p.Name, p.Input)}
					order = append(order, p.ID)
				}
			}
			if d.Message.StopReason == "end_turn" {
				idle = &at
			} else {
				idle = nil
			}
		case "user":
			results := false
			for _, p := range parts {
				switch {
				case p.Type == "tool_result":
					delete(pending, p.ToolUseID)
					results = true
				case p.Type == "text" && text == "":
					text = p.Text
				}
			}
			t := strings.TrimSpace(text)
			switch {
			case results:
				last = at
			case strings.HasPrefix(t, "[Request interrupted by user"):
				stop(at) // Esc: the turn is over
			case strings.HasPrefix(t, "<command-") || strings.HasPrefix(t, "<local-command-"):
				// a slash command's own lines: not a prompt to the model
			default: // a new prompt: the agent is at work again
				idle, last = nil, at
				pending = map[string]call{}
			}
		case "system":
			if d.Subtype == "turn_duration" || d.Subtype == "local_command" {
				stop(at)
			}
		}
	}
	s := finish(pending, order, idle, last)
	s.bg = bg.launches()
	return s
}

// lasting are background tools whose task may never end by itself.
var lasting = map[string]bool{"Bash": true, "Monitor": true}

// Background counts the background tasks a session started since its
// process did (one from before, after claude -r, died with the old
// process and never reports). A turn that is over with some still running
// is not waiting for the user: the agent takes the next turn itself when
// they report.
func Background(s Status, started time.Time) Status {
	var kept []Launch
	for _, l := range s.bg {
		if !l.At.Before(started) {
			kept = append(kept, l)
		}
	}
	s.bg, s.launches, s.Background = nil, kept, len(kept)
	// Only work that ends by itself holds the turn: a background shell or
	// monitor may run for good (a dev server, a port-forward, tail -f), so
	// with only those running the session waits for the user.
	n := 0
	for _, l := range kept {
		if !lasting[l.Tool] {
			n++
		}
	}
	if s.State == Idle && n > 0 {
		why := "waiting on a background task"
		if n > 1 {
			why = fmt.Sprintf("waiting on %d background tasks", n)
		}
		s.State, s.Why, s.Activity = Working, why, why
	}
	return s
}

func codex(lines []string) Status {
	pending := map[string]call{}
	var order []string
	var idle *time.Time
	var last time.Time
	for _, l := range lines {
		var d struct {
			Timestamp string `json:"timestamp"`
			Type      string `json:"type"`
			Payload   struct {
				Type      string `json:"type"`
				Name      string `json:"name"`
				CallID    string `json:"call_id"`
				Arguments string `json:"arguments"`
				Input     string `json:"input"`
				Action    struct {
					Command []any `json:"command"`
				} `json:"action"`
			} `json:"payload"`
		}
		if json.Unmarshal([]byte(l), &d) != nil {
			continue
		}
		at := ts(d.Timestamp)
		switch d.Payload.Type {
		case "local_shell_call":
			pending[d.Payload.CallID] = call{"shell", at, describe("shell", map[string]any{"command": d.Payload.Action.Command})}
			order = append(order, d.Payload.CallID)
			idle, last = nil, at
		case "function_call", "custom_tool_call":
			pending[d.Payload.CallID] = call{d.Payload.Name, at, codexWhat(d.Payload.Name, d.Payload.Arguments, d.Payload.Input)}
			order = append(order, d.Payload.CallID)
			idle, last = nil, at
		case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
			delete(pending, d.Payload.CallID)
			last = at
		case "task_started", "user_message":
			idle, last = nil, at
		case "task_complete", "turn_aborted":
			idle, last = &at, at
			pending = map[string]call{}
		}
	}
	return finish(pending, order, idle, last)
}

func copilot(lines []string) Status {
	pending := map[string]call{}
	var order []string
	asked := map[string]call{} // requestId -> kind
	var askOrder []string
	var idle *time.Time
	var last time.Time
	for _, l := range lines {
		var d struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Data      struct {
				ToolCallID string          `json:"toolCallId"`
				ToolName   string          `json:"toolName"`
				Arguments  json.RawMessage `json:"arguments"` // an object, or a string (apply_patch)
				RequestID  string          `json:"requestId"`
				Permission struct {
					Kind string `json:"kind"`
				} `json:"permissionRequest"`
			} `json:"data"`
		}
		if json.Unmarshal([]byte(l), &d) != nil {
			continue
		}
		at := ts(d.Timestamp)
		switch d.Type {
		case "tool.execution_start":
			pending[d.Data.ToolCallID] = call{d.Data.ToolName, at, rawWhat(d.Data.ToolName, d.Data.Arguments)}
			order = append(order, d.Data.ToolCallID)
			idle, last = nil, at
		case "tool.execution_complete":
			delete(pending, d.Data.ToolCallID)
			last = at
		case "permission.requested":
			// Only the kind: the request's own text can hold commands and paths.
			asked[d.Data.RequestID] = call{d.Data.Permission.Kind, at, ""}
			askOrder = append(askOrder, d.Data.RequestID)
			last = at
		case "permission.completed":
			delete(asked, d.Data.RequestID)
			last = at
		case "user.message":
			// A new prompt: a request never answered is not still open.
			idle, last = nil, at
			asked, pending = map[string]call{}, map[string]call{}
		case "assistant.turn_start":
			idle, last = nil, at
		case "abort", "session.abort", "assistant.abort":
			idle, last = &at, at
			asked, pending = map[string]call{}, map[string]call{}
		case "assistant.turn_end":
			idle, last = &at, at
		}
	}
	for i := len(askOrder) - 1; i >= 0; i-- {
		if c, ok := asked[askOrder[i]]; ok {
			return Status{State: Permission, Tool: c.name, Since: c.at, Exact: true, Why: "asking permission: " + c.name}
		}
	}
	return finish(pending, order, idle, last)
}

// PendingFor is how long a tool call may stay unanswered, with nothing
// started under the agent, before it is taken for a permission prompt.
const PendingFor = 20 * time.Second

// quick are tools that, once allowed, finish at once or start a process at
// once: unanswered for long with nothing started, they are waiting for a yes.
// Others (MCP tools, web fetches, subagents) can simply take long, and are
// never guessed at.
var quick = map[string]bool{
	"Bash": true, "Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true, // Claude Code
	"shell": true, "exec_command": true, "local_shell": true, "apply_patch": true, // Codex
	"bash": true, "edit": true, "create": true, "write": true, // Copilot CLI
}

// Decide turns a pending call into what it most likely is: still running or
// a permission prompt.
func Decide(s Status, now time.Time, started bool) Status {
	if s.State != Pending {
		return s
	}
	// Only the state and why change: the rest (the background tasks with it) stays.
	if started || !quick[s.Tool] || now.Sub(s.Since) < PendingFor {
		s.State, s.Exact, s.Why = Working, false, "running "+s.Tool
		return s
	}
	s.State, s.Exact, s.Why = Permission, false, "probably asking to use "+s.Tool
	return s
}

// NeedsYou is a status the user has to act on.
func (s Status) NeedsYou() bool { return s.State == Idle || s.State == Permission }

// Item is one running session and what it is doing.
type Item struct {
	Context   *contextwindow.Snapshot `json:"context,omitempty"`
	StartedAt time.Time               `json:"-"`
	Agent     string                  `json:"agent"`
	Session   string                  `json:"session"`
	Project   string                  `json:"project"`
	Title     string                  `json:"title"`
	PID       int                     `json:"pid"`
	Pane      *live.Pane              `json:"pane,omitempty"`
	Discovery string                  `json:"discovery,omitempty"`
	Stale     bool                    `json:"stale,omitempty"`
	// Plan is how far the plan the session runs has come (its SDD ledger);
	// Running is what it runs in the background. Claude sessions only.
	Plan    *progress.Plan `json:"plan,omitempty"`
	Running []Task         `json:"running,omitempty"`
	Status
}

// detail is how far a Claude session's plan has come and what it runs in
// the background; nothing for the other agents.
func detail(agentID, path string, workspaces []string, s Status, home string, started time.Time) (*progress.Plan, []Task) {
	if agentID != "claude" {
		return nil, nil
	}
	return progress.FindIn(workspaces, home, started), Running(path, s.Launches())
}

// Collect is every running session's status, those that need the user
// first (a permission prompt, then a finished turn, longest waiting first).
// full follows each Claude session's whole file, for the app that looks
// every few seconds and keeps what it read; a command that looks once
// (hive status --tmux on every tick) reads only the tail.
func Collect(st *store.Store, lives map[string]live.Live, now time.Time, full bool, hookData ...string) []Item {
	sessions, _ := st.Sessions("", 300)
	info := map[string]store.SessionInfo{}
	for _, s := range sessions {
		info[s.Agent+"/"+s.ID] = s
	}
	var out []Item
	var tree *live.Tree // /proc read once, and only when a call is pending
	home, _ := os.UserHomeDir()
	looked := map[string]bool{}
	for key, l := range lives {
		agentID, id, ok := strings.Cut(key, "/")
		if !ok {
			continue
		}
		in := info[key]
		// A readable transcript can predate its first indexed prompt or
		// fall outside the recent summaries. A daemon thread may also move.
		if in.Project == "" || (l.Discovery == "codex-daemon" && l.Cwd != "") {
			in.Project = l.Cwd
		}
		path := st.SessionFile(agentID, id)
		if path == "" {
			// Running, but nothing to read yet: a new session before its
			// first prompt. It is there, waiting for one.
			status := Status{State: Ready, Since: l.Start, Exact: true, Why: "ready, no prompt yet"}
			if l.Discovery == "codex-daemon" {
				status = withDaemonStatus(status, l)
			}
			out = append(out, Item{Agent: agentID, Session: id, Project: in.Project, PID: l.PID, Pane: l.Pane, StartedAt: l.Start,
				Discovery: l.Discovery, Stale: l.Stale, Status: status})
			continue
		}
		s, ws, err := readSession(agentID, path, full)
		if err != nil {
			if l.Discovery == "codex-daemon" {
				out = append(out, Item{Agent: agentID, Session: id, Project: in.Project, Title: in.Title, PID: l.PID, StartedAt: l.Start,
					Discovery: l.Discovery, Stale: l.Stale, Status: withDaemonStatus(Status{Since: now, Activity: "Transcript unavailable"}, l)})
			}
			continue
		}
		looked[path] = true
		if s.State == Pending && l.Discovery != "codex-daemon" {
			if tree == nil {
				t := live.ReadTree()
				tree = &t
			}
			// Something started under the agent since the call: it runs.
			s = Decide(s, now, tree.SpawnedAfter(l.PID, s.Since.Add(-2*time.Second)))
		}
		s = Background(s, l.Start)
		if l.Discovery == "codex-daemon" {
			s = withDaemonStatus(s, l)
		}
		if agentID == "claude" && len(hookData) > 0 && hookData[0] != "" {
			if notification, err := claudehook.Read(hookData[0], id); err == nil {
				if tree == nil {
					t := live.ReadTree()
					tree = &t
				}
				if !tree.SpawnedAfter(l.PID, notification.At) {
					s = withClaudeHook(s, notification, l.Start, now)
				}
			}
		}
		plan, running := detail(agentID, path, ws, s, home, l.Start)
		out = append(out, Item{Agent: agentID, Session: id, Project: in.Project, Title: in.Title, PID: l.PID, Pane: l.Pane, StartedAt: l.Start, Plan: plan, Running: running, Discovery: l.Discovery, Stale: l.Stale, Status: s})
	}
	if full {
		forget(looked)
	}
	rank := map[State]int{Permission: 0, Idle: 1, Pending: 2, Working: 3, Ready: 4}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].State] != rank[out[j].State] {
			return rank[out[i].State] < rank[out[j].State]
		}
		return out[i].Since.Before(out[j].Since)
	})
	return out
}

func withDaemonStatus(s Status, l live.Live) Status {
	if l.Stale {
		s.State, s.Exact, s.Why = Pending, false, "Codex discovery unavailable; last known session"
		return s
	}
	s.Exact = true
	switch l.RuntimeState {
	case "waitingOnApproval":
		s.State, s.Why = Permission, "Codex reports waiting for approval"
	case "waitingOnUserInput":
		s.State, s.Why = Idle, "Codex reports waiting for input"
	default:
		s.State, s.Why = Working, "Codex reports an active turn"
	}
	return s
}

// describe says what a tool call does in a few words, from its arguments
// but never quoting them: a file's base name, a command's first words (not
// an environment assignment in front of it), a host. Arguments carry
// secrets and internal names.
func describe(tool string, args map[string]any) string {
	str := func(k string) string { v, _ := args[k].(string); return v }
	_ = str
	switch tool {
	case "Grep", "Glob", "grep", "glob", "rg":
		return "searching"
	case "WebFetch", "web_fetch", "fetch":
		return "fetching a page" // never the host: internal machines are named there
	case "exec", "js", "js_repl":
		return "running code"
	}
	for _, k := range []string{"file_path", "notebook_path", "path"} {
		if f := str(k); f != "" {
			verb := "using " + tool + " on"
			switch tool {
			case "Edit", "MultiEdit", "NotebookEdit", "edit", "str_replace_editor", "str_replace":
				verb = "editing"
			case "Write", "create", "write":
				verb = "writing"
			case "Read", "view", "read":
				verb = "reading"
			}
			return verb + " " + path.Base(f)
		}
	}
	if c, ok := args["command"]; ok {
		if w := commandWords(c); w != "" {
			return "running " + w
		}
	}
	switch {
	case tool == "WebSearch" || tool == "web_search":
		return "searching the web"
	case tool == "Task" || tool == "Agent":
		return "running a subagent"
	case strings.HasPrefix(tool, "mcp__"):
		if parts := strings.SplitN(tool, "__", 3); len(parts) == 3 {
			return "using " + parts[1]
		}
	}
	return "using " + tool
}

func codexWhat(tool, arguments, input string) string {
	if tool == "apply_patch" {
		for _, l := range strings.Split(input, "\n") {
			for _, p := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: "} {
				if f, ok := strings.CutPrefix(l, p); ok {
					return "editing " + path.Base(strings.TrimSpace(f))
				}
			}
		}
		return "editing files"
	}
	var args map[string]any
	if json.Unmarshal([]byte(arguments), &args) == nil {
		if _, ok := args["cmd"]; ok && args["command"] == nil {
			args["command"] = args["cmd"]
		}
		return describe(tool, args)
	}
	return describe(tool, nil)
}

// shellWords splits a shell line into segments of words: quotes, $(…) and
// backticks keep their contents in one word, and only unquoted ; & | and
// newlines end a segment. A word that is (or holds) a quote or a
// substitution is marked, so it is never shown.
func shellWords(line string) [][]word {
	var segs [][]word
	var seg []word
	var cur strings.Builder
	quoted, inWord := false, false
	end := func() {
		if inWord {
			seg = append(seg, word{cur.String(), quoted})
		}
		cur.Reset()
		quoted, inWord = false, false
	}
	r := []rune(line)
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			j := i + 1
			for j < len(r) && r[j] != c {
				if c == '"' && r[j] == '\\' {
					j++
				}
				j++
			}
			cur.WriteString(string(r[i:min(j+1, len(r))]))
			quoted, inWord, i = true, true, j
		case c == '$' && i+1 < len(r) && r[i+1] == '(':
			depth, j := 0, i+1
			for ; j < len(r); j++ {
				if r[j] == '(' {
					depth++
				} else if r[j] == ')' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			cur.WriteString(string(r[i:min(j+1, len(r))]))
			quoted, inWord, i = true, true, j
		case c == ';' || c == '&' || c == '|' || c == '\n':
			end()
			if len(seg) > 0 {
				segs = append(segs, seg)
			}
			seg = nil
		case c == ' ' || c == '\t':
			end()
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	end()
	if len(seg) > 0 {
		segs = append(segs, seg)
	}
	return segs
}

type word struct {
	s      string
	quoted bool
}

var (
	programName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,39}$`)
	assignment  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`) // NAME=value, quoted or not
	subcommand  = regexp.MustCompile(`^[a-z][a-z-]{0,15}$`)
	// Programs whose second word is a subcommand, never a host or a value.
	withSubcommands = map[string]bool{
		"git": true, "go": true, "npm": true, "pnpm": true, "yarn": true, "bun": true, "deno": true, "cargo": true,
		"make": true, "just": true, "kubectl": true, "helm": true, "docker": true, "podman": true, "terraform": true,
		"tofu": true, "gh": true, "glab": true, "systemctl": true, "dnf": true, "apt": true, "brew": true, "nix": true,
		"uv": true, "pip": true, "poetry": true, "talosctl": true, "argocd": true, "flux": true, "hive": true, "npx": true,
	}
	setup = map[string]bool{"cd": true, "pushd": true, "popd": true, "export": true, "source": true, ".": true,
		"set": true, "unset": true, "true": true, "sleep": true}
	shells = map[string]bool{"bash": true, "sh": true, "zsh": true, "dash": true}
)

// commandWords names a command without quoting it: the program, and for a
// program with subcommands (git push, go test) the subcommand. Assignments
// in front (NAME=value, which may hold a token), cd/export set-up and
// bash -lc wrappers are skipped; anything that is not a plain program name
// is "a shell command".
func commandWords(c any) string {
	var segs [][]word
	switch v := c.(type) {
	case string:
		segs = shellWords(v)
	case []any:
		var seg []word
		for _, w := range v {
			if s, ok := w.(string); ok {
				seg = append(seg, word{s: s})
			}
		}
		segs = [][]word{seg}
	}
	for _, seg := range segs {
		for len(seg) > 0 && assignment.MatchString(seg[0].s) {
			seg = seg[1:]
		}
		if len(seg) == 0 || (!seg[0].quoted && setup[seg[0].s]) {
			continue
		}
		first := seg[0]
		if first.quoted || !programName.MatchString(path.Base(first.s)) {
			return "a shell command"
		}
		prog := path.Base(first.s)
		switch prog {
		case "for", "while", "until", "if", "case", "function":
			return "a shell script"
		}
		// bash -lc '<script>': the script is the command.
		if shells[prog] && len(seg) >= 3 && strings.HasPrefix(seg[1].s, "-") && strings.Contains(seg[1].s, "c") {
			inner := strings.Trim(seg[2].s, "'\"")
			return commandWords(inner)
		}
		if withSubcommands[prog] && len(seg) > 1 && !seg[1].quoted && subcommand.MatchString(seg[1].s) {
			return prog + " " + seg[1].s
		}
		return prog
	}
	return ""
}

// rawWhat describes a call whose arguments are an object or a string.
func rawWhat(tool string, raw json.RawMessage) string {
	var args map[string]any
	if json.Unmarshal(raw, &args) == nil {
		return describe(tool, args)
	}
	var text string
	json.Unmarshal(raw, &text)
	return codexWhat(tool, "", text)
}

// Describe says what a tool call does in a few words, never quoting its
// arguments: for other views of a transcript, such as a session timeline.
func Describe(tool string, args map[string]any) string { return describe(tool, args) }

// DescribeCodex is Describe for a Codex call: its JSON arguments, or the
// free-form input of a custom tool such as apply_patch.
func DescribeCodex(tool, arguments, input string) string { return codexWhat(tool, arguments, input) }

// DescribeRaw is Describe for arguments that are an object or a string.
func DescribeRaw(tool string, raw json.RawMessage) string { return rawWhat(tool, raw) }
