package sessionexport

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
)

// readOpencode exports an opencode session in full, read from a private
// copy of its database (the copy is the snapshot boundary) through the
// opencode package: prompts, replies, shell commands with their exit
// status, and the output of every tool call that ended, in the order
// opencode wrote them. Reasoning is not exported, as Claude's thinking is
// not. A message or part that should hold text but cannot be read aborts
// the export, as an invalid record does for the other agents.
func readOpencode(id, path string) (Session, error) {
	if path == "" {
		return Session{}, errors.New("full transcript unavailable; cached excerpts cannot produce a complete export")
	}
	s, err := opencode.ReadSession(path)
	if errors.Is(err, agent.ErrRetry) {
		return Session{}, err
	}
	if err != nil {
		return Session{}, fmt.Errorf("read full transcript: %w; no partial export was produced", err)
	}
	result := Session{Agent: "opencode", ID: id, Project: s.Directory}
	total, conversations := 0, 0
	put := func(e Entry) error {
		if e.At.IsZero() {
			return errors.New("a message has no supported timestamp; no partial export was produced")
		}
		total += len(e.Text)
		if total > maxExportText {
			return errors.New("transcript text exceeds 32 MiB export limit; no partial export was produced")
		}
		if e.Kind == "prompt" || e.Kind == "answer" {
			conversations++
		}
		result.Entries = append(result.Entries, e)
		return nil
	}
	for _, m := range s.Messages {
		switch m.Type {
		case "user":
			t, err := opencode.UserText(m)
			if err != nil {
				return Session{}, fmt.Errorf("message %d is malformed; no partial export was produced", m.Seq)
			}
			if strings.TrimSpace(t) != "" {
				if err := put(Entry{At: m.At, Kind: "prompt", Text: t}); err != nil {
					return Session{}, err
				}
			}
		case "assistant":
			for _, p := range m.Parts {
				at := p.At
				if at.IsZero() {
					at = m.At
				}
				switch p.Type {
				case "text":
					t, err := opencode.PartText(p)
					if err != nil {
						return Session{}, fmt.Errorf("message %d part %d is malformed; no partial export was produced", m.Seq, p.Ordinal)
					}
					if strings.TrimSpace(t) != "" {
						err = put(Entry{At: at, Kind: "answer", Text: t})
					}
				case "tool":
					err = opencodeTool(m, p, put)
				}
				if err != nil {
					return Session{}, err
				}
			}
		}
	}
	if conversations == 0 {
		return Session{}, errors.New("transcript contains no supported conversation text; no partial export was produced")
	}
	return result, nil
}

// opencodeTool exports a tool call: a shell call's command with its exit
// status, then, once the call ended, its output.
func opencodeTool(m opencode.Message, p opencode.Part, put func(Entry) error) error {
	t, err := opencode.ParseTool(m, p)
	if err != nil {
		return fmt.Errorf("message %d part %d is malformed; no partial export was produced", m.Seq, p.Ordinal)
	}
	if t.Shell() && t.Command != "" {
		e := Entry{At: t.At, Kind: "command", Text: t.Command, Tool: t.Name, Failed: t.Failed()}
		if t.HasExit {
			exit := t.Exit
			e.Exit = &exit
		}
		if err := put(e); err != nil {
			return err
		}
	}
	if t.Ended() && strings.TrimSpace(t.Output) != "" {
		return put(Entry{At: t.At, Kind: "tool", Text: t.Output, Tool: t.Name, Failed: t.Failed()})
	}
	return nil
}
