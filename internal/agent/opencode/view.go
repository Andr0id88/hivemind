package opencode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/sqlsnap"
)

// ReadSession reads the session a virtual path (agent.SessionPath:
// <data>/opencode.db#<session>) names, for the readers that show one
// session: the timeline, takeover, export, digest, context and attention.
// A session the database does not hold (or no database) is os.ErrNotExist;
// a read that collided with opencode's writes wraps agent.ErrRetry.
//
// The database is read once per change: the read is kept until the
// database or its write-ahead log changes, so readers asking
// about many sessions of one database copy it once. The Session returned
// is shared with other callers and must not be changed.
func ReadSession(path string) (*Session, error) {
	file, id := agent.SplitSessionPath(path)
	if id == "" || filepath.Base(file) != "opencode.db" {
		return nil, fmt.Errorf("%s: not an opencode session (opencode.db#<session>)", path)
	}
	stamp, err := sqlsnap.Stat(file)
	if err != nil {
		return nil, err
	}
	db, err := readCached(file, stamp)
	if err != nil {
		return nil, err
	}
	s := db.ByID[id]
	if s == nil {
		return nil, fmt.Errorf("%s: no session %s: %w", file, id, os.ErrNotExist)
	}
	return s, nil
}

type cachedDB struct {
	stamp sqlsnap.Stamp
	db    *DB
}

var dbCache = struct {
	sync.Mutex
	m map[string]cachedDB
}{m: map[string]cachedDB{}}

// readCached is Read of the database at file, reused while its stamp
// holds. The stamp is taken before the read, so a write during the read
// changes it and the next call reads again.
func readCached(file string, stamp sqlsnap.Stamp) (*DB, error) {
	dbCache.Lock()
	c, hit := dbCache.m[file]
	dbCache.Unlock()
	if hit && c.stamp.Equal(stamp) {
		return c.db, nil
	}
	db, err := Read(filepath.Dir(file))
	if err != nil {
		return nil, err
	}
	dbCache.Lock()
	if len(dbCache.m) >= 8 {
		clear(dbCache.m)
	}
	dbCache.m[file] = cachedDB{stamp, db}
	dbCache.Unlock()
	return db, nil
}

// LastSeq is the seq of a session's newest message, 0 for none: how far a
// session has come, for a reader that resumes where it left off.
func (s *Session) LastSeq() int64 {
	if n := len(s.Messages); n > 0 {
		return s.Messages[n-1].Seq
	}
	return 0
}

// DoneSeq is how far a session has come for certain: the seq of its
// newest message, or, while its newest message is an assistant message
// (a turn opencode has not ended with an idle marker), the seq before it.
// opencode fills in an assistant message's row in place, under the same
// seq, until its turn ends, so a reader that resumes by seq stops short of
// it, as one that resumes by byte stops short of a half-written line.
func (s *Session) DoneSeq() int64 {
	n := len(s.Messages)
	if n > 0 && s.Messages[n-1].Type == "assistant" {
		n--
	}
	if n > 0 {
		return s.Messages[n-1].Seq
	}
	return 0
}

// UserText is a user message's text: {"text":…,"files":[…]}.
func UserText(m Message) (string, error) {
	return readText(m.Data, false)
}

// ExportUserText rejects attachments a text-only archive cannot preserve.
func ExportUserText(m Message) (string, error) {
	return readText(m.Data, true)
}

