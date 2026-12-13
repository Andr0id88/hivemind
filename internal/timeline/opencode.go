package timeline

import (
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/attention"
)

// readOpencode is an opencode session's steps, read from its database
// through the opencode package: each prompt, each reply with its text
// and tokens, and each tool call with its files, outcome and first lines
// of output. Reasoning is not shown, as Claude's thinking is not. A reply
// with no text charges its tokens to its first tool call; one with neither
// is a turn of its own. A database that cannot be read, or a session it
// does not hold, is an error, never a shorter timeline.
func readOpencode(path, dir string) (Result, error) {
	s, err := opencode.ReadSession(path)
	if err != nil {
		return Result{}, err
	}
	r := &reader{dir: dir, agent: "opencode"}
	for _, m := range s.Messages {
		switch m.Type {
		case "user":
			if t, err := opencode.UserText(m); err == nil && strings.TrimSpace(t) != "" {
				r.add(Row{At: m.At, Kind: Prompt, Text: short(t)})
			}
		case "assistant":
			r.opencodeReply(m)
		}
	}
	dropped := max(0, len(r.rows)-maxRows)
	return Result{Rows: r.rows[dropped:], Dropped: dropped}, nil
}

func (r *reader) opencodeReply(m opencode.Message) {
	first := len(r.rows)
	if t := opencode.ReplyText(m); t != "" {
		r.add(Row{At: m.At, Kind: Turn, Text: short(t)})
	}
	for _, p := range m.Parts {
		if p.Type != "tool" {
			continue
		}
		t, err := opencode.ParseTool(m, p)
		if err != nil {
			continue
		}
		row := Row{At: t.At, Kind: Tool, Tool: t.Name, Text: attention.DescribeRaw(t.Name, t.Input)}
		if t.Writes() && t.Status != "error" {
			r.file(&row, t.File)
		}
		i := r.add(row)
		if t.Ended() {
			r.result(i, t.Failed(), t.Output)
		}
	}
	d, err := opencode.ParseReply(m)
	if err != nil || d.Tokens == nil || *d.Tokens == (opencode.Tokens{}) {
		return
	}
	if first == len(r.rows) {
		r.add(Row{At: m.At, Kind: Turn})
	}
	// Output counts reasoning, as Claude's and Codex's output tokens do.
	row := &r.rows[first]
	row.Input += d.Tokens.Input
	row.Output += d.Tokens.Output + d.Tokens.Reasoning
	row.CacheRead += d.Tokens.CacheRead
	row.CacheWrite += d.Tokens.CacheWrite
}
