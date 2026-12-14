package opencode

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/shellcmd"
	"github.com/Andr0id88/hivemind/internal/agent/sqlsnap"
)

const id = "opencode"

// HivemindRunTitle is the title Hivemind gives its own headless opencode
// runs. Their usage counts; they are not the user's sessions, so they
// yield no prompts and stay out of Sessions, like `claude -p`.
const HivemindRunTitle = "Hivemind run"

// titleRunes bounds a title taken from the first prompt.
const titleRunes = 80

// Adapter is opencode v2.
type Adapter struct {
	Home   string // its data folder, normally ~/.local/share/opencode
	Runs   string // Hivemind run records, separate from the interactive database
	Config string // its configuration folder, normally ~/.config/opencode

	mu   sync.Mutex
	last []string // the sessions last listed, for a scan that collides with opencode
}

func New() *Adapter {
	h := agent.ConfigHomes()
	return &Adapter{Home: h.OpencodeData, Config: h.OpencodeConfig}
}

func (a *Adapter) ID() string   { return id }
func (a *Adapter) Name() string { return agent.DisplayName(id) }

// FormatKind is the envelope format diagnostics report for its sessions.
func (*Adapter) FormatKind() string { return "opencode-session" }

// Probe finds opencode on PATH, else where its installer puts it
// (~/.opencode/bin), and its database. `opencode --version` prints
// "opencode v2.5.0".
func (a *Adapter) Probe(ctx context.Context) agent.Probe {
	bin, ver := agent.FindBinary(ctx, agent.Binary(id))
	_, err := os.Stat(Path(a.Home))
	return agent.Probe{Found: bin != "" || err == nil, Binary: bin, Version: ver, DataDir: a.Home}
}

// SessionDatabase identifies the listing even when its last session was deleted.
func (a *Adapter) SessionDatabase() string { return Path(a.Home) }

// Sources includes token counts from isolated headless runs even when
// the user has never opened an interactive session.
func (a *Adapter) Sources() ([]agent.Source, error) {
	srcs, err := a.sessions()
	if a.Runs != "" {
		path := filepath.Join(a.Runs, UsageFile)
		if _, e := os.Stat(path); e == nil {
			srcs = append(srcs, agent.Source{Path: path, NewParser: func() agent.Parser { return usageParser{} }})
		} else if !errors.Is(e, os.ErrNotExist) {
			return srcs, errors.Join(err, e)
		}
	}
	return srcs, err
}

// sessions is one source per session in opencode.db, addressed as
// db#session, all read from one read of the database per call. No database
// is opencode never having run: nil, nil. A database that exists but
// cannot be read is an error with no sources, never an empty listing,
// which would make ingest drop every session in it; one opencode kept
// writing through every copy is agent.ErrRetry with the last sources
// listed, whose reads are retries too, so nothing stale is stored.
func (a *Adapter) sessions() ([]agent.Source, error) {
	path := a.SessionDatabase()
	stamp, err := sqlsnap.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		a.mu.Lock()
		a.last = nil
		a.mu.Unlock()
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	db, err := readCached(path, stamp)
	a.mu.Lock()
	defer a.mu.Unlock()
	also := []string{path, path + "-wal"}
	if errors.Is(err, agent.ErrRetry) {
		var out []agent.Source
		for _, s := range a.last {
			out = append(out, agent.Source{Path: agent.SessionPath(path, s), Also: also,
				Read: func() ([]agent.Event, agent.FormatStats, error) { return nil, agent.FormatStats{}, err }})
		}
		return out, err
	}
	if err != nil {
		return nil, err
	}
	var out []agent.Source
	var ids []string
	for i := range db.Sessions {
		s := &db.Sessions[i]
		root := rootOf(db, s)
		ids = append(ids, s.ID)
		out = append(out, agent.Source{Path: agent.SessionPath(path, s.ID), Also: also,
			Read: func() ([]agent.Event, agent.FormatStats, error) {
				// The scanner stats files after listing. A newer stamp
				// must never be associated with this older snapshot.
				current, err := sqlsnap.Stat(path)
				if err != nil || !stamp.Equal(current) {
					return nil, agent.FormatStats{}, agent.ErrRetry
				}
				evs, stats := events(s, root)
				return evs, stats, nil
			}})
	}
	a.last = ids
	return out, nil
}

// rootOf is the session s's work counts in: its top-most ancestor for a
// subagent (a child session), itself otherwise.
func rootOf(db *DB, s *Session) string {
	cur, seen := s, map[string]bool{s.ID: true}
	for cur.ParentID != "" {
		p := db.ByID[cur.ParentID]
		if p == nil {
			return cur.ParentID // the parent is gone; its id still names it
		}
		if seen[p.ID] {
			break
		}
		seen[p.ID] = true
		cur = p
	}
	return cur.ID
}

// knownParts are part types opencode writes that are not read: counted as
// unread, never a warning.
var knownParts = map[string]bool{"reasoning": true, "file": true, "step-start": true, "step-finish": true, "snapshot": true,
	"patch": true, "agent": true, "retry": true, "compaction": true, "subtask": true}

