package antigravity

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"
)

// The layout below was read from agy 1.5.9's own databases; nothing about
// it is published.
//
// conversation_summaries.db, table conversation_summaries: one row per
// conversation, with its title, a preview, the step count, the workspace
// folders as a JSON list of file:// URIs, and datetimes as text.
//
// conversations/<id>.db, table steps: one row per step, step_type a
// column and step_payload a protocol buffer message:
//
//	1   step type (varint, the same as the column)
//	5   metadata: 5.1 when the step was made (Timestamp)
//	19  a user input (step type 14): 19.2 the text as typed, 19.3.1 the
//	    same text as items, 19.12.12 the workspace as a file:// URI
//	20  an assistant turn (step type 15): 20.1 the reply; a turn that
//	    only calls a tool has no 20.1 (20.3 is its thinking, 20.7 the call)
//
// gen_metadata: one row per model call, data a message:
//
//	1.4   the call's usage: 2 input tokens not read from the cache, 3 output
//	      tokens (thinking included), 5 tokens read from the cache, 9
//	      thinking tokens (10, the rest of the output, is not read)
//	1.9.10 the context agy counted for the call: 1 its tokens, 4 the model's
//	      window
//	2     the steps the call made (packed varints)
//	3.28  the model's name, as `agy models` lists it; left out of some rows
//
// Output being thinking plus the rest held in every row read, which is
// what the usage reading rests on.
const (
	stepUser   = 14
	stepReply  = 15
	stepResult = 132 // a tool's result, read by nothing yet
)

var (
	fieldStepAt    = []int{5, 1}
	fieldUserText  = []int{19, 2}
	fieldUserItems = []int{19, 3}
	fieldUserDir   = []int{19, 12, 12}
	fieldReply     = []int{20, 1}
	fieldModel     = []int{3, 28}
	fieldUsage     = []int{1, 4}
	fieldContext   = []int{1, 9, 10}
	fieldCallSteps = 2
)

// The fields of the usage record (1.4) and the context record (1.9.10).
const (
	usageInput     = 2
	usageOutput    = 3
	usageCacheRead = 5
	usageThinking  = 9
	contextTokens  = 1
	contextWindow  = 4
)

// Summary is one row of conversation_summaries.
type Summary struct {
	ID, Title, Preview string
	Workspace          string // the first workspace folder, "" when none
	Steps              int
	LastModified       time.Time
	LastUserInput      time.Time
	Status             string
	Killed             bool
}

