package timeline

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

var ocT0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

// ocSession is a prompt and its reply, then a prompt answered with the
// write, edit and shell calls opencode v2.5.0 really wrote.
func ocSession() octest.Session {
	return octest.Session{ID: "ses_a", Slug: "quick-meadow", Directory: octest.RealProj, Created: ocT0, Updated: ocT0,
		Messages: []octest.Message{
			{ID: "msg_1", Type: "user", Seq: 1, At: ocT0, Text: "hei"},
			{ID: "msg_2", Type: "assistant", Seq: 2, At: ocT0.Add(time.Second), Model: "local-coder", Provider: "goophy",
				Tokens: octest.Tokens{Input: 4966, Output: 5, Reasoning: 33},
				Parts: []octest.Part{
					{Ordinal: 0, Type: "reasoning", Data: json.RawMessage(`{"type":"reasoning","text":"hmm"}`)},
					{Ordinal: 1, Type: "text", Data: json.RawMessage(`{"type":"text","text":"hallo"}`)},
				}},
			{ID: "msg_3", Type: "idle", Seq: 3, At: ocT0.Add(2 * time.Second), Data: json.RawMessage(`{"outcome":"succeeded"}`)},
			{ID: "msg_4", Type: "user", Seq: 4, At: ocT0.Add(time.Minute), Text: "skriv notes.txt"},
			{ID: "msg_5", Type: "assistant", Seq: 5, At: ocT0.Add(time.Minute + time.Second), Model: "local-coder", Provider: "goophy",
				Tokens: octest.Tokens{Input: 1254, Output: 27, CacheRead: 1088},
				Parts: []octest.Part{
					{Ordinal: 0, Type: "tool", CallID: "call_f2d966510b764bedbd0a5f06", Data: json.RawMessage(octest.RealWrite)},
					{Ordinal: 1, Type: "tool", CallID: "call_76b4d0543a664ffb8e9bbf43", Data: json.RawMessage(octest.RealEdit)},
					{Ordinal: 2, Type: "tool", CallID: "call_184f06db032c43c6b3b4c8bb", Data: json.RawMessage(octest.RealShell)},
				}},
		}}
}

func TestOpencodeTimeline(t *testing.T) {
	db := octest.BuildDB(t, t.TempDir(), ocSession())
	r, err := ReadSteps("opencode", agent.SessionPath(db, "ses_a"), octest.RealProj, nil)
	if err != nil {
		t.Fatal(err)
	}
	type want struct {
		kind       Kind
		text, tool string
		files      []string
	}
	ws := []want{
		{Prompt, "hei", "", nil},
		{Turn, "hallo", "", nil},
		{Prompt, "skriv notes.txt", "", nil},
		{Tool, "writing notes.txt", "write", []string{"notes.txt"}},
		{Tool, "editing notes.txt", "edit", []string{"notes.txt"}},
		{Tool, "running ls", "shell", nil},
	}
	if len(r.Rows) != len(ws) || r.Dropped != 0 {
		t.Fatalf("rows = %+v", r.Rows)
	}
	for i, w := range ws {
		g := r.Rows[i]
		if g.Kind != w.kind || g.Text != w.text || g.Tool != w.tool || len(g.Files) != len(w.files) || len(w.files) > 0 && g.Files[0] != w.files[0] || g.Failed {
			t.Errorf("row %d = %+v, want %+v", i, g, w)
		}
	}
	if turn := r.Rows[1]; turn.Input != 4966 || turn.Output != 5+33 || !turn.At.Equal(ocT0.Add(time.Second)) {
		t.Errorf("turn = %+v, want its tokens (output counting reasoning)", turn)
	}
	if write := r.Rows[3]; write.Input != 1254 || write.CacheRead != 1088 || write.Output != 27 {
		t.Errorf("a reply with no text charges its first call: %+v", write)
	}
	if sh := r.Rows[5]; !strings.HasPrefix(sh.Detail, "total 8") {
		t.Errorf("shell detail = %q", sh.Detail)
	}
}

// A database that cannot be read, or a session it does not hold, is an
// error, never an empty timeline.
func TestOpencodeTimelineUnreadable(t *testing.T) {
	db := octest.BuildDB(t, t.TempDir(), ocSession())
	if _, err := ReadSteps("opencode", agent.SessionPath(db, "ses_gone"), "", nil); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing session: %v", err)
	}
	bad := filepath.Join(t.TempDir(), "opencode.db")
	os.WriteFile(bad, []byte("not a database"), 0o600)
	if _, err := ReadSteps("opencode", agent.SessionPath(bad, "ses_a"), "", nil); err == nil {
		t.Error("an unreadable database gave a timeline")
	}
}

func TestOpencodeTimelineKeepsPendingToolWithoutAChangedFile(t *testing.T) {
	s := ocSession()
	reply := &s.Messages[4]
	reply.Parts = append(reply.Parts, octest.Part{Ordinal: 3, Type: "tool",
		Data: json.RawMessage(`{"name":"write","state":{"status":"pending","input":{"path":"pending.txt"}}}`)})
	db := octest.BuildDB(t, t.TempDir(), s)
	r, err := ReadSteps("opencode", agent.SessionPath(db, s.ID), s.Directory, nil)
	if err != nil || len(r.Rows) == 0 {
		t.Fatalf("timeline = %+v, err = %v", r, err)
	}
	if row := r.Rows[len(r.Rows)-1]; row.Tool != "write" || len(row.Files) != 0 {
		t.Fatalf("pending write = %+v", row)
	}
}
