package term

import "sync"

// Outbox keeps each terminal's recent output, numbered, for the window to
// fetch. The window is only told that a terminal has output: in the loopback
// server, events travel on a WebSocket that Wails serves outside the key
// check, so the bytes themselves must come through a service call, which
// goes through it.
type Outbox struct {
	mu   sync.Mutex
	max  int // bytes kept per terminal
	logs map[string]*outlog
	seq  uint64
}

type outlog struct {
	entries []Entry
	bytes   int
	dropped uint64 // the number of the newest entry let go, 0 for none
}

// Entry is one chunk of a terminal's output, or its end. Data is base64 in
// JSON, as encoding/json writes []byte. Replay marks output already sent to
// another reader, so restoring a window does not send duplicate replies.
type Entry struct {
	Seq    uint64 `json:"seq"`
	Replay bool   `json:"replay,omitempty"`
	Data   []byte `json:"data"`
	Done   bool   `json:"done"`
	Error  string `json:"error"`
}

// Batch is what a reader has not seen yet. Missed says output between where
// it was and the first entry was dropped: the reader fell behind the tail.
type Batch struct {
	Entries []Entry `json:"entries"`
	Missed  bool    `json:"missed"`
}

func NewOutbox(maxBytes int) *Outbox {
	return &Outbox{max: maxBytes, logs: map[string]*outlog{}}
}

// Add keeps a chunk and returns its number. The oldest output goes once a
// terminal holds more than the limit; the newest chunk and the end stay.
func (o *Outbox) Add(c Chunk) uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.seq++
	l := o.logs[c.SessionID]
	if l == nil {
		l = &outlog{}
		o.logs[c.SessionID] = l
	}
	l.entries = append(l.entries, Entry{Seq: o.seq, Data: c.Data, Done: c.Done, Error: c.Error})
	l.bytes += len(c.Data)
	for l.bytes > o.max && len(l.entries) > 1 {
		l.bytes -= len(l.entries[0].Data)
		l.dropped = l.entries[0].Seq
		l.entries[0] = Entry{}
		l.entries = l.entries[1:]
	}
	return o.seq
}

// Read is a terminal's output after seq (0 for everything kept).
func (o *Outbox) Read(id string, after uint64) Batch {
	o.mu.Lock()
	defer o.mu.Unlock()
	l := o.logs[id]
	if l == nil || len(l.entries) == 0 {
		return Batch{Entries: []Entry{}}
	}
	i := 0
	for i < len(l.entries) && l.entries[i].Seq <= after {
		i++
	}
	out := make([]Entry, len(l.entries)-i)
	for j := range out {
		out[j] = l.entries[i+j]
		l.entries[i+j].Replay = true
	}
	// Numbers are shared by every terminal, so a gap in one terminal's
	// numbers is not a loss; only a dropped entry of its own is.
	return Batch{Entries: out, Missed: after < l.dropped}
}

// Forget drops a terminal's output: it ended and the window has had time
// to read its end.
func (o *Outbox) Forget(id string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.logs, id)
}