// ReadSummaries reads every conversation's summary.
func ReadSummaries(path string) ([]Summary, error) {
	db, closeDB, err := openSnapshot(path)
	if err != nil {
		return nil, err
	}
	defer closeDB()
	rows, err := db.Query(`SELECT conversation_id, title, preview, step_count, CAST(last_modified_time AS TEXT),
		workspace_uris, status, killed, CAST(last_user_input_time AS TEXT) FROM conversation_summaries ORDER BY last_modified_time`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var s Summary
		var modified, uris, input string
		var killed any
		if err := rows.Scan(&s.ID, &s.Title, &s.Preview, &s.Steps, &modified, &uris, &s.Status, &killed, &input); err != nil {
			return nil, err
		}
		s.LastModified, s.LastUserInput = agyTimeOf(modified), agyTimeOf(input)
		s.Workspace = firstWorkspace(uris)
		switch k := killed.(type) {
		case int64:
			s.Killed = k != 0
		case bool:
			s.Killed = k
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// agyTimeOf reads a datetime as agy writes it: "2026-11-14
// 12:10:39.155749647+00:00". Zero when it does not parse.
func agyTimeOf(s string) time.Time {
	for _, layout := range []string{"2006-01-02 15:04:05.999999999-07:00", time.RFC3339Nano} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func firstWorkspace(uris string) string {
	var list []string
	if json.Unmarshal([]byte(uris), &list) != nil {
		return ""
	}
	for _, u := range list {
		if p := filePath(u); p != "" {
			return p
		}
	}
	return ""
}

// filePath is the path of a file:// URI, "" for anything else.
func filePath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return ""
	}
	return u.Path
}

// Turn is one user input or assistant reply.
type Turn struct {
	Index int // the step's idx
	User  bool
	At    time.Time
	Text  string
}

// Conversation is what one conversation database holds that Hivemind reads.
type Conversation struct {
	Turns     []Turn
	Workspace string // from the first user input that names one
	Model     string // the last model gen_metadata names, "" when none
	Steps     int    // steps read
	// Unknown are steps of another type that are no protocol buffer,
	// skipped: a format change worth a warning.
	Unknown int
	// Unread are well-formed steps of a type not read here (agy has more
	// than the user inputs, replies and tool results; tools write them):
	// known to exist, skipped, and no warning.
	Unread int
	// Undecodable are steps whose payload could not be read, each also
	// named in the error ReadConversation returns.
	Undecodable int
	// Unexpected are steps of a known type without their text field.
	Unexpected int
	// Next is one past the highest step idx read: where a reader that
	// went through this conversation before picks up again.
	Next int
	// Calls are the model calls gen_metadata records, in order.
	Calls []Call
	// GenRows are the gen_metadata rows read; GenUndecodable those that are
	// no protocol buffer, GenUnexpected those without a usage record.
	GenRows, GenUndecodable, GenUnexpected int
}

// StepError is one step whose payload could not be decoded: the rest of
// the conversation is still read.
type StepError struct {
	Index int
	Err   error
}

func (e *StepError) Error() string {
	return fmt.Sprintf("step %d cannot be decoded: %v", e.Index, e.Err)
}
func (e *StepError) Unwrap() error { return e.Err }

// OnlyStepErrors is whether err is made only of StepErrors: steps that
// could not be decoded, with every other step read. Any other error (the
// database could not be opened, or the read failed partway) means the
// conversation read is incomplete.
func OnlyStepErrors(err error) bool {
	if err == nil {
		return false
	}
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		for _, e := range j.Unwrap() {
			if !OnlyStepErrors(e) {
				return false
			}
		}
		return len(j.Unwrap()) > 0
	}
	_, ok := err.(*StepError)
	return ok
}

// ReadConversation reads one conversation database. Steps that cannot be
// decoded are counted and named in the error as StepErrors, and the rest
// are still returned; a database that cannot be opened, or whose read
// fails partway, is any other error, and what was read before is not the
// whole conversation (OnlyStepErrors tells them apart).
func ReadConversation(path string) (Conversation, error) {
	var c Conversation
	db, closeDB, err := openSnapshot(path)
	if err != nil {
		return c, err
	}
	defer closeDB()
	rows, err := db.Query(`SELECT idx, step_type, step_payload FROM steps ORDER BY idx`)
	if err != nil {
		return c, err
	}
	var errs []error
	stepAt := map[int]time.Time{} // every step's time, for the calls
	for rows.Next() {
		var idx, typ int
		var payload []byte
		if err := rows.Scan(&idx, &typ, &payload); err != nil {
			rows.Close()
			return c, err
		}
		c.Steps++
		c.Next = max(c.Next, idx+1)
		if at, err := timestamp(payload, fieldStepAt...); err == nil && !at.IsZero() {
			stepAt[idx] = at
		}
		switch typ {
		case stepUser, stepReply:
		case stepResult:
			continue
		default:
			if _, err := fields(payload); err != nil {
				c.Unknown++
			} else {
				c.Unread++
			}
			continue
		}
		t, err := decodeStep(idx, typ, payload)
		if err != nil {
			c.Undecodable++
			errs = append(errs, &StepError{Index: idx, Err: err})
			continue
		}
		if typ == stepUser {
			if t.Text == "" {
				c.Unexpected++
				continue
			}
			if c.Workspace == "" {
				dir, _ := text(payload, fieldUserDir...)
				c.Workspace = filePath(dir)
			}
		}
		if t.Text != "" {
			c.Turns = append(c.Turns, t)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c, err
	}
	if err := readCalls(db, &c, stepAt); err != nil {
		return c, err
	}
	return c, errors.Join(errs...)
}

func decodeStep(idx, typ int, payload []byte) (Turn, error) {
	t := Turn{Index: idx, User: typ == stepUser}
	if _, err := fields(payload); err != nil {
		return t, err
	}
	at, err := timestamp(payload, fieldStepAt...)
	if err != nil {
		return t, err
	}
	t.At = at
	if typ == stepReply {
		t.Text, err = text(payload, fieldReply...)
		return t, err
	}
	if t.Text, err = text(payload, fieldUserText...); err != nil || t.Text != "" {
		return t, err
	}
	// Without the typed text, the items carry it.
	items, err := all(payload, 3, fieldUserItems[0])
	if err != nil {
		return t, err
	}
	var parts []string
	for _, it := range items {
		if s, err := text(it.bytes, 1); err == nil && s != "" {
			parts = append(parts, s)
		}
	}
	t.Text = strings.TrimSpace(strings.Join(parts, ""))
	return t, nil
}

// Call is one model call gen_metadata records.
type Call struct {
	Index int // the row's idx
	// Model is the row's model, or when the row names none (agy leaves it
	// out of some), the next named row's, else the conversation's.
	Model string
	// At is when the first step the call made was made; zero when no step
	// it names was read.
	At                                  time.Time
	Input, Output, CacheRead, Reasoning int64
	// Context is the context agy counted for the call and Window the
	// model's; zero when the row has no context record.
	Context, Window int64
}

// readCalls reads gen_metadata into c. A row that does not decode, or has
// no usage record, is counted, never dropped quietly; a table that does not
// read is an error, as a steps table that does not read is.
func readCalls(db *sql.DB, c *Conversation, stepAt map[int]time.Time) error {
	rows, err := db.Query(`SELECT idx, data FROM gen_metadata ORDER BY idx`)
	if err != nil {
		if strings.Contains(err.Error(), "no such table") {
			return nil // a database from before agy kept it: no calls
		}
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var idx int
		var data []byte
		if err := rows.Scan(&idx, &data); err != nil {
			return err
		}
		c.GenRows++
		call, ok, err := decodeCall(idx, data, func(i int) (time.Time, bool) { at, ok := stepAt[i]; return at, ok })
		switch {
		case err != nil:
			c.GenUndecodable++
			continue
		case !ok:
			c.GenUnexpected++
		}
		if call.Model != "" {
			c.Model = call.Model
		}
		if ok {
			c.Calls = append(c.Calls, call)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// A row without a model takes the next row's that has one (the call
	// before a model switch is the old model's call), else the last one.
	next := c.Model
	for i := len(c.Calls) - 1; i >= 0; i-- {
		if c.Calls[i].Model == "" {
			c.Calls[i].Model = next
		} else {
			next = c.Calls[i].Model
		}
	}
	return nil
}

// decodeCall reads one gen_metadata row; ok is false when it has no usage
// record (its model is still read).
func decodeCall(idx int, data []byte, stepAt func(int) (time.Time, bool)) (Call, bool, error) {
	call := Call{Index: idx}
	if _, err := fields(data); err != nil {
		return call, false, err
	}
	model, err := text(data, fieldModel...)
	if err != nil {
		return call, false, err
	}
	call.Model = model
	usage, ok, err := get(data, fieldUsage...)
	if err != nil || !ok || usage.wire != wireBytes {
		return call, false, err
	}
	u, err := varints(usage.bytes)
	if err != nil {
		return call, false, err
	}
	call.Input, call.Output, call.CacheRead, call.Reasoning = u[usageInput], u[usageOutput], u[usageCacheRead], u[usageThinking]
	if ctx, ok, err := get(data, fieldContext...); err != nil {
		return call, false, err
	} else if ok && ctx.wire == wireBytes {
		v, err := varints(ctx.bytes)
		if err != nil {
			return call, false, err
		}
		call.Context, call.Window = v[contextTokens], v[contextWindow]
	}
	steps, ok, err := get(data, fieldCallSteps)
	if err != nil {
		return call, false, err
	}
	if ok && steps.wire == wireBytes {
		for b := steps.bytes; len(b) > 0; {
			v, n := varint(b)
			if n == 0 {
				break
			}
			b = b[n:]
			if at, ok := stepAt(int(v)); ok {
				call.At = at
				break
			}
		}
	}
	return call, true, nil
}

// varints are a message's varint fields by number; the last one wins. Each
// is kept within int64.
func varints(b []byte) (map[int]int64, error) {
	fs, err := fields(b)
	if err != nil {
		return nil, err
	}
	out := map[int]int64{}
	for _, f := range fs {
		if f.wire == wireVarint && f.value <= 1<<62 {
			out[f.num] = int64(f.value)
		}
	}
	return out, nil
}

// LatestCall is the conversation's latest model call, for a reading taken
// while it runs: only the newest rows (and earlier ones while the model is
// still unnamed) and the step it names are read. agy can write a call's row
// before its usage record, so a newest row without one is passed over for
// the latest row that has one. ok is false when gen_metadata records no
// call with a usage record yet. A row that does not decode is an error: it
// is no reading.
func LatestCall(path string) (call Call, ok bool, err error) {
	db, closeDB, err := openSnapshot(path)
	if err != nil {
		return call, false, err
	}
	defer closeDB()
	// The snapshot has one connection: each query is done before the next.
	stepAt := func(i int) (time.Time, bool) {
		var payload []byte
		if db.QueryRow(`SELECT step_payload FROM steps WHERE idx = ?`, i).Scan(&payload) != nil {
			return time.Time{}, false
		}
		at, err := timestamp(payload, fieldStepAt...)
		return at, err == nil && !at.IsZero()
	}
	var idx int
	var data []byte
	has := false
	for tries, below := 0, math.MaxInt64; !has; tries++ {
		if tries == maxRowsWithoutUsage {
			return call, false, nil
		}
		switch err := db.QueryRow(`SELECT idx, data FROM gen_metadata WHERE idx < ? ORDER BY idx DESC LIMIT 1`, below).Scan(&idx, &data); {
		case errors.Is(err, sql.ErrNoRows), err != nil && strings.Contains(err.Error(), "no such table"):
			return call, false, nil
		case err != nil:
			return call, false, err
		}
		below = idx
		if call, has, err = decodeCall(idx, data, stepAt); err != nil {
			return call, false, fmt.Errorf("model call %d cannot be decoded: %w", idx, err)
		}
	}
	// An unnamed row takes the model of the latest earlier row that names
	// one.
	for before := idx; call.Model == ""; {
		if err := db.QueryRow(`SELECT idx, data FROM gen_metadata WHERE idx < ? ORDER BY idx DESC LIMIT 1`, before).Scan(&before, &data); err != nil {
			break
		}
		if m, err := text(data, fieldModel...); err == nil {
			call.Model = m
		}
	}
	return call, true, nil
}

// maxRowsWithoutUsage bounds how many newest rows without a usage record
// LatestCall passes over: agy writes one ahead of its record, not more.
const maxRowsWithoutUsage = 16
