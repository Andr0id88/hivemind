package takeover

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

// An opencode session's handoff: its last reply and the files its write
// and edit calls changed (the real v2.5.0 parts), relative to its folder.
// The prompts come from the store, as for every agent.
func TestOpencodeTakeover(t *testing.T) {
	t0 := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	db := octest.BuildDB(t, t.TempDir(), octest.Session{ID: "ses_a", Slug: "s", Directory: octest.RealProj, Created: t0, Updated: t0,
		Messages: []octest.Message{
			{ID: "msg_1", Type: "user", Seq: 1, At: t0, Text: "hei"},
			{ID: "msg_2", Type: "assistant", Seq: 2, At: t0, Model: "m", Tokens: octest.Tokens{Input: 1},
				Parts: []octest.Part{
					{Ordinal: 0, Type: "tool", Data: json.RawMessage(octest.RealWrite)},
					{Ordinal: 1, Type: "tool", Data: json.RawMessage(octest.RealEdit)},
					{Ordinal: 2, Type: "tool", Data: json.RawMessage(octest.RealShell)},
					{Ordinal: 3, Type: "text", Data: json.RawMessage(`{"type":"text","text":"hallo, notes.txt er skrevet"}`)},
				}},
			{ID: "msg_3", Type: "idle", Seq: 3, At: t0, Data: json.RawMessage(`{"outcome":"succeeded"}`)},
		}})
	s, err := Read("opencode", agent.SessionPath(db, "ses_a"), octest.RealProj)
	if err != nil {
		t.Fatal(err)
	}
	if s.From != "opencode" || s.Last != "hallo, notes.txt er skrevet" || len(s.Files) != 1 || s.Files[0] != "notes.txt" || s.FilesUnknown {
		t.Errorf("summary = %+v", s)
	}
	if _, err := Read("opencode", agent.SessionPath(db, "ses_gone"), octest.RealProj); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing session: %v", err)
	}
}

func TestOpencodeTakeoverRejectsUnreadableLatestReply(t *testing.T) {
	s := octest.Session{ID: "ses_a", Directory: octest.RealProj, Messages: []octest.Message{
		{ID: "a", Seq: 1, Type: "assistant", Parts: []octest.Part{
			{Type: "text", Data: json.RawMessage(`{"type":"text","text":"obsolete"}`)},
		}},
		{ID: "b", Seq: 2, Type: "assistant", Parts: []octest.Part{
			{Type: "text", Data: json.RawMessage(`{"type":"text","text":null}`)},
		}},
	}}
	db := octest.BuildDB(t, t.TempDir(), s)
	got, err := Read("opencode", agent.SessionPath(db, s.ID), s.Directory)
	if err == nil || got.Last != "" {
		t.Fatalf("handoff with unreadable reply = %+v, err = %v", got, err)
	}
}

func TestOpencodeTakeoverOnlyIncludesCompletedWrites(t *testing.T) {
	s := octest.Session{ID: "ses_a", Directory: octest.RealProj, Messages: []octest.Message{
		{ID: "a", Seq: 1, Type: "assistant", Parts: []octest.Part{
			{Ordinal: 0, Type: "tool", Data: json.RawMessage(octest.RealWrite)},
			{Ordinal: 1, Type: "tool", Data: json.RawMessage(`{"name":"write","state":{"status":"pending","input":{"path":"pending.txt"}}}`)},
			{Ordinal: 2, Type: "tool", Data: json.RawMessage(`{"name":"edit","state":{"status":"running","input":{"path":"running.txt"}}}`)},
			{Ordinal: 3, Type: "tool", Data: json.RawMessage(`{"name":"edit","state":{"status":"error","input":{"path":"error.txt"}}}`)},
		}},
	}}
	db := octest.BuildDB(t, t.TempDir(), s)
	got, err := Read("opencode", agent.SessionPath(db, s.ID), s.Directory)
	if err != nil || len(got.Files) != 1 || got.Files[0] != "notes.txt" {
		t.Fatalf("changed files = %v, err = %v", got.Files, err)
	}
}
