package sessionexport

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

var ocT0 = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func ocMeadow() octest.Session {
	return octest.Session{ID: "ses_a", Slug: "quick-meadow", Directory: "/work/repo", Created: ocT0, Updated: ocT0,
		Messages: []octest.Message{
			{ID: "msg_1", Type: "user", Seq: 1, At: ocT0, Text: "hei"},
			{ID: "msg_2", Type: "assistant", Seq: 2, At: ocT0.Add(10 * time.Second), Model: "local-coder", Tokens: octest.Tokens{Input: 4966, Output: 5},
				Parts: []octest.Part{
					{Ordinal: 0, Type: "reasoning", Data: json.RawMessage(`{"type":"reasoning","text":"hmm"}`)},
					{Ordinal: 1, Type: "text", At: ocT0.Add(11 * time.Second), Data: json.RawMessage(`{"type":"text","text":"hallo"}`)},
				}},
		}}
}

func TestExportOpencode(t *testing.T) {
	if !Supports("opencode") {
		t.Fatal("opencode is not exportable")
	}
	db := octest.BuildDB(t, t.TempDir(), ocMeadow())
	s, err := Read("opencode", "ses_a", agent.SessionPath(db, "ses_a"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Agent != "opencode" || s.ID != "ses_a" || s.Project != "/work/repo" || len(s.Entries) != 2 {
		t.Fatalf("session = %+v", s)
	}
	if e := s.Entries[0]; e.Kind != "prompt" || e.Text != "hei" || !e.At.Equal(ocT0) {
		t.Errorf("prompt = %+v", e)
	}
	if e := s.Entries[1]; e.Kind != "answer" || e.Text != "hallo" || !e.At.Equal(ocT0.Add(11*time.Second)) {
		t.Errorf("answer = %+v", e)
	}
}

// A shell call exports its command with its exit status, and every ended
// call its output, in the order opencode wrote them.
func TestExportOpencodeToolCalls(t *testing.T) {
	s := ocMeadow()
	s.Messages[1].Parts = append(s.Messages[1].Parts,
		octest.Part{Ordinal: 2, Type: "tool", Data: json.RawMessage(octest.RealWrite)},
		octest.Part{Ordinal: 3, Type: "tool", Data: json.RawMessage(octest.RealShell)})
	db := octest.BuildDB(t, t.TempDir(), s)
	got, err := Read("opencode", "ses_a", agent.SessionPath(db, "ses_a"))
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range got.Entries {
		kinds = append(kinds, e.Kind+":"+e.Tool)
	}
	if strings.Join(kinds, " ") != "prompt: answer: tool:write command:shell tool:shell" {
		t.Fatalf("entries = %v", kinds)
	}
	if c := got.Entries[3]; c.Text != "ls -la" || c.Exit == nil || *c.Exit != 0 || c.Failed {
		t.Errorf("command = %+v", c)
	}
	if o := got.Entries[4]; !strings.HasPrefix(o.Text, "total 8") {
		t.Errorf("output = %+v", o)
	}
}

func TestExportOpencodeUnreadable(t *testing.T) {
	db := octest.BuildDB(t, t.TempDir(), ocMeadow())
	if _, err := Read("opencode", "ses_gone", agent.SessionPath(db, "ses_gone")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing session: %v", err)
	}
	empty := octest.BuildDB(t, t.TempDir(), octest.Session{ID: "ses_e", Slug: "e", Created: ocT0, Updated: ocT0})
	if _, err := Read("opencode", "ses_e", agent.SessionPath(empty, "ses_e")); err == nil || !strings.Contains(err.Error(), "no supported conversation text") {
		t.Errorf("empty session: %v", err)
	}
}

func TestOpenCodeExportRejectsMissingReplyTime(t *testing.T) {
	s := ocMeadow()
	s.Messages[1].At = time.UnixMilli(0)
	s.Messages[1].Parts[1].At = time.UnixMilli(0)
	db := octest.BuildDB(t, t.TempDir(), s)
	got, err := Read("opencode", s.ID, agent.SessionPath(db, s.ID))
	if err == nil || !strings.Contains(err.Error(), "timestamp") || len(got.Entries) != 0 {
		t.Fatalf("exported %d entries with a missing reply timestamp, err = %v", len(got.Entries), err)
	}
}

func TestOpenCodeExportRejectsWrongSession(t *testing.T) {
	s := ocMeadow()
	db := octest.BuildDB(t, t.TempDir(), s)
	got, err := Read("opencode", "ses_other", agent.SessionPath(db, s.ID))
	if err == nil || len(got.Entries) != 0 {
		t.Fatalf("exported %d entries from a different session, err = %v", len(got.Entries), err)
	}
}

func TestOpenCodeExportRejectsMissingAndUnsupportedContent(t *testing.T) {
	for _, tc := range []struct{ name, kind, data string }{
		{"missing user text", "user", `{"files":[]}`},
		{"user attachment", "user", `{"text":"describe this","files":[{"type":"file","mime":"image/png"}]}`},
		{"missing answer text", "text", `{"type":"text","text":null}`},
		{"non-text tool output", "tool", `{"name":"read","state":{"status":"completed","content":[{"type":"text","text":"partial"},{"type":"image"}]}}`},
		{"bad tool output", "tool", `{"name":"read","state":{"status":"completed","content":[{"type":"text","text":42}]}}`},
		{"missing shell command", "tool", `{"name":"shell","state":{"status":"completed","input":{},"content":[{"type":"text","text":"output"}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := ocMeadow()
			if tc.kind == "user" {
				s.Messages[0].Data = json.RawMessage(tc.data)
			} else {
				s.Messages[1].Parts = append(s.Messages[1].Parts, octest.Part{Ordinal: 2, Type: tc.kind, Data: json.RawMessage(tc.data)})
			}
			db := octest.BuildDB(t, t.TempDir(), s)
			got, err := Read("opencode", s.ID, agent.SessionPath(db, s.ID))
			if err == nil || len(got.Entries) != 0 {
				t.Fatalf("partial export returned %d entries, err = %v", len(got.Entries), err)
			}
		})
	}
}

func TestOpenCodeExportDoesNotReportNullExitAsSuccess(t *testing.T) {
	s := ocMeadow()
	s.Messages[1].Parts = append(s.Messages[1].Parts, octest.Part{Ordinal: 2, Type: "tool",
		Data: json.RawMessage(`{"name":"shell","state":{"status":"error","input":{"command":"make"},"metadata":{"exit":null}}}`)})
	db := octest.BuildDB(t, t.TempDir(), s)
	got, err := Read("opencode", s.ID, agent.SessionPath(db, s.ID))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := Render(got)
	if err != nil || strings.Contains(preview.Markdown, "Exit code: 0") || !strings.Contains(preview.Markdown, "Failed") {
		t.Fatalf("command status in preview: %v\n%s", err, preview.Markdown)
	}
}
