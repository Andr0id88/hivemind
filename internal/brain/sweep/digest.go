package sweep

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// MaxDigest bounds a digest: about 30k tokens.
const MaxDigest = 160_000

const (
	maxEntry    = 4_000 // one message, at most
	maxError    = 300   // one tool result, failed or kept
	keptOutputs = 20    // successful results kept: the session's last ones
	maxLine     = 64 << 20
)

// Digest is a session as the extractor reads it: what was said, what was
// tried, what failed, and where the user stepped in.
type Digest struct {
	Text    string    // what the extractor reads
	End     int64     // offset just after the last complete line read
	Mine    int       // the user's own messages
	Signals int       // interruptions, rejections, failed tool calls
	Entries int       // user text, assistant text and tool calls (kept outputs and markers not counted)
	Day     time.Time // the first line's timestamp, for absolute dates
}

// Worth is whether a model should read it: enough entries, or a correction.
func (d Digest) Worth() bool { return d.Entries >= 8 || d.Signals > 0 }

// writer collects a digest's entries; a reader per agent feeds it.
type writer struct {
	entries []string
	outputs []int // indexes of successful tool results in entries
	mine    int
	signals int
	counted int // user, assistant and tool entries: what Worth weighs
	day     time.Time
	calls   map[string]string // codex: call id to tool name, to read an output by its tool
}

func (w *writer) at(t time.Time) {
	if w.day.IsZero() && !t.IsZero() {
		w.day = t
	}
}

func (w *writer) add(label, text string, limit int) {
	// Redact before cutting: a secret cut short would no longer match.
	text = strings.TrimSpace(Redact(text))
	if text == "" {
		return
	}
	if len(text) > limit {
		cut := limit
		for cut > 0 && text[cut]&0xC0 == 0x80 {
			cut--
		}
		text = text[:cut] + " […]"
	}
	w.entries = append(w.entries, label+": "+text)
}

func (w *writer) user(s string)         { w.mine++; w.counted++; w.add("USER", s, maxEntry) }
func (w *writer) assistant(s string)    { w.counted++; w.add("ASSISTANT", s, maxEntry) }
func (w *writer) tool(name, arg string) { w.counted++; w.add("TOOL "+name, arg, maxError) }
func (w *writer) failed(s string)       { w.signals++; w.add("ERROR", s, maxError) }

// ok is a successful tool result. Only the session's last keptOutputs of
// them reach the digest: kept drops the older ones.
func (w *writer) ok(s string) {
	if strings.TrimSpace(s) == "" {
		return
	}
	w.add("OUTPUT", s, maxError)
	w.outputs = append(w.outputs, len(w.entries)-1)
}

func (w *writer) mark(m string) { w.signals++; w.entries = append(w.entries, m) }

// readers parse one line of an agent's transcript into the writer.
var readers = map[string]func(line []byte, w *writer){
	"claude":  readClaude,
	"codex":   readCodex,
	"copilot": readCopilot,
}

// Build reads path from offset from (from 0 when the file is now shorter)
// up to its last complete line. An Antigravity conversation is a database,
// read by step instead (buildAntigravity); an opencode session is read by
// message (buildOpencode).
func Build(agent, path string, from int64, maxBytes int) (Digest, error) {
	switch agent {
	case "gemini":
		return buildAntigravity(path, from, maxBytes)
	case "opencode":
		return buildOpencode(path, from, maxBytes)
	}
	read, ok := readers[agent]
	if !ok {
		return Digest{}, fmt.Errorf("no digest for %s", agent)
	}
	f, err := os.Open(path)
	if err != nil {
		return Digest{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Digest{}, err
	}
	if from > st.Size() {
		from = 0
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return Digest{}, err
	}
	w := &writer{}
	r := bufio.NewReaderSize(f, 1<<20)
	end := from
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF { // a line without its newline is still being written
			break
		}
		if err != nil {
			return Digest{}, err
		}
		end += int64(len(line))
		if len(line) <= maxLine {
			read(bytes.TrimSpace(line), w)
		}
	}
	return Digest{Text: Redact(render(w.kept(), maxBytes)), End: end, Mine: w.mine, Signals: w.signals, Entries: w.counted, Day: w.day}, nil
}

// kept is the entries without the successful results older than the last
// keptOutputs.
func (w *writer) kept() []string {
	drop := map[int]bool{}
	if n := len(w.outputs) - keptOutputs; n > 0 {
		for _, i := range w.outputs[:n] {
			drop[i] = true
		}
	}
	out := make([]string, 0, len(w.entries))
	for i, e := range w.entries {
		if !drop[i] {
			out = append(out, e)
		}
	}
	return out
}

// render joins entries, keeping the start and the end when they are too
// long together: two fifths from the start, the rest from the end.
func render(entries []string, maxBytes int) string {
	total := 0
	for _, e := range entries {
		total += len(e) + 1
	}
	if total <= maxBytes {
		return strings.Join(entries, "\n")
	}
	var head, tail []string
	room := maxBytes * 2 / 5
	i := 0
	for ; i < len(entries) && room-len(entries[i])-1 >= 0; i++ {
		room -= len(entries[i]) + 1
		head = append(head, entries[i])
	}
	room = maxBytes - maxBytes*2/5
	j := len(entries) - 1
	for ; j >= i && room-len(entries[j])-1 >= 0; j-- {
		room -= len(entries[j]) + 1
		tail = append([]string{entries[j]}, tail...)
	}
	mid := fmt.Sprintf("[… %d turns elided …]", j-i+1)
	return strings.Join(append(append(head, mid), tail...), "\n")
}
