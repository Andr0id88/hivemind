package sweep

import (
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent/opencode"
)

// buildOpencode is an opencode session's digest from offset from on, read
// through the opencode package: prompts, replies, tool calls and their
// outcomes. Its offset is a message seq, not a byte: the messages after
// from are read up to the session's DoneSeq, which is End. A turn opencode
// has not ended is left for the next digest, whole: its reply can still
// grow in place. An offset past the last message is a session that was
// replaced, read from the start. A database that
// cannot be read, or a session it does not hold, is an error.
func buildOpencode(path string, from int64, maxBytes int) (Digest, error) {
	s, err := opencode.ReadSession(path)
	if err != nil {
		return Digest{}, err
	}
	end := s.DoneSeq()
	if from > s.LastSeq() {
		from = 0
	}
	w := &writer{}
	for _, m := range s.Messages {
		if m.Seq <= from || m.Seq > end {
			continue
		}
		w.at(m.At)
		switch m.Type {
		case "user":
			if t, err := opencode.UserText(m); err == nil {
				w.user(t)
			}
		case "assistant":
			w.assistant(opencode.ReplyText(m))
			for _, p := range m.Parts {
				if p.Type != "tool" {
					continue
				}
				t, err := opencode.ParseTool(m, p)
				if err != nil {
					continue
				}
				w.tool(t.Name, toolArg(t.Input))
				switch {
				case !t.Ended():
				case t.Failed():
					msg := strings.TrimSpace(t.Output)
					if msg == "" {
						msg = "failed"
					}
					w.failed(msg)
				default:
					w.ok(t.Output)
				}
			}
		}
	}
	return Digest{Text: Redact(render(w.kept(), maxBytes)), End: end, Mine: w.mine, Signals: w.signals, Entries: w.counted, Day: w.day}, nil
}

// opencodeExtent is how far an opencode session has come: its DoneSeq,
// the digest's End. A write to another session in the database leaves it
// as it was, so only a session that grew is swept again; a turn that ends
// moves it past the reply the last digest stopped short of.
func opencodeExtent(path string) (int64, error) {
	s, err := opencode.ReadSession(path)
	if err != nil {
		return 0, err
	}
	return s.DoneSeq(), nil
}
