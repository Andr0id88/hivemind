package opencode

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

func TestReadSessionResolvesAVirtualPath(t *testing.T) {
	dir := t.TempDir()
	db := octest.BuildDB(t, dir, quickMeadow())
	s, err := ReadSession(agent.SessionPath(db, "ses_a"))
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "ses_a" || len(s.Messages) != 2 || s.LastSeq() != 2 {
		t.Fatalf("session = %+v", s)
	}
	if _, err := ReadSession(agent.SessionPath(db, "ses_gone")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a session not in the database: %v, want not-exist", err)
	}
	if _, err := ReadSession(agent.SessionPath(filepath.Join(t.TempDir(), "opencode.db"), "ses_a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no database: %v, want not-exist", err)
	}
	if _, err := ReadSession(db); err == nil {
		t.Error("a path naming no session was read")
	}
}

// A session opencode adds after a read is seen on the next one: the kept
// read lasts only while the database and its log are unchanged.
func TestReadSessionSeesNewWrites(t *testing.T) {
	dir := t.TempDir()
	db := octest.BuildDB(t, dir, quickMeadow())
	if _, err := ReadSession(agent.SessionPath(db, "ses_a")); err != nil {
		t.Fatal(err)
	}
	octest.WALOnly(t, dir, octest.Session{ID: "ses_b", Slug: "b", Directory: "/work/b", Created: t0, Updated: t0,
		Messages: []octest.Message{{ID: "msg_b1", Type: "user", Seq: 1, At: t0, Text: "neste"}}})
	s, err := ReadSession(agent.SessionPath(db, "ses_b"))
	if err != nil || len(s.Messages) != 1 {
		t.Fatalf("after a write: %+v %v", s, err)
	}
}

// The write, edit and shell parts opencode v2.5.0 really wrote: the shell
// tool is named "shell" in v2, its exit status is metadata.exit, and a
// write and an edit name their file "path".
func TestParseRealToolParts(t *testing.T) {
	m := Message{ID: "msg_1", At: t0}
	cases := []struct {
		data                         string
		name, call, command, file    string
		output                       string
		shell, writes, failed, exits bool
	}{
		{data: octest.RealWrite, name: "write", call: "call_f2d966510b764bedbd0a5f06", file: octest.RealProj + "/notes.txt",
			output: "Created file successfully: notes.txt", writes: true},
		{data: octest.RealEdit, name: "edit", call: "call_76b4d0543a664ffb8e9bbf43", file: octest.RealProj + "/notes.txt",
			output: "Edited notes.txt (1 replacement)", writes: true},
		{data: octest.RealShell, name: "shell", call: "call_184f06db032c43c6b3b4c8bb", command: "ls -la", shell: true, exits: true},
	}
	for _, c := range cases {
		tl, err := ParseTool(m, Part{Ordinal: 0, Type: "tool", Data: json.RawMessage(c.data)})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if tl.Name != c.name || tl.Call != c.call || tl.Status != "completed" || tl.Command != c.command || tl.File != c.file ||
			tl.Shell() != c.shell || tl.Writes() != c.writes || tl.Failed() != c.failed || tl.HasExit != c.exits || tl.Exit != 0 ||
			!tl.Started() || !tl.Ended() || !tl.At.Equal(t0) {
			t.Errorf("%s: %+v", c.name, tl)
		}
		if c.output != "" && tl.Output != c.output {
			t.Errorf("%s: output %q, want %q", c.name, tl.Output, c.output)
		}
	}
	sh, _ := ParseTool(m, Part{Data: json.RawMessage(octest.RealShell)})
	if want := "total 8\n"; len(sh.Output) < len(want) || sh.Output[:len(want)] != want {
		t.Errorf("shell output = %q", sh.Output)
	}
}

