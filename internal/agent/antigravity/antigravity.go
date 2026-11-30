// Package antigravity reads Google's Antigravity CLI (agy) conversations for
// Sessions and Overview.
//
// agy keeps its state under ~/.gemini/antigravity-cli: a SQLite database of
// conversation summaries, one SQLite database per conversation whose steps
// are protocol buffers without a published schema, and history.jsonl, one
// line per prompt typed (with no conversation id). The layout read here is
// described in conversation.go and pinned by the fixtures in this package's
// tests; it may change with agy's automatic updates, which is why every
// step that cannot be read is counted and reported, never dropped quietly.
//
// agy's files are only ever read, from private copies (snapshot.go).
package antigravity

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

const id = "gemini"

// Adapter is the Antigravity CLI.
type Adapter struct {
	Home string // normally ~/.gemini/antigravity-cli

	mu   sync.Mutex
	last map[string]Summary // the summaries last read, for a scan that collides with agy
}

func New() *Adapter { return &Adapter{Home: agent.ConfigHomes().Antigravity} }

func (a *Adapter) ID() string   { return id }
func (a *Adapter) Name() string { return agent.DisplayName(id) }

// FormatKind is the envelope format diagnostics report for its databases.
func (*Adapter) FormatKind() string { return "antigravity-conversation" }

// Probe finds agy and its data. `agy --version` writes nothing (checked
// with agy 1.5.9 in an empty home), so the version is asked for, as for
// Claude Code and Codex.
func (a *Adapter) Probe(ctx context.Context) agent.Probe {
	bin, ver := agent.FindBinary(ctx, agent.Binary(id))
	_, err := os.Stat(filepath.Join(a.Home, "conversations"))
	return agent.Probe{Found: bin != "" || err == nil, Binary: bin, Version: ver, DataDir: a.Home}
}

func (a *Adapter) summariesPath() string { return filepath.Join(a.Home, "conversation_summaries.db") }

// Sources is one source per conversation: every database in conversations/
// and every conversation the summaries name. Each is read whole. The
// summaries are read once per scan; one that cannot be read is reported,
// and the conversations are still read from their own databases.
func (a *Adapter) Sources() ([]agent.Source, error) {
	var listErr error
	busy := false // agy kept writing the summaries through every copy
	summaries := map[string]Summary{}
	if _, err := os.Stat(a.summariesPath()); err == nil {
		all, err := ReadSummaries(a.summariesPath())
		switch {
		case errors.Is(err, agent.ErrRetry):
			busy = true
		case err != nil:
			listErr = fmt.Errorf("%s: %w", a.summariesPath(), err)
		}
		for _, s := range all {
			summaries[s.ID] = s
		}
	}
	a.mu.Lock()
	if busy {
		// The last summaries keep every conversation listed; none is read
		// this scan, so no title or summary-only listing is lost.
		summaries = a.last
	} else if listErr == nil {
		a.last = summaries
	}
	a.mu.Unlock()
	ids := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join(a.Home, "conversations", "*.db"))
	for _, f := range files {
		ids[strings.TrimSuffix(filepath.Base(f), ".db")] = true
	}
	for id := range summaries {
		ids[id] = true
	}
	history := a.readHistory()
	var out []agent.Source
	for _, conv := range slices.Sorted(maps.Keys(ids)) {
		path := filepath.Join(a.Home, "conversations", conv+".db")
		sum, hasSum := summaries[conv]
		also := []string{path + "-wal"}
		if _, err := os.Stat(path); err != nil {
			// Known only from its summary: read again when that changes.
			also = append(also, a.summariesPath())
		}
		out = append(out, agent.Source{Path: path, Also: also, Read: func() ([]agent.Event, agent.FormatStats, error) {
			if busy {
				return nil, agent.FormatStats{}, errChanging
			}
			return read(conv, path, sum, hasSum, history)
		}})
	}
	return out, listErr
}

// historyLine is one line of history.jsonl.
type historyLine struct {
	Display   string `json:"display"`
	Timestamp int64  `json:"timestamp"` // milliseconds
	Workspace string `json:"workspace"`
}

func (a *Adapter) readHistory() []historyLine {
	f, err := os.Open(filepath.Join(a.Home, "history.jsonl"))
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []historyLine
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 16<<20)
	for sc.Scan() {
		var h historyLine
		if json.Unmarshal(sc.Bytes(), &h) == nil && h.Display != "" && h.Timestamp > 0 {
			out = append(out, h)
		}
	}
	return out
}

