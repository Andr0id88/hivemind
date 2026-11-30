// Package agytest builds synthetic Antigravity CLI (agy) data for tests: the
// schema and the protocol buffer field numbers observed in agy 1.5.9, with
// made-up ids, paths and text. No real conversation is copied. Readers in
// other packages (timeline, takeover, session export, the brain sweep) use it
// to test their Antigravity branch against the format the adapter reads.
package agytest

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// The protocol buffer wire types used here.
const (
	wireVarint = 0
	wireBytes  = 2
)

// Step types as agy writes them.
const (
	TypeUser   = 14
	TypeReply  = 15
	TypeResult = 132
)

func pbVarint(b []byte, v uint64) []byte {
	for v >= 0x80 {
		b = append(b, byte(v)|0x80)
		v >>= 7
	}
	return append(b, byte(v))
}

// Uint is a varint field.
func Uint(num int, v uint64) []byte {
	return pbVarint(pbVarint(nil, uint64(num)<<3|wireVarint), v)
}

// Bytes is a length-delimited field.
func Bytes(num int, v []byte) []byte {
	b := pbVarint(pbVarint(nil, uint64(num)<<3|wireBytes), uint64(len(v)))
	return append(b, v...)
}

// Msg is a nested message field made of parts.
func Msg(num int, parts ...[]byte) []byte { return Bytes(num, Concat(parts...)) }

// Time is a Timestamp message field.
func Time(num int, at time.Time) []byte {
	return Msg(num, Uint(1, uint64(at.Unix())), Uint(2, uint64(at.Nanosecond())))
}

// Concat joins encoded fields.
func Concat(parts ...[]byte) []byte {
	var b []byte
	for _, p := range parts {
		b = append(b, p...)
	}
	return b
}

// Meta is field 5, the step's metadata: when it was made and its
// conversation.
func Meta(conv string, at time.Time) []byte {
	return Msg(5, Time(1, at), Uint(3, 4), Msg(20, Bytes(1, []byte("trajectory-1")), Bytes(4, []byte(conv))))
}

// UserStep is step type 14: field 19 holds what was typed (19.2), the same
// text as an item (19.3.1), and the workspace URI (19.12.12).
func UserStep(conv, text, workspace string, at time.Time) []byte {
	return Concat(Uint(1, TypeUser), Uint(4, 3), Meta(conv, at),
		Msg(19, Bytes(2, []byte(text)), Msg(3, Bytes(1, []byte(text))), Bytes(4, nil),
			Msg(12, Msg(1, Uint(1, 1418)), Bytes(12, []byte("file://"+workspace)))))
}

// ReplyStep is step type 15: field 20 holds the reply (20.1) and its
// modified copy (20.8).
func ReplyStep(conv, text string, at time.Time) []byte {
	return Concat(Uint(1, TypeReply), Uint(4, 3), Meta(conv, at),
		Msg(20, Bytes(1, []byte(text)), Bytes(6, []byte("bot-1")), Bytes(8, []byte(text)), Uint(12, 2)))
}

// ToolCallStep is a type 15 turn that only calls a tool: thinking (20.3)
// and the call (20.7), no reply.
func ToolCallStep(conv string, at time.Time) []byte {
	return Concat(Uint(1, TypeReply), Uint(4, 3), Meta(conv, at),
		Msg(20, Bytes(3, []byte("thinking about it")), Msg(7, Bytes(1, []byte("call_1")), Bytes(2, []byte("run_command")))))
}

// ToolResultStep is step type 132, a tool's result.
func ToolResultStep(conv string, at time.Time) []byte {
	return Concat(Uint(1, TypeResult), Uint(4, 3), Meta(conv, at))
}

// GenMeta is one gen_metadata row: the steps it covers (2, packed), a small
// usage record and the model (3.28).
func GenMeta(model string, steps ...byte) []byte {
	return Call{Model: model, Steps: steps, Input: 100, Output: 20, Thinking: 5}.Bytes()
}

// Call is one model call as gen_metadata records it. Zero fields are left
// out, as protocol buffers leave them out.
type Call struct {
	Model string // 3.28; agy leaves it out of some rows
	Steps []byte // 2, packed: the steps the call made
	// 1.4, the call's usage: 2 input (uncached), 3 output (thinking
	// included), 5 cache read, 9 thinking; 10 is the output without the
	// thinking.
	Input, Output, CacheRead, Thinking uint64
	// 1.9.10: 1 the context agy counted for the call, 4 its window.
	Context, Window uint64
	NoUsage         bool // a row without 1.4
}

func opt(num int, v uint64) []byte {
	if v == 0 {
		return nil
	}
	return Uint(num, v)
}

// Bytes encodes the row.
func (c Call) Bytes() []byte {
	inner := [][]byte{Uint(3, 1418)}
	if !c.NoUsage {
		inner = append(inner, Msg(4, Uint(1, 1418), opt(2, c.Input), opt(3, c.Output), opt(5, c.CacheRead), Uint(6, 24),
			Bytes(7, []byte("bot-1")), opt(9, c.Thinking), opt(10, c.Output-c.Thinking)))
	}
	if c.Context > 0 || c.Window > 0 {
		inner = append(inner, Msg(9, Uint(2, 1<<64-1), Msg(10, opt(1, c.Context), opt(4, c.Window))))
	}
	inner = append(inner, Bytes(19, []byte("internal-model-name")), Msg(20, Bytes(1, []byte("model_enum")), Bytes(2, []byte("MODEL_PLACEHOLDER"))))
	b := Concat(Msg(1, inner...), Bytes(2, c.Steps))
	if c.Model != "" {
		b = append(b, Msg(3, Uint(1, 1418), Bytes(28, []byte(c.Model)))...)
	}
	return b
}