// The adapter reads the real parts into a command with its result and two
// file writes of the same file.
func TestRealToolPartsBecomeEvents(t *testing.T) {
	dir := t.TempDir()
	at := time.UnixMilli(1796813054000)
	s := octest.Session{ID: "ses_t", Slug: "tools", Directory: octest.RealProj, Created: at, Updated: at,
		Messages: []octest.Message{
			{ID: "msg_u", Type: "user", Seq: 1, At: at, Text: "skriv notes.txt"},
			{ID: "msg_a", Type: "assistant", Seq: 2, At: at, Model: "local-coder", Provider: "goophy", Tokens: octest.Tokens{Input: 10, Output: 2},
				Parts: []octest.Part{
					{Ordinal: 0, Type: "tool", CallID: "call_f2d966510b764bedbd0a5f06", Data: json.RawMessage(octest.RealWrite)},
					{Ordinal: 1, Type: "tool", CallID: "call_76b4d0543a664ffb8e9bbf43", Data: json.RawMessage(octest.RealEdit)},
					{Ordinal: 2, Type: "tool", CallID: "call_184f06db032c43c6b3b4c8bb", Data: json.RawMessage(octest.RealShell)},
				}},
		}}
	octest.BuildDB(t, dir, s)
	events, stats := readAll(t, dir)
	evs := events["ses_t"]
	w := ofType[agent.FileWrite](evs)
	if len(w) != 2 || w[0].Tool != "write" || w[1].Tool != "edit" || w[0].Path != octest.RealProj+"/notes.txt" || w[1].Path != w[0].Path ||
		w[1].Key != "ses_t/call_76b4d0543a664ffb8e9bbf43@0" {
		t.Errorf("file writes = %+v", w)
	}
	c, r := ofType[agent.Command](evs), ofType[agent.CommandResult](evs)
	if len(c) != 1 || c[0].Text != "ls -la" || c[0].Tool != "shell" || c[0].Key != "ses_t/call_184f06db032c43c6b3b4c8bb" {
		t.Errorf("commands = %+v", c)
	}
	if len(r) != 1 || r[0].Exit != 0 || r[0].Failed {
		t.Errorf("results = %+v", r)
	}
	if st := stats["ses_t"]; st.Warns() || st.Unread != 0 {
		t.Errorf("stats = %+v", st)
	}
}

// DoneSeq stops short of an assistant message whose turn has not ended:
// opencode still fills its row in under the same seq.
func TestDoneSeq(t *testing.T) {
	msgs := func(types ...string) *Session {
		s := &Session{}
		for i, ty := range types {
			s.Messages = append(s.Messages, Message{Type: ty, Seq: int64(i + 1)})
		}
		return s
	}
	for _, c := range []struct {
		types []string
		want  int64
	}{
		{nil, 0},
		{[]string{"user"}, 1},
		{[]string{"assistant"}, 0},
		{[]string{"user", "assistant"}, 1},
		{[]string{"user", "assistant", "assistant"}, 2},
		{[]string{"user", "assistant", "idle"}, 3},
	} {
		if got := msgs(c.types...).DoneSeq(); got != c.want {
			t.Errorf("DoneSeq(%v) = %d, want %d", c.types, got, c.want)
		}
	}
}

// Two backup files can have the same size and modification time even
// though restoring one over the other changes every session.
func replacementDBs(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	makeDB := func(name, id string) string {
		db := octest.BuildDB(t, filepath.Join(dir, name), octest.Session{ID: id, Directory: "/work", Created: t0, Updated: t0})
		if err := os.Chtimes(db, t0, t0); err != nil {
			t.Fatal(err)
		}
		return db
	}
	a, b := makeDB("current", "ses_a"), makeDB("backup", "ses_b")
	first, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}
	second, err := os.Stat(b)
	if err != nil {
		t.Fatal(err)
	}
	if first.Size() != second.Size() || !first.ModTime().Equal(second.ModTime()) || os.SameFile(first, second) {
		t.Fatal("fixture must differ only in file identity and content")
	}
	return a, b
}

func TestReadSessionAfterDatabaseReplacement(t *testing.T) {
	current, backup := replacementDBs(t)
	a := &Adapter{Home: filepath.Dir(current)}
	srcs, err := a.Sources()
	if err != nil || len(srcs) != 1 {
		t.Fatalf("initial listing: %d sources, %v", len(srcs), err)
	}
	if err := os.Rename(backup, current); err != nil {
		t.Fatal(err)
	}
	if _, _, err := srcs[0].Read(); !errors.Is(err, agent.ErrRetry) {
		t.Errorf("source from replaced database: %v, want retry", err)
	}
	if _, err := ReadSession(agent.SessionPath(current, "ses_b")); err != nil {
		t.Errorf("restored session: %v", err)
	}
	if _, err := ReadSession(agent.SessionPath(current, "ses_a")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old session: %v, want not-exist", err)
	}
}

func TestUnfinishedWritesStayOutOfFileHistory(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Messages[0].Parts = []octest.Part{
		{Ordinal: 0, Type: "tool", Data: json.RawMessage(octest.RealWrite)},
		{Ordinal: 1, Type: "tool", Data: json.RawMessage(`{"name":"write","state":{"status":"pending","input":{"path":"pending.txt"}}}`)},
		{Ordinal: 2, Type: "tool", Data: json.RawMessage(`{"name":"edit","state":{"status":"running","input":{"path":"running.txt"}}}`)},
	}
	octest.BuildDB(t, dir, s)
	evs, _ := readAll(t, dir)
	if got := ofType[agent.FileWrite](evs[s.ID]); len(got) != 1 || got[0].Path != octest.RealProj+"/notes.txt" {
		t.Fatalf("file writes = %+v", got)
	}
}
