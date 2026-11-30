// Package copilot reads GitHub Copilot CLI's session events for token usage
// and quota.
//
// Only the 1.0.x layout is read: one directory per session holding
// events.jsonl. Each successful model call carries its token usage and a
// snapshot of every quota the account has.
//
// The adapter never runs the binary. `copilot --version` records a session
// start and shutdown on disk, so probing it on every scan would fill the
// user's session history; the version comes from the newest session.start.
package copilot

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/shellcmd"
)

// Adapter is Copilot CLI.
type Adapter struct {
	Home string // normally ~/.copilot
}

func New() *Adapter {
	home := os.Getenv("COPILOT_HOME")
	if home == "" {
		if h, err := os.UserHomeDir(); err == nil {
			home = filepath.Join(h, ".copilot")
		}
	}
	return &Adapter{Home: home}
}

func (a *Adapter) ID() string   { return "copilot" }
func (a *Adapter) Name() string { return agent.DisplayName("copilot") }

func (a *Adapter) Probe(ctx context.Context) agent.Probe {
	bin, _ := exec.LookPath("copilot")
	_, err := os.Stat(filepath.Join(a.Home, "session-state"))
	return agent.Probe{Found: bin != "" || err == nil, Binary: bin, Version: a.versionFromSessions(), DataDir: a.Home}
}

func (a *Adapter) sessionFiles() []string {
	files, _ := filepath.Glob(filepath.Join(a.Home, "session-state", "*", "events.jsonl"))
	return files
}