// Step is one row of a conversation's steps table.
type Step struct {
	Type    int
	Payload []byte
}

// Conv is one conversation: its summary row and, unless NoDB, its database.
type Conv struct {
	ID, Title, Preview, Workspace string
	LastUser, LastModified        time.Time
	Steps                         []Step
	Gen                           [][]byte
	NoDB                          bool
}

// SummarySchema and StepsSchema are agy 1.5.9's tables.
const SummarySchema = "CREATE TABLE `conversation_summaries` (`conversation_id` text,`title` text NOT NULL DEFAULT \"\",`preview` text NOT NULL DEFAULT \"\",`step_count` integer NOT NULL DEFAULT 0,`last_modified_time` datetime NOT NULL,`workspace_uris` text NOT NULL,`status` text NOT NULL DEFAULT \"\",`source` text NOT NULL DEFAULT \"\",`project_id` text NOT NULL DEFAULT \"\",`agent_name` text NOT NULL DEFAULT \"\",`parent_conversation_id` text NOT NULL DEFAULT \"\",`nesting_depth` integer NOT NULL DEFAULT 0,`battle_id` text NOT NULL DEFAULT \"\",`winning_conversation_id` text NOT NULL DEFAULT \"\",`not_fully_idle` numeric NOT NULL DEFAULT false,`killed` numeric NOT NULL DEFAULT false,`last_user_input_time` datetime NOT NULL,`last_user_input_step_index` integer NOT NULL DEFAULT -1,`app_data_dir` text NOT NULL DEFAULT \"\",`raw_summary` blob,`group_id` text NOT NULL DEFAULT \"\",PRIMARY KEY (`conversation_id`))"

const StepsSchema = "CREATE TABLE `steps` (`idx` integer,`step_type` integer NOT NULL DEFAULT 0,`status` integer NOT NULL DEFAULT 0,`has_subtrajectory` numeric NOT NULL DEFAULT false,`metadata` blob,`error_details` blob,`permissions` blob,`task_details` blob,`render_info` blob,`step_payload` blob,`step_format` integer NOT NULL DEFAULT 0,PRIMARY KEY (`idx`));" +
	"CREATE TABLE `gen_metadata` (`idx` integer,`data` blob,`size` integer NOT NULL DEFAULT 0,PRIMARY KEY (`idx`));" +
	"CREATE TABLE `trajectory_meta` (`trajectory_id` text,`cascade_id` text,`trajectory_type` integer,`source` integer,PRIMARY KEY (`trajectory_id`))"

// AgyTime is how agy writes a datetime column.
func AgyTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05.999999999-07:00") }

// Open opens a fixture database in WAL mode, as agy keeps them.
func Open(t testing.TB, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	return db
}

// Exec runs one statement or fails the test.
func Exec(t testing.TB, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// WriteConversation writes one conversation database at path, left
// checkpointed and closed.
func WriteConversation(t testing.TB, path string, steps []Step, gen [][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	db := Open(t, path)
	defer db.Close()
	Exec(t, db, StepsSchema)
	for i, s := range steps {
		Exec(t, db, "INSERT INTO steps(idx,step_type,status,step_payload) VALUES(?,?,3,?)", i, s.Type, s.Payload)
	}
	for i, g := range gen {
		Exec(t, db, "INSERT INTO gen_metadata(idx,data,size) VALUES(?,?,0)", i, g)
	}
}

// BuildHome writes an agy data root holding these conversations under a
// temporary directory and returns it.
func BuildHome(t testing.TB, convs ...Conv) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(root, "conversations"), 0o700); err != nil {
		t.Fatal(err)
	}
	sum := Open(t, filepath.Join(root, "conversation_summaries.db"))
	defer sum.Close()
	Exec(t, sum, SummarySchema)
	for _, c := range convs {
		uris, _ := json.Marshal([]string{"file://" + c.Workspace})
		Exec(t, sum, "INSERT INTO conversation_summaries(conversation_id,title,preview,step_count,last_modified_time,workspace_uris,status,last_user_input_time) VALUES(?,?,?,?,?,?,?,?)",
			c.ID, c.Title, c.Preview, len(c.Steps), AgyTime(c.LastModified), string(uris), "CASCADE_RUN_STATUS_IDLE", AgyTime(c.LastUser))
		if !c.NoDB {
			WriteConversation(t, filepath.Join(root, "conversations", c.ID+".db"), c.Steps, c.Gen)
		}
	}
	return root
}

// Exchange is a conversation of prompt and reply pairs in workspace, one
// minute apart from at: the steps of what a person typed and agy answered.
func Exchange(conv, workspace string, at time.Time, pairs ...[2]string) []Step {
	var out []Step
	for i, p := range pairs {
		t := at.Add(time.Duration(i) * time.Minute)
		out = append(out, Step{TypeUser, UserStep(conv, p[0], workspace, t)}, Step{TypeReply, ReplyStep(conv, p[1], t.Add(5*time.Second))})
	}
	return out
}
