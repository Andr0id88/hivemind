package attention

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Task is one background task a session is running: a subagent, a
// background shell, a monitor, a workflow or a forked skill.
type Task struct {
	Kind     string    `json:"kind"`
	Label    string    `json:"label"` // a subagent's description; else what kind it is
	Since    time.Time `json:"since"`
	Activity string    `json:"activity"`        // "running make", "reading novabot.go"; never arguments
	Calls    int       `json:"calls,omitempty"` // a subagent's tool calls so far
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

var kinds = map[string][2]string{ // tool -> kind, label
	"Bash": {"shell", "background shell"}, "Monitor": {"monitor", "monitor"},
	"Workflow": {"workflow", "workflow"}, "Skill": {"skill", "forked skill"},
}

// Running is a row per launch, oldest first. A subagent's row reads its
// own files next to the session's: subagents/agent-<id>.meta.json for its
// description and agent-<id>.jsonl for what it does now and how many
// calls it has made.
func Running(sessionFile string, ls []Launch) []Task {
	dir := filepath.Join(strings.TrimSuffix(sessionFile, ".jsonl"), "subagents")
	var out []Task
	for _, l := range ls {
		t := Task{Since: l.At, Activity: l.What}
		if k, ok := kinds[l.Tool]; ok {
			t.Kind, t.Label = k[0], k[1]
			out = append(out, t)
			continue
		}
		t.Kind, t.Label = "agent", "subagent"
		if safeID.MatchString(l.ID) {
			base := filepath.Join(dir, "agent-"+l.ID)
			var meta struct {
				Description string `json:"description"`
			}
			if b, err := os.ReadFile(base + ".meta.json"); err == nil && len(b) < 64<<10 && json.Unmarshal(b, &meta) == nil && meta.Description != "" {
				t.Label = meta.Description
			}
			if s, err := Read("subagent", base+".jsonl"); err == nil {
				t.Activity = s.Activity
				t.Calls = calls(base + ".jsonl")
			}
		}
		out = append(out, t)
	}
	return out
}

// subagent classifies a subagent's own lines: all of them are sidechain.
func subagent(lines []string) Status {
	for i, l := range lines {
		lines[i] = strings.Replace(l, `"isSidechain":true`, `"isSidechain":false`, 1)
	}
	s := claude(lines)
	if s.State == Pending {
		return Status{State: Working, Activity: s.Activity}
	}
	if s.Activity == "" {
		s.Activity = "thinking"
	}
	return s
}

type counted struct {
	off int64
	n   int
}

var (
	callsMu sync.Mutex
	counts  = map[string]counted{}
)

// calls is how many tool calls a subagent's file holds, read from where
// the last look stopped: only whole lines count, and a file that got
// shorter is counted again from the start.
func calls(path string) int {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return 0
	}
	callsMu.Lock()
	c := counts[path]
	callsMu.Unlock()
	if fi.Size() < c.off {
		c = counted{}
	}
	b, err := io.ReadAll(io.NewSectionReader(f, c.off, fi.Size()-c.off))
	if err != nil {
		return c.n
	}
	end := bytes.LastIndexByte(b, '\n')
	if end < 0 {
		return c.n
	}
	for _, l := range bytes.Split(b[:end], []byte("\n")) {
		if !bytes.Contains(l, []byte(`"tool_use"`)) {
			continue
		}
		var d struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type string `json:"type"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(l, &d) != nil || d.Type != "assistant" {
			continue
		}
		for _, p := range d.Message.Content {
			if p.Type == "tool_use" {
				c.n++
			}
		}
	}
	c.off += int64(end + 1)
	callsMu.Lock()
	counts[path] = c
	callsMu.Unlock()
	return c.n
}