// versionFromSessions reads the first line -- session.start -- of the most
// recently written session.
func (a *Adapter) versionFromSessions() string {
	var newest string
	var at time.Time
	for _, f := range a.sessionFiles() {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(at) {
			newest, at = f, st.ModTime()
		}
	}
	if newest == "" {
		return ""
	}
	fh, err := os.Open(newest)
	if err != nil {
		return ""
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	if !sc.Scan() {
		return ""
	}
	var l struct {
		Type string `json:"type"`
		Data struct {
			CopilotVersion string `json:"copilotVersion"`
		} `json:"data"`
	}
	if json.Unmarshal(sc.Bytes(), &l) != nil || l.Type != "session.start" {
		return ""
	}
	return l.Data.CopilotVersion
}

func (a *Adapter) Sources() ([]agent.Source, error) {
	var out []agent.Source
	for _, f := range a.sessionFiles() {
		out = append(out, agent.Source{Path: f, NewParser: newParser, Stateful: true})
	}
	return out, nil
}

type snapshot struct {
	Unlimited   bool   `json:"isUnlimitedEntitlement"`
	Entitlement int64  `json:"entitlementRequests"`
	Used        int64  `json:"usedRequests"`
	Remaining   *int64 `json:"remainingPercentage"`
	ResetDate   string `json:"resetDate"`
}

type line struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Timestamp time.Time `json:"timestamp"`
	Data      struct {
		Content      string            `json:"content"`
		ToolRequests []json.RawMessage `json:"toolRequests"`
		SessionID    string            `json:"sessionId"`
		Context      struct {
			Cwd string `json:"cwd"`
		} `json:"context"`
		CallID    string `json:"callId"`
		ModelCall struct {
			Model string `json:"model"`
		} `json:"modelCall"`
		ResponseUsage *struct {
			Completion int64 `json:"completion_tokens"`
			Prompt     int64 `json:"prompt_tokens"`
			Details    struct {
				Cached int64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"responseUsage"`
		QuotaSnapshots map[string]snapshot `json:"quotaSnapshots"`
	} `json:"data"`
}

// quotaWindows are shown in this order, under these names.
var quotaWindows = []struct{ key, name string }{
	{"premium_interactions", "premium"},
	{"chat", "chat"},
	{"completions", "completions"},
}

type parser struct {
	formatValidated bool
	fullText        bool
	session, cwd    string
	calls           map[string]bool // tool call ids that were shell commands
	writeCalls      map[string]bool // edit calls whose failed result retracts attribution
}

func newParser() agent.Parser { return &parser{} }

var wanted = [][]byte{[]byte(`"session.start"`), []byte(`"model.model_call_success"`), []byte(`"user.message"`), []byte(`"assistant.message"`)}

var toolMarker = []byte(`"tool.execution_`)

func (p *parser) Line(b []byte) ([]agent.Event, error) {
	p.formatValidated = false
	if bytes.Contains(b, toolMarker) {
		// A line that only mentions it (a prompt about this code) goes on
		// to be read as what it is.
		if evs, handled, err := p.command(b); handled || err != nil {
			p.formatValidated = handled && err == nil
			return evs, err
		}
	}
	if !bytes.Contains(b, wanted[0]) && !bytes.Contains(b, wanted[1]) && !bytes.Contains(b, wanted[2]) && !bytes.Contains(b, wanted[3]) {
		if !json.Valid(b) {
			return nil, errors.New("not JSON")
		}
		return nil, nil
	}
	var l line
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	switch l.Type {
	case "session.start":
		p.session, p.cwd = l.Data.SessionID, l.Data.Context.Cwd
		return nil, nil
	case "user.message":
		text := strings.TrimSpace(l.Data.Content)
		if text == "" {
			return nil, nil
		}
		return []agent.Event{agent.Prompt{Agent: "copilot", Key: l.ID, Session: p.session, Project: p.cwd,
			At: l.Timestamp.UTC(), Text: p.text(text)}}, nil
	case "assistant.message":
		text := strings.TrimSpace(l.Data.Content)
		if text == "" || len(l.Data.ToolRequests) > 0 || l.ID == "" {
			return nil, nil
		}
		return []agent.Event{agent.Answer{Agent: "copilot", Key: p.session + "/" + l.ID, Session: p.session, Project: p.cwd, At: l.Timestamp.UTC(), Text: p.text(text)}}, nil
	case "model.model_call_success":
	default:
		return nil, nil
	}
	at := l.Timestamp.UTC()
	var out []agent.Event
	if u := l.Data.ResponseUsage; u != nil && l.Data.CallID != "" {
		out = append(out, agent.Usage{
			Agent: "copilot", Key: l.Data.CallID, Session: p.session, Project: p.cwd,
			Model: l.Data.ModelCall.Model, At: at,
			Input: u.Prompt - u.Details.Cached, CacheRead: u.Details.Cached, Output: u.Completion,
		})
	}
	for _, w := range quotaWindows {
		s, ok := l.Data.QuotaSnapshots[w.key]
		if !ok {
			continue
		}
		q := agent.Quota{Agent: "copilot", Window: w.name, ObservedAt: at, Unlimited: s.Unlimited, Used: s.Used}
		if !s.Unlimited {
			q.Limit = s.Entitlement
			if s.Remaining != nil {
				q.UsedPct = float64(100 - *s.Remaining)
			}
		}
		if t, err := time.Parse(time.RFC3339, s.ResetDate); err == nil {
			q.ResetsAt = t.UTC()
		}
		out = append(out, q)
	}
	return out, nil
}

// shells are Copilot's tools that run a shell command.
var shells = map[string]bool{"bash": true, "shell": true, "powershell": true, "run_in_terminal": true}

// command is a shell command Copilot ran, or how one ended: its exit, not
// what it printed.
func (p *parser) command(b []byte) (evs []agent.Event, handled bool, err error) {
	var l struct {
		Type      string    `json:"type"`
		Timestamp time.Time `json:"timestamp"`
		Data      struct {
			ToolCallID string          `json:"toolCallId"`
			ToolName   string          `json:"toolName"`
			Arguments  json.RawMessage `json:"arguments"`
			Success    *bool           `json:"success"`
			Shell      *struct {
				ExitCode int `json:"exitCode"`
			} `json:"shellExecution"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, false, err
	}
	d := l.Data
	key := p.session + "/" + d.ToolCallID
	switch l.Type {
	case "tool.execution_start":
		if d.ToolCallID == "" {
			return nil, true, nil
		}
		if fw := p.writes(d.ToolName, d.ToolCallID, d.Arguments, l.Timestamp.UTC()); len(fw) > 0 {
			if p.writeCalls == nil {
				p.writeCalls = map[string]bool{}
			}
			p.writeCalls[d.ToolCallID] = true
			return fw, true, nil
		}
		if !shells[d.ToolName] {
			return nil, true, nil
		}
		var a struct {
			Command string `json:"command"`
		}
		if json.Unmarshal(d.Arguments, &a) != nil || strings.TrimSpace(a.Command) == "" {
			return nil, true, nil
		}
		if p.calls == nil {
			p.calls = map[string]bool{}
		}
		p.calls[d.ToolCallID] = true
		return []agent.Event{agent.Command{Agent: "copilot", Key: key, Session: p.session, Dir: p.cwd, At: l.Timestamp.UTC(), Text: a.Command, Tool: d.ToolName}}, true, nil
	case "tool.execution_complete":
		if p.writeCalls[d.ToolCallID] {
			// Missing success is unknown, not a failed edit. Match the other
			// adapters' result path so the store removes every patch file.
			if d.Success != nil && !*d.Success {
				return []agent.Event{agent.CommandResult{Agent: "copilot", Key: key, Exit: -1, Failed: true}}, true, nil
			}
			return nil, true, nil
		}
		if !p.calls[d.ToolCallID] {
			return nil, true, nil
		}
		// A command that exited non-zero still reports success; one run
		// in the background (async) reports success with no exit at all,
		// which says only that it started.
		switch {
		case d.Shell != nil:
			return []agent.Event{agent.CommandResult{Agent: "copilot", Key: key, Exit: d.Shell.ExitCode, Failed: d.Shell.ExitCode != 0}}, true, nil
		case d.Success != nil && !*d.Success:
			return []agent.Event{agent.CommandResult{Agent: "copilot", Key: key, Exit: -1, Failed: true}}, true, nil
		}
		return nil, true, nil
	}
	return nil, false, nil
}

// writes are the files a Copilot tool call writes: its edit tools' path
// (not a view), or an apply_patch's file headers.
func (p *parser) writes(tool, id string, raw json.RawMessage, at time.Time) []agent.Event {
	var files []string
	switch tool {
	case "apply_patch":
		var patch string
		if json.Unmarshal(raw, &patch) != nil {
			var a struct {
				Input string `json:"input"`
			}
			json.Unmarshal(raw, &a)
			patch = a.Input
		}
		files = shellcmd.PatchFiles(patch)
	case "edit", "create", "write", "str_replace_editor", "str_replace", "insert":
		var a struct {
			Path     string `json:"path"`
			FilePath string `json:"file_path"`
			Command  string `json:"command"`
		}
		if json.Unmarshal(raw, &a) == nil && a.Command != "view" && a.Path+a.FilePath != "" {
			files = []string{a.Path + a.FilePath}
		}
	}
	var out []agent.Event
	for i, f := range files {
		out = append(out, agent.FileWrite{Agent: "copilot", Key: fmt.Sprintf("%s/%s@%d", p.session, id, i), Session: p.session,
			Path: shellcmd.Abs(f, p.cwd), At: at, Tool: tool})
	}
	return out
}

func (p *parser) text(s string) string {
	if p.fullText {
		return s
	}
	return agent.Cap(s)
}