// events is one session's events, attributed to root. A subagent's
// prompts were written by its parent agent and its replies went back to
// it, so a child session yields its usage and tool calls only, and no
// title to compete with its parent's. A Hivemind run yields no prompt and
// no title.
func events(s *Session, root string) ([]agent.Event, agent.FormatStats) {
	var stats agent.FormatStats
	var out []agent.Event
	child, run := s.ParentID != "", s.Archived && s.Title == HivemindRunTitle
	firstPrompt := ""
	for _, m := range s.Messages {
		stats.Lines++
		var texts []string
		toolPreamble := false
		switch m.Type {
		case "user":
			raw, err := UserText(m)
			if err != nil {
				stats.Malformed++
				break
			}
			text := strings.TrimSpace(raw)
			if text == "" {
				break
			}
			if firstPrompt == "" {
				firstPrompt = text
			}
			if !child && !run {
				out = append(out, agent.Prompt{Agent: id, Key: s.ID + "/" + m.ID, Session: root, Project: s.Directory, At: m.At, Text: agent.Cap(raw)})
			}
		case "assistant":
			d, err := ParseReply(m)
			if err != nil {
				stats.Malformed++
				break
			}
			toolPreamble = d.Finish == "tool-calls"
			if d.Tokens == nil {
				stats.UnreadableShape++
				break
			}
			t := d.Tokens
			// opencode counts uncached input and cache reads apart, so
			// input is already Hivemind's uncached input.
			u := agent.Usage{Agent: id, Key: m.ID, Session: root, Project: s.Directory, Model: d.Model, At: m.At,
				Input: t.Input, Output: t.Output, Reasoning: t.Reasoning, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite}
			if u.Input+u.Output+u.CacheRead+u.CacheWrite > 0 {
				stats.UsageRecords++
			}
			out = append(out, u)
		default:
			stats.Unread++ // idle markers and other bookkeeping
		}
		for _, p := range m.Parts {
			stats.Lines++
			switch {
			case p.Type == "text":
				text, err := PartText(p)
				if err != nil {
					stats.Malformed++
				} else if m.Type == "assistant" && strings.TrimSpace(text) != "" {
					texts = append(texts, text)
				}
			case p.Type == "tool":
				out = tool(out, &stats, s, root, m, p)
			case knownParts[p.Type]:
				stats.Unread++
			default:
				stats.Unknown++
			}
		}
		if m.Type == "assistant" && !child && !toolPreamble && len(texts) > 0 {
			out = append(out, agent.Answer{Agent: id, Key: s.ID + "/" + m.ID, Session: root, Project: s.Directory, At: m.At,
				Text: agent.Cap(strings.Join(texts, "\n\n"))})
		}
	}
	if !child && !run {
		title := strings.TrimSpace(s.Title)
		if title == "" {
			line, _, _ := strings.Cut(firstPrompt, "\n")
			title = strings.TrimSpace(line)
			if r := []rune(title); len(r) > titleRunes {
				title = string(r[:titleRunes])
			}
		}
		if title == "" {
			title = s.Slug
		}
		if title != "" {
			out = append(out, agent.Title{Agent: id, Session: root, Title: title, Rank: agent.RankUser, At: s.Updated})
		}
	}
	stats.Parsed = int64(len(out))
	return out, stats
}

// tool reads a tool call part: a shell call becomes a Command (and its
// result once it ended), write and edit a FileWrite. Other tools are
// unread; a call of a read tool whose input lacks what it needs, once it
// ran, is an unreadable shape.
func tool(out []agent.Event, stats *agent.FormatStats, s *Session, root string, m Message, p Part) []agent.Event {
	t, err := ParseTool(m, p)
	if err != nil {
		stats.Malformed++
		return out
	}
	key := s.ID + "/" + t.Call
	switch {
	case t.Shell():
		if t.Command == "" {
			if t.Started() {
				stats.UnreadableShape++
			}
			return out
		}
		out = append(out, agent.Command{Agent: id, Key: key, Session: root, Dir: s.Directory, At: t.At, Text: agent.Cap(t.Command), Tool: t.Name})
		switch {
		case t.Status == "completed" && t.HasExit:
			out = append(out, agent.CommandResult{Agent: id, Key: key, Exit: t.Exit, Failed: t.Exit != 0})
		case t.Status == "error":
			out = append(out, agent.CommandResult{Agent: id, Key: key, Exit: -1, Failed: true})
		}
	case t.Writes():
		if t.File == "" {
			if t.Started() {
				stats.UnreadableShape++
			}
			return out
		}
		if t.CompletedWrite() {
			out = append(out, agent.FileWrite{Agent: id, Key: key + "@0", Session: root, Path: shellcmd.Abs(t.File, s.Directory), At: t.At, Tool: t.Name})
		}
	default:
		stats.Unread++
	}
	return out
}