// historyWindow is how far from a conversation's last user input a
// history line may be and still be that input: agy writes the line as the
// prompt is sent, a few milliseconds before the step.
const historyWindow = 5 * time.Second

// lastTyped is the history line typed in this folder at the summary's last
// user input, "" when none matches.
func lastTyped(history []historyLine, s Summary) string {
	best, bestGap := "", historyWindow+1
	for _, h := range history {
		if h.Workspace != s.Workspace || s.LastUserInput.IsZero() {
			continue
		}
		gap := time.UnixMilli(h.Timestamp).Sub(s.LastUserInput).Abs()
		if gap <= historyWindow && gap < bestGap {
			best, bestGap = h.Display, gap
		}
	}
	return best
}

// read is one conversation's events. Its prompts and replies come from its
// own database; its title and folder from its summary. A conversation whose
// database yields no prompt (unreadable, missing, or not yet written) still
// lists from its summary, with the prompt history's text for its last
// prompt where one matches.
func read(conv, path string, sum Summary, hasSum bool, history []historyLine) ([]agent.Event, agent.FormatStats, error) {
	var stats agent.FormatStats
	var events []agent.Event
	c, err := ReadConversation(path)
	if errors.Is(err, agent.ErrRetry) {
		// agy was writing it: leave what is stored for the next scan.
		return nil, stats, err
	}
	if err != nil && c.Steps == 0 {
		// Nothing was read: the database itself is the one bad record.
		stats.Lines, stats.Malformed = 1, 1
		if errors.Is(err, os.ErrNotExist) {
			err = errors.New("conversation database is missing")
		}
		err = fmt.Errorf("conversation database cannot be read: %w", err)
	} else {
		// Each step and each model call is one record.
		stats.Lines = int64(c.Steps + c.GenRows)
		stats.Malformed = int64(c.Undecodable + c.GenUndecodable)
		stats.Unknown = int64(c.Unknown)
		stats.Unread = int64(c.Unread)
		stats.UnreadableShape = int64(c.Unexpected + c.GenUnexpected)
	}
	project := sum.Workspace
	if project == "" {
		project = c.Workspace
	}
	if hasSum && strings.TrimSpace(sum.Title) != "" {
		events = append(events, agent.Title{Agent: id, Session: conv, Title: strings.TrimSpace(sum.Title), Rank: agent.RankGenerated, At: sum.LastModified})
	}
	prompts := 0
	for _, t := range c.Turns {
		key := fmt.Sprintf("%s/%d", conv, t.Index)
		if t.User {
			prompts++
			events = append(events, agent.Prompt{Agent: id, Key: key, Session: conv, Project: project, At: t.At, Text: agent.Cap(t.Text)})
		} else {
			events = append(events, agent.Answer{Agent: id, Key: key, Session: conv, Project: project, At: t.At, Text: agent.Cap(t.Text)})
		}
	}
	for _, call := range c.Calls {
		at := call.At
		if at.IsZero() {
			// None of the steps it names was read: the conversation's
			// last change is the closest time known.
			at = sum.LastModified
		}
		if at.IsZero() {
			stats.UnreadableShape++
			continue
		}
		u := agent.Usage{Agent: id, Key: fmt.Sprintf("%s/gen/%d", conv, call.Index), Session: conv, Project: project, Model: call.Model,
			At: at, Input: call.Input, Output: call.Output, CacheRead: call.CacheRead, Reasoning: call.Reasoning}
		if u.Input+u.Output+u.CacheRead > 0 {
			stats.UsageRecords++
		}
		events = append(events, u)
	}
	if prompts == 0 && hasSum {
		at := sum.LastUserInput
		if at.IsZero() {
			at = sum.LastModified
		}
		text := lastTyped(history, sum)
		for _, s := range []string{sum.Preview, sum.Title, "Gemini conversation"} {
			if text == "" {
				text = strings.TrimSpace(s)
			}
		}
		events = append(events, agent.Prompt{Agent: id, Key: conv + "/summary", Session: conv, Project: project, At: at, Text: agent.Cap(text)})
	}
	stats.Parsed = int64(len(events))
	return events, stats, err
}
