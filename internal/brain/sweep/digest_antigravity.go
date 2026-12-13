package sweep

import (
	"os"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
)

// readAgy reads an Antigravity conversation; a test stands in for agy.
var readAgy = antigravity.ReadForView

// buildAntigravity is an Antigravity conversation's digest from step from
// on, read through the adapter: its prompts and replies (tool calls and
// their output are not decoded). Its offset is a step index, not a byte:
// End is one past the last step read. An offset past the last step is a
// conversation that was replaced, read from the start. A database that
// cannot be read at all, or that agy kept writing, is an error.
func buildAntigravity(path string, from int64, maxBytes int) (Digest, error) {
	c, err := readAgy(path)
	if err != nil && !antigravity.OnlyStepErrors(err) {
		// Not read, read partway, or agy was writing it: never shown as
		// a shorter conversation.
		return Digest{}, err
	}
	if from > int64(c.Next) {
		from = 0
	}
	w := &writer{}
	for _, t := range c.Turns {
		if int64(t.Index) < from {
			continue
		}
		w.at(t.At)
		if t.User {
			w.user(t.Text)
		} else {
			w.assistant(t.Text)
		}
	}
	return Digest{Text: Redact(render(w.kept(), maxBytes)), End: int64(c.Next), Mine: w.mine, Signals: w.signals, Entries: w.counted, Day: w.day}, nil
}

// extent is how far a session's file has come, to tell whether a swept
// session changed: its size for a transcript that only grows. agy writes
// new steps to a database's write-ahead log first and folds them into the
// file later, so for Antigravity it is the latest change to either, in
// nanoseconds. An opencode session shares its database with every other
// session, whose writes say nothing about it: its extent is the seq its
// digest resumes from (opencodeExtent), short of a turn not yet ended.
func extent(agentID, file string) (int64, error) {
	if agentID == "opencode" {
		return opencodeExtent(file)
	}
	fi, err := agent.StatFile(file)
	if err != nil {
		return 0, err
	}
	db, session := agent.SplitSessionPath(file)
	if agentID != "gemini" && session == "" {
		return fi.Size(), nil
	}
	at := fi.ModTime()
	if wal, err := os.Stat(db + "-wal"); err == nil && wal.ModTime().After(at) {
		at = wal.ModTime()
	}
	return at.UnixNano(), nil
}

// busyRetry is how soon a session whose agent was writing it is tried
// again: a collision, not a failure, so no backoff step is used up.
const busyRetry = 10 * time.Minute
