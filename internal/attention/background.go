package attention

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"sort"
	"strings"
	"sync"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/progress"
)

// tracker follows what a Claude session started in the background, and the
// SDD workspaces it names, over its whole file: a single line after a
// launch can be larger than the tail the state is read from (a screenshot
// the agent read is half a megabyte), and the launch must not fall out
// with it.
type tracker struct {
	off  int64
	uses map[string]call   // tool calls without a result yet
	bg   map[string]Launch // by tool_use id: launched, not reported or stopped
	ws   []string          // workspaces named, newest last
}

func newTracker() *tracker {
	return &tracker{uses: map[string]call{}, bg: map[string]Launch{}}
}

// maxWorkspaces is how many distinct workspaces a tracker remembers.
const maxWorkspaces = 32

// line takes one line of the session's own file, oldest first.
func (t *tracker) line(l string) {
	ws := strings.Contains(l, ".superpowers/sdd/")
	if !ws && !strings.Contains(l, `"tool_use"`) && !strings.Contains(l, "toolUseResult") && !strings.Contains(l, "<task-notification>") {
		return // most lines: nothing to parse
	}
	var d struct {
		Type      string `json:"type"`
		Sidechain bool   `json:"isSidechain"`
		Timestamp string `json:"timestamp"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		Result json.RawMessage `json:"toolUseResult"`
	}
	if json.Unmarshal([]byte(l), &d) != nil || d.Sidechain {
		return
	}
	if ws {
		for _, m := range progress.Mentions(l) {
			t.mention(m)
		}
	}
	// A background task reports as a queued notification, an attachment
	// or the next prompt: whichever line carries it.
	if strings.Contains(l, "<task-notification>") {
		for _, m := range notified.FindAllStringSubmatch(l, -1) {
			delete(t.bg, m[1])
		}
		// Some name only the task's own id.
		for _, m := range notifiedTask.FindAllStringSubmatch(l, -1) {
			for u, b := range t.bg {
				if b.ID == m[1] {
					delete(t.bg, u)
				}
			}
		}
	}
	at := ts(d.Timestamp)
	var parts []struct {
		Type      string         `json:"type"`
		ID        string         `json:"id"`
		Name      string         `json:"name"`
		ToolUseID string         `json:"tool_use_id"`
		Input     map[string]any `json:"input"`
	}
	if json.Unmarshal(d.Message.Content, &parts) != nil {
		return
	}
	for _, p := range parts {
		switch {
		case d.Type == "assistant" && p.Type == "tool_use":
			t.uses[p.ID] = call{p.Name, at, describe(p.Name, p.Input)}
			// A stopped task never reports.
			if p.Name == "TaskStop" || p.Name == "KillShell" {
				for _, k := range []string{"task_id", "shell_id"} {
					if id, _ := p.Input[k].(string); id != "" {
						for u, b := range t.bg {
							if b.ID == id {
								delete(t.bg, u)
							}
						}
					}
				}
			}
		case d.Type == "user" && p.Type == "tool_result":
			c := t.uses[p.ToolUseID]
			delete(t.uses, p.ToolUseID)
			if id, ok := backgrounded(c.name, d.Result); ok {
				t.bg[p.ToolUseID] = Launch{Call: p.ToolUseID, Tool: c.name, ID: id, What: c.what, At: at}
			}
		}
	}
}

func (t *tracker) mention(dir string) {
	for i, w := range t.ws {
		if w == dir {
			t.ws = append(t.ws[:i], t.ws[i+1:]...)
			break
		}
	}
	t.ws = append(t.ws, dir)
	if len(t.ws) > maxWorkspaces {
		t.ws = t.ws[len(t.ws)-maxWorkspaces:]
	}
}

// launches are the unreported launches, oldest first.
func (t *tracker) launches() []Launch {
	var out []Launch
	for _, l := range t.bg {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

var (
	trackersMu sync.Mutex
	trackers   = map[string]*tracker{}
)

// follow brings a session file's tracker up to date, reading only what was
// appended since the last look: whole lines only, and a file that got
// shorter is read again from the start. It returns a copy of what it found.
func follow(path string) (launches []Launch, workspaces []string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	trackersMu.Lock()
	defer trackersMu.Unlock()
	t := trackers[path]
	if t == nil || fi.Size() < t.off {
		t = newTracker()
		trackers[path] = t
	}
	r := bufio.NewReaderSize(io.NewSectionReader(f, t.off, fi.Size()-t.off), 64<<10)
	for {
		l, err := r.ReadString('\n')
		if err != nil { // the end, or a line still being written
			break
		}
		t.off += int64(len(l))
		t.line(l)
	}
	return t.launches(), append([]string{}, t.ws...), nil
}

// forget drops the trackers of files no longer looked at.
func forget(keep map[string]bool) {
	trackersMu.Lock()
	defer trackersMu.Unlock()
	for p := range trackers {
		if !keep[p] {
			delete(trackers, p)
		}
	}
}

// readSession is a session's status, from the tail of its file. full, for
// Claude, takes the background launches and workspaces from the whole file
// (the app, which keeps its trackers); otherwise they come from the tail
// as well (a CLI that looks once and exits).
func readSession(agentID, path string, full bool) (Status, []string, error) {
	if agentID == "gemini" {
		s, err := antigravityStatus(path)
		return s, nil, err
	}
	if _, session := agent.SplitSessionPath(path); session != "" {
		// A session inside a shared database has no transcript to tail.
		// Read from its database (opencode); otherwise, or when the
		// database cannot be read, the unknown-agent fallback, as of the
		// database's last change.
		fi, err := agent.StatFile(path)
		if err != nil {
			return Status{}, nil, err
		}
		if agentID == "opencode" {
			if s, ok := opencodeStatus(path); ok {
				return s, nil, nil
			}
		}
		return Status{State: Working, Since: fi.ModTime()}, nil, nil
	}
	ls, fi, err := tail(path)
	if err != nil {
		return Status{}, nil, err
	}
	s := classify(agentID, ls, fi)
	if agentID != "claude" {
		return s, nil, nil
	}
	if !full {
		var ws []string
		for _, l := range ls {
			ws = append(ws, progress.Mentions(l)...)
		}
		return s, ws, nil
	}
	bg, ws, err := follow(path)
	if err != nil {
		return s, nil, nil // the tail's own view stands
	}
	s.bg = bg
	return s, ws, nil
}
