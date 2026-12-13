package services

import (
	"os"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/timeline"
)

// Steps is a session's timeline: its newest steps, and how many older ones
// were left out.
type Steps struct {
	Rows    []timeline.Row `json:"rows"`
	Dropped int            `json:"dropped"`
	// NoFile: no transcript of the session is known (only its prompts,
	// from Claude's history), so there is no timeline to read.
	NoFile bool `json:"noFile,omitempty"`
	// Note, when set, says which steps are not rows at all: a Gemini
	// conversation's tool calls and their output.
	Note string `json:"note,omitempty"`
}

type cachedSteps struct {
	size  int64
	mtime time.Time
	log   time.Time // its write-ahead log's (Antigravity's database), zero when none
	steps Steps
}

// logTime is when the write-ahead log beside a database was last written,
// zero when there is none: agy writes new steps there first, and the
// database file can keep its size and time. A session inside a shared
// database has its database's log.
func logTime(f string) time.Time {
	f, _ = agent.SplitSessionPath(f)
	if fi, err := os.Stat(f + "-wal"); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// Timeline is a session step by step, read from its transcript when asked
// and kept until the transcript changes: a big one takes seconds.
func (s *SessionsService) Timeline(agentID, id string) (Steps, error) {
	f := s.hub.Store.SessionFile(agentID, id)
	if f == "" {
		return Steps{Rows: []timeline.Row{}, NoFile: true}, nil
	}
	// The cache stays keyed by f, the whole session path: sessions that
	// share one database each keep their own steps.
	fi, err := agent.StatFile(f)
	if err != nil {
		return Steps{}, err
	}
	s.mu.Lock()
	c, ok := s.steps[f]
	s.mu.Unlock()
	wal := logTime(f)
	if ok && c.size == fi.Size() && c.mtime.Equal(fi.ModTime()) && c.log.Equal(wal) {
		return c.steps, nil
	}
	dir := ""
	if ps, err := s.hub.Store.SessionPrompts(agentID, id); err == nil && len(ps) > 0 {
		dir = ps[0].Project
	}
	r, err := timeline.ReadSteps(agentID, f, dir, pricing.Default())
	if err != nil {
		return Steps{}, err
	}
	if r.Rows == nil {
		r.Rows = []timeline.Row{}
	}
	out := Steps{Rows: r.Rows, Dropped: r.Dropped, Note: r.Note}
	s.mu.Lock()
	if s.steps == nil || len(s.steps) >= 4 {
		s.steps = map[string]cachedSteps{} // a few sessions; not a store
	}
	s.steps[f] = cachedSteps{fi.Size(), fi.ModTime(), wal, out}
	s.mu.Unlock()
	return out, nil
}
