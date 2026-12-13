package attention

import "github.com/Andr0id88/hivemind/internal/agent/opencode"

// opencodeStatus is an opencode session's state from its newest message,
// read from its database: opencode writes an idle message when a turn
// ends (observed with opencode v2.5.0: {"outcome":"succeeded"}), so that
// is idle, exactly; a tool call of the newest message that has not ended is
// pending on it (running, or waiting for a permission answer); anything
// else is a turn in progress. ok is false when the session cannot be read
// or has no messages: the caller's fallback stands.
func opencodeStatus(path string) (Status, bool) {
	s, err := opencode.ReadSession(path)
	if err != nil || len(s.Messages) == 0 {
		return Status{}, false
	}
	m := s.Messages[len(s.Messages)-1]
	switch m.Type {
	case "idle":
		return Status{State: Idle, Since: m.At, Exact: true, Why: "finished its turn"}, true
	case "assistant":
		for i := len(m.Parts) - 1; i >= 0; i-- {
			p := m.Parts[i]
			if p.Type != "tool" {
				continue
			}
			t, err := opencode.ParseTool(m, p)
			if err != nil || t.Ended() {
				continue
			}
			return Status{State: Pending, Tool: t.Name, Since: t.At, Why: "waiting on " + t.Name, Activity: DescribeRaw(t.Name, t.Input)}, true
		}
	}
	since := m.At
	for _, p := range m.Parts {
		if p.At.After(since) {
			since = p.At
		}
	}
	return Status{State: Working, Since: since, Why: "working", Activity: "thinking"}, true
}
