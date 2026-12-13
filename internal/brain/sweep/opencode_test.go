package sweep

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

var ocT0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func ocExchange(id string, seq int64, pairs ...[2]string) []octest.Message {
	var out []octest.Message
	for i, p := range pairs {
		at := ocT0.Add(time.Duration(seq) * time.Minute)
		out = append(out,
			octest.Message{ID: id + "_u" + string(rune('a'+i)), Type: "user", Seq: seq, At: at, Text: p[0]},
			octest.Message{ID: id + "_a" + string(rune('a'+i)), Type: "assistant", Seq: seq + 1, At: at, Model: "m", Tokens: octest.Tokens{Input: 1},
				Parts: []octest.Part{{Ordinal: 0, Type: "text", Data: json.RawMessage(`{"type":"text","text":"` + p[1] + `"}`)}}})
		seq += 2
	}
	return out
}

func ocIdle(id string, seq int64) octest.Message {
	return octest.Message{ID: id + "_idle" + string(rune('0'+seq)), Type: "idle", Seq: seq, At: ocT0, Data: json.RawMessage(`{"outcome":"succeeded"}`)}
}

// An opencode session's digest is read by message: from offset 0 it holds
// the user's text, and its next offset is the last message's seq; from
// there only newer messages are read. (The turn has ended: an unfinished
// one is TestOpencodeUnfinishedReplyIsReadAgain.)
func TestBuildOpencode(t *testing.T) {
	dir := t.TempDir()
	msgs := ocExchange("m", 1, [2]string{"hei", "hallo"})
	msgs = append(msgs, octest.Message{ID: "m_tool", Type: "assistant", Seq: 3, At: ocT0, Model: "m", Tokens: octest.Tokens{Input: 1},
		Parts: []octest.Part{{Ordinal: 0, Type: "tool", Data: json.RawMessage(octest.RealShell)}}},
		ocIdle("m", 4))
	db := octest.BuildDB(t, dir, octest.Session{ID: "ses_a", Slug: "a", Directory: "/work/repo", Created: ocT0, Updated: ocT0, Messages: msgs})
	path := agent.SessionPath(db, "ses_a")
	d, err := Build("opencode", path, 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(d.Text, "USER: hei") || !strings.Contains(d.Text, "ASSISTANT: hallo") || !strings.Contains(d.Text, "TOOL shell: ls -la") ||
		d.End != 4 || d.Mine != 1 || !d.Day.Equal(ocT0.Add(time.Minute)) {
		t.Fatalf("digest = %+v", d)
	}
	again, err := Build("opencode", path, d.End, MaxDigest)
	if err != nil || again.Entries != 0 || again.End != 4 {
		t.Errorf("from the end: %+v %v", again, err)
	}
	if replaced, _ := Build("opencode", path, 99, MaxDigest); !strings.Contains(replaced.Text, "USER: hei") {
		t.Errorf("an offset past the last message reads from the start: %+v", replaced)
	}
	if _, err := Build("opencode", agent.SessionPath(db, "ses_gone"), 0, MaxDigest); err == nil {
		t.Error("a missing session gave a digest")
	}
}

// Every session in opencode.db shares the file, so a session's extent is
// its own seq: a write to one session leaves the others' unchanged,
// and only the session that grew is swept again.
func TestExtentOfOpencodeSessionsIsPerSession(t *testing.T) {
	dir := t.TempDir()
	db := octest.BuildDB(t, dir,
		octest.Session{ID: "ses_a", Slug: "a", Directory: "/work/a", Created: ocT0, Updated: ocT0,
			Messages: append(ocExchange("a", 1, [2]string{"hei", "hallo"}), ocIdle("a", 3))},
		octest.Session{ID: "ses_b", Slug: "b", Directory: "/work/b", Created: ocT0, Updated: ocT0,
			Messages: append(ocExchange("b", 1, [2]string{"x", "y"}, [2]string{"z", "w"}), ocIdle("b", 5))})
	a, b := agent.SessionPath(db, "ses_a"), agent.SessionPath(db, "ses_b")
	ea, err := extent("opencode", a)
	if err != nil || ea != 3 {
		t.Fatalf("extent a = %d, %v; want 3", ea, err)
	}
	eb, err := extent("opencode", b)
	if err != nil || eb != 5 {
		t.Fatalf("extent b = %d, %v; want 5", eb, err)
	}
	w := octest.Open(t, dir)
	defer w.Close()
	for _, m := range append(ocExchange("a2", 4, [2]string{"mer", "ja"}), ocIdle("a2", 6)) {
		octest.Exec(t, w, "INSERT INTO session_message(id,session_id,type,seq,time_created,time_updated,data) VALUES(?,?,?,?,?,?,?)",
			m.ID, "ses_a", m.Type, m.Seq, ocT0.UnixMilli(), ocT0.UnixMilli(), `{"text":"mer"}`)
	}
	if got, err := extent("opencode", a); err != nil || got != 6 {
		t.Errorf("extent a after it grew = %d, %v; want 6", got, err)
	}
	if got, err := extent("opencode", b); err != nil || got != eb {
		t.Errorf("extent b after a grew = %d, %v; want unchanged %d", got, err, eb)
	}
}

// A turn opencode has not ended (its newest message is an assistant
// message with no idle marker after it) can still grow in place, under
// the same seq: the digest and the extent stop short of it, as they stop
// short of a half-written last line, so the whole reply and its tool
// outcome are read once the turn ends.
func TestOpencodeUnfinishedReplyIsReadAgain(t *testing.T) {
	dir := t.TempDir()
	msgs := ocExchange("m", 1, [2]string{"hei", "hallo"}) // seq 1, 2
	msgs = append(msgs, octest.Message{ID: "m_idle", Type: "idle", Seq: 3, At: ocT0, Data: json.RawMessage(`{"outcome":"succeeded"}`)},
		octest.Message{ID: "m_u2", Type: "user", Seq: 4, At: ocT0, Text: "kjør testene"},
		octest.Message{ID: "m_a2", Type: "assistant", Seq: 5, At: ocT0, Model: "m", Tokens: octest.Tokens{Input: 1},
			Parts: []octest.Part{{Ordinal: 0, Type: "tool",
				Data: json.RawMessage(`{"type":"tool","id":"call_1","name":"shell","state":{"status":"running","input":{"command":"go test ./..."}}}`)}}})
	db := octest.BuildDB(t, dir, octest.Session{ID: "ses_a", Slug: "a", Directory: "/work/repo", Created: ocT0, Updated: ocT0, Messages: msgs})
	path := agent.SessionPath(db, "ses_a")
	d, err := Build("opencode", path, 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	if d.End != 4 || !strings.Contains(d.Text, "USER: kjør testene") || strings.Contains(d.Text, "go test") {
		t.Fatalf("digest of an unfinished turn = %+v, want it to stop before seq 5", d)
	}
	if ext, err := extent("opencode", path); err != nil || ext != 4 {
		t.Fatalf("extent = %d, %v; want 4", ext, err)
	}

	// opencode finishes the reply in place and ends the turn.
	w := octest.Open(t, dir)
	defer w.Close()
	octest.Exec(t, w, "UPDATE session_part SET data = ? WHERE message_id = 'm_a2' AND ordinal = 0",
		`{"type":"tool","id":"call_1","name":"shell","state":{"status":"completed","input":{"command":"go test ./..."},"content":[{"type":"text","text":"FAIL parser_test.go"}],"metadata":{"exit":1}}}`)
	octest.Exec(t, w, "INSERT INTO session_part(message_id,session_id,ordinal,type,time_created,time_updated,data) VALUES('m_a2','ses_a',1,'text',0,0,?)",
		`{"type":"text","text":"testene feiler i parseren"}`)
	octest.Exec(t, w, "INSERT INTO session_message(id,session_id,type,seq,time_created,time_updated,data) VALUES('m_idle2','ses_a','idle',6,0,0,'{\"outcome\":\"succeeded\"}')")
	if ext, err := extent("opencode", path); err != nil || ext != 6 {
		t.Fatalf("extent after the turn ended = %d, %v; want 6", ext, err)
	}
	next, err := Build("opencode", path, d.End, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"TOOL shell: go test ./...", "ERROR: FAIL parser_test.go", "ASSISTANT: testene feiler i parseren"} {
		if !strings.Contains(next.Text, want) {
			t.Errorf("digest after the turn ended lacks %q:\n%s", want, next.Text)
		}
	}
	if next.End != 6 || strings.Contains(next.Text, "kjør testene") {
		t.Errorf("next digest = %+v, want only the finished turn, End 6", next)
	}
}