func readText(data json.RawMessage, export bool) (string, error) {
	var d struct {
		Text  *string           `json:"text"`
		Files []json.RawMessage `json:"files"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return "", err
	}
	if d.Text == nil {
		return "", fmt.Errorf("missing text")
	}
	if export && len(d.Files) > 0 {
		return "", fmt.Errorf("unsupported attachment")
	}
	return *d.Text, nil
}

// Tokens is an assistant message's token counts. opencode counts uncached
// input and cache reads apart, so Input is already uncached.
type Tokens struct {
	Input, Output, Reasoning, CacheRead, CacheWrite int64
}

// Reply is an assistant message's model and tokens: {"agent":…,
// "model":{"id":…,"providerID":…},"finish":…,"tokens":{…}}. Tokens is nil
// when the message has none (yet).
type Reply struct {
	Model, Provider, Finish string
	Tokens                  *Tokens
}

// ParseReply reads an assistant message's data.
func ParseReply(m Message) (Reply, error) {
	var d struct {
		Model struct {
			ID       string `json:"id"`
			Provider string `json:"providerID"`
		} `json:"model"`
		Finish string `json:"finish"`
		Tokens *struct {
			Input     int64 `json:"input"`
			Output    int64 `json:"output"`
			Reasoning int64 `json:"reasoning"`
			Cache     struct {
				Read  int64 `json:"read"`
				Write int64 `json:"write"`
			} `json:"cache"`
		} `json:"tokens"`
	}
	if err := json.Unmarshal(m.Data, &d); err != nil {
		return Reply{}, err
	}
	r := Reply{Model: d.Model.ID, Provider: d.Model.Provider, Finish: d.Finish}
	if t := d.Tokens; t != nil {
		r.Tokens = &Tokens{Input: t.Input, Output: t.Output, Reasoning: t.Reasoning, CacheRead: t.Cache.Read, CacheWrite: t.Cache.Write}
	}
	return r, nil
}

// PartText is a text part's text: {"type":"text","text":…}.
func PartText(p Part) (string, error) {
	return readText(p.Data, false)
}

// ReplyText is an assistant message's text parts joined, reasoning left
// out; "" when it has none or for another kind of message.
func ReplyText(m Message) string {
	text, _ := ReplyTextChecked(m)
	return text
}

// ReplyTextChecked also reports unreadable text parts. Handoffs need a
// complete last reply, while the timeline and digest keep readable parts.
func ReplyTextChecked(m Message) (string, error) {
	if m.Type != "assistant" {
		return "", nil
	}
	var texts []string
	var readErr error
	for _, p := range m.Parts {
		if p.Type != "text" {
			continue
		}
		if t, err := PartText(p); err != nil {
			readErr = fmt.Errorf("cannot read message %d part %d: %w", m.Seq, p.Ordinal, err)
		} else if strings.TrimSpace(t) != "" {
			texts = append(texts, t)
		}
	}
	return strings.Join(texts, "\n\n"), readErr
}

// Tool is a tool call part as opencode v2.5.0 writes it:
// {"type":"tool","id":"call_…","name":"read","state":{"status":"completed",
// "input":{…},"content":[{"type":"text",…}],"metadata":{…}},"time":{…}}.
type Tool struct {
	Name   string
	Call   string // the call id: the part's call_id, else data.id, else message/ordinal
	Status string // pending, running, completed, error
	At     time.Time
	Input  json.RawMessage // state.input as written
	// Command is a shell call's (bash, shell) command; File a write or
	// edit's file as written, relative to the session's folder or
	// absolute.
	Command, File string
	Output        string // state.content's text, joined
	Exit          int    // metadata.exit, when HasExit
	HasExit       bool
}

// Shell is a call of opencode's shell tool (v2: shell, v1: bash).
func (t Tool) Shell() bool { return t.Name == "bash" || t.Name == "shell" }

// Writes is a call of a tool that writes a file.
func (t Tool) Writes() bool { return t.Name == "write" || t.Name == "edit" || t.Name == "multiedit" }

// CompletedWrite reports a confirmed file change. A pending or running
// call may already name a path before it changes anything.
func (t Tool) CompletedWrite() bool {
	return t.Writes() && t.Status == "completed" && t.File != ""
}

// Started is a call that ran, or began to.
func (t Tool) Started() bool { return t.Status != "pending" && t.Status != "" }

// Ended is a call that is over: completed or failed.
func (t Tool) Ended() bool { return t.Status == "completed" || t.Status == "error" }

// Failed is a call that ended in an error, or a shell call that exited
// non-zero.
func (t Tool) Failed() bool { return t.Status == "error" || t.HasExit && t.Exit != 0 }

// ParseTool reads a tool part of message m.
func ParseTool(m Message, p Part) (Tool, error) {
	return parseTool(m, p, false)
}

// ParseExportTool requires all recorded tool output to be representable
// in a text export. Other readers can still show a partly readable call.
func ParseExportTool(m Message, p Part) (Tool, error) {
	return parseTool(m, p, true)
}

func parseTool(m Message, p Part, export bool) (Tool, error) {
	var d struct {
		Name  string `json:"name"`
		ID    string `json:"id"`
		State struct {
			Status   string                     `json:"status"`
			Input    json.RawMessage            `json:"input"`
			Metadata map[string]json.RawMessage `json:"metadata"`
			Content  json.RawMessage            `json:"content"`
		} `json:"state"`
	}
	if err := json.Unmarshal(p.Data, &d); err != nil {
		return Tool{}, err
	}
	t := Tool{Name: d.Name, Call: p.CallID, Status: d.State.Status, At: p.At, Input: d.State.Input}
	if t.Call == "" {
		t.Call = d.ID
	}
	if t.Call == "" {
		t.Call = m.ID + "/" + strconv.FormatInt(p.Ordinal, 10)
	}
	if t.At.IsZero() {
		t.At = m.At
	}
	var input map[string]json.RawMessage
	_ = json.Unmarshal(d.State.Input, &input) // input of another shape names nothing
	str := func(names ...string) string {
		for _, name := range names {
			var v string
			if json.Unmarshal(input[name], &v) == nil && v != "" {
				return v
			}
		}
		return ""
	}
	switch {
	case t.Shell():
		t.Command = str("command")
	case t.Writes():
		// v2 names the file "path"; v1 named it "filePath".
		t.File = str("path", "filePath")
	}
	var exit *int
	if raw, ok := d.State.Metadata["exit"]; ok && json.Unmarshal(raw, &exit) == nil && exit != nil {
		t.Exit, t.HasExit = *exit, true
	}
	if export {
		if t.Shell() && t.Started() && t.Command == "" {
			return Tool{}, fmt.Errorf("missing shell command")
		}
		if t.Ended() && len(d.State.Content) > 0 {
			var err error
			t.Output, err = agent.ExportText(d.State.Content)
			if err != nil {
				return Tool{}, err
			}
		}
		return t, nil
	}
	// Keep readable text even if another content block is unsupported.
	var content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(d.State.Content, &content)
	var out []string
	for _, c := range content {
		if c.Type == "text" && c.Text != "" {
			out = append(out, c.Text)
		}
	}
	t.Output = strings.Join(out, "\n")
	return t, nil
}
