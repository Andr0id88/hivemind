package sweep

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

type Session struct {
	Agent    string    `json:"agent"`
	ID       string    `json:"id"`
	File     string    `json:"file"`
	Offset   int64     `json:"offset"` // a byte offset; for Antigravity the step index after the last read
	Size     int64     `json:"size"`   // the file's size when swept: a partial last line leaves Offset short of it (Antigravity: its latest change, see extent)
	Status   string    `json:"status"` // queued|running|done|nothing|dropped|failed|skipped
	Reason   string    `json:"reason"`
	SweptAt  time.Time `json:"sweptAt"`
	NextTry  time.Time `json:"nextTry"`
	Attempts int       `json:"attempts"`
	CostUSD  float64   `json:"costUsd"`
	Found    int       `json:"found"`
	Dropped  int       `json:"dropped"` // proposals the checks threw out
	// DropReasons is Dropped by why: the check that threw each out.
	DropReasons map[string]int `json:"dropReasons"`
	Last        time.Time      `json:"last"` // the session's last activity when swept
	Model       bool           `json:"model"`
}

// drop counts one proposal thrown out, and why.
func (ss *Session) drop(reason string) {
	ss.Dropped++
	if ss.DropReasons == nil {
		ss.DropReasons = map[string]int{}
	}
	ss.DropReasons[reason]++
}

type Candidate struct {
	ID          string    `json:"id"`
	Agent       string    `json:"agent"`
	Session     string    `json:"session"`
	Created     time.Time `json:"created"`
	Action      string    `json:"action"`
	Slug        string    `json:"slug"`
	Target      string    `json:"target"`
	Type        string    `json:"type"`
	Topic       string    `json:"topic"`
	Folder      string    `json:"folder"`
	Description string    `json:"description"`
	Body        string    `json:"body"`
	Why         string    `json:"why"`
	How         string    `json:"how"`
	Confidence  string    `json:"confidence"`
	Evidence    string    `json:"evidence"`
	AlsoFor     string    `json:"alsoFor"`
	AlsoLine    string    `json:"alsoLine"`
	BaseHash    string    `json:"baseHash"` // for update: the target's hash when proposed
	// Converted: proposed as a new note, made an update of the note it
	// nearly repeats. Its Body is only the new fact, to add to that note.
	Converted bool     `json:"converted"`
	Sessions  []string `json:"sessions"` // other sessions merged into it
	// pending: kept by Check, waiting for the sweep to write it; open:
	// proposed for a manual accept (a vault without git).
	State  string `json:"state"`  // pending|applied|undone|dropped|failed|open|accepted|dismissed
	Commit string `json:"commit"` // the vault commit that wrote it
	Reason string `json:"reason"` // why it waits, failed, or was applied without a commit
	// Path is the note the sweep wrote it to, relative to the vault;
	// Appended says it went below an existing note rather than into a new one.
	Path      string    `json:"path"`
	Appended  bool      `json:"appended"`
	AppliedAt time.Time `json:"appliedAt"`
}

type State struct {
	Version    int                 `json:"version"`
	Started    bool                `json:"started"`
	Cutoff     time.Time           `json:"cutoff"`
	Sessions   map[string]*Session `json:"sessions"` // key: agent + "/" + id
	Candidates []*Candidate        `json:"candidates"`
}

// File is the sweep's state on disk: its only copy, unlike the cache.
type File struct{ Path string }

var fileMu sync.Mutex

func Key(agent, id string) string {
	return agent + "/" + id
}

func CandidateID(session, slug, body string) string {
	h := sha256.Sum256([]byte(session + "\x00" + slug + "\x00" + body))
	return hex.EncodeToString(h[:8])
}

func (f *File) Read() (State, error) {
	fileMu.Lock()
	defer fileMu.Unlock()
	return f.read()
}

func (f *File) read() (State, error) {
	st := State{Sessions: map[string]*Session{}}
	b, err := os.ReadFile(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	if err := json.Unmarshal(b, &st); err != nil {
		return State{}, fmt.Errorf("%s cannot be read (%v); move it aside to start over", f.Path, err)
	}
	if st.Sessions == nil {
		st.Sessions = map[string]*Session{}
	}
	return st, nil
}

// Update reads the state, lets fn change it, and writes it back whole.
func (f *File) Update(fn func(*State) error) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	st, err := f.read()
	if err != nil {
		return err
	}
	if err := fn(&st); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := f.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.Path)
}
