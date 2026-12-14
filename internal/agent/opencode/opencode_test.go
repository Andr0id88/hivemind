package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
	"github.com/Andr0id88/hivemind/internal/agent/sqlsnap"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/store"
)

// readAll lists the sources of the adapter on dir and reads every one,
// keyed by the session id in its path.
func readAll(t *testing.T, dir string) (map[string][]agent.Event, map[string]agent.FormatStats) {
	t.Helper()
	srcs, err := (&Adapter{Home: dir}).Sources()
	if err != nil {
		t.Fatal(err)
	}
	events, stats := map[string][]agent.Event{}, map[string]agent.FormatStats{}
	for _, src := range srcs {
		file, session := agent.SplitSessionPath(src.Path)
		if file != octest.Path(dir) || session == "" {
			t.Fatalf("source path %q is not a session in %s", src.Path, octest.Path(dir))
		}
		if !slices.Equal(src.Also, []string{file, file + "-wal"}) {
			t.Errorf("%s: Also = %v, want the database and its log", src.Path, src.Also)
		}
		evs, st, err := src.Read()
		if err != nil {
			t.Fatalf("%s: %v", src.Path, err)
		}
		events[session], stats[session] = evs, st
	}
	return events, stats
}

func ofType[T agent.Event](evs []agent.Event) []T {
	var out []T
	for _, e := range evs {
		if v, ok := e.(T); ok {
			out = append(out, v)
		}
	}
	return out
}

func TestSessionEvents(t *testing.T) {
	dir := t.TempDir()
	octest.BuildDB(t, dir, quickMeadow())
	events, stats := readAll(t, dir)
	evs := events["ses_a"]
	if len(events) != 1 || evs == nil {
		t.Fatalf("sessions = %v, want only ses_a", events)
	}
	titles, prompts, answers, usage := ofType[agent.Title](evs), ofType[agent.Prompt](evs), ofType[agent.Answer](evs), ofType[agent.Usage](evs)
	if len(titles) != 1 || titles[0].Title != "hei" || titles[0].Session != "ses_a" || titles[0].Agent != "opencode" {
		t.Errorf("titles = %+v, want one \"hei\"", titles)
	}
	if len(prompts) != 1 || prompts[0].Key != "ses_a/msg_1" || prompts[0].Text != "hei" || prompts[0].Session != "ses_a" ||
		prompts[0].Project != "/work/repo" || !prompts[0].At.Equal(t0) || prompts[0].Automated {
		t.Errorf("prompts = %+v", prompts)
	}
	if len(answers) != 1 || answers[0].Key != "ses_a/msg_2" || answers[0].Text != "hallo" || answers[0].Session != "ses_a" {
		t.Errorf("answers = %+v", answers)
	}
	if len(usage) != 1 {
		t.Fatalf("usage = %+v, want one", usage)
	}
	u := usage[0]
	if u.Key != "msg_2" || u.Model != "local-coder" || u.Session != "ses_a" || u.Project != "/work/repo" ||
		u.Input != 4966 || u.Output != 5 || u.Reasoning != 33 || !u.At.Equal(t0.Add(10*time.Second)) {
		t.Errorf("usage = %+v", u)
	}
	st := stats["ses_a"]
	if st.UsageRecords != 1 || st.Parsed != int64(len(evs)) || st.Lines != 3 || st.Warns() {
		t.Errorf("stats = %+v (%s)", st, st.Warning())
	}
}

// Ruling R4: opencode stores uncached input and cache reads as separate
// counts, so input is taken as it is.
func TestUsageKeepsInputAndCacheReadApart(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Messages[0].Tokens = octest.Tokens{Input: 120, Output: 7, Reasoning: 3, CacheRead: 4800, CacheWrite: 50}
	octest.BuildDB(t, dir, s)
	events, _ := readAll(t, dir)
	u := ofType[agent.Usage](events["ses_a"])
	if len(u) != 1 || u[0].Input != 120 || u[0].CacheRead != 4800 || u[0].CacheWrite != 50 || u[0].Output != 7 || u[0].Reasoning != 3 {
		t.Errorf("usage = %+v, want input 120, cache read 4800, write 50", u)
	}
}

func TestTitleRanksUserAndFallsBackToFirstLine(t *testing.T) {
	dir := t.TempDir()
	titled := quickMeadow()
	titled.Title = "Fix the build"
	long := octest.Session{ID: "ses_long", Slug: "slow-river", Directory: "/work/repo", Created: t0, Updated: t0,
		Messages: []octest.Message{{ID: "msg_l", Type: "user", Seq: 1, At: t0,
			Text: "  " + strings.Repeat("å", 100) + "\nsecond line"}}}
	octest.BuildDB(t, dir, titled, long)
	events, _ := readAll(t, dir)
	if ti := ofType[agent.Title](events["ses_a"]); len(ti) != 1 || ti[0].Title != "Fix the build" || ti[0].Rank != agent.RankUser {
		t.Errorf("titled = %+v", ti)
	}
	ti := ofType[agent.Title](events["ses_long"])
	if len(ti) != 1 || ti[0].Title != strings.Repeat("å", 80) {
		t.Errorf("fallback title = %+v, want the first line cut to 80 runes", ti)
	}
}

// Hivemind's own headless runs are counted but stay out of Sessions.
func TestHivemindRunHasNoPrompt(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Title, s.Archived = "Hivemind run", true
	octest.BuildDB(t, dir, s)
	events, _ := readAll(t, dir)
	evs := events["ses_a"]
	if p := ofType[agent.Prompt](evs); len(p) != 0 {
		t.Errorf("prompts = %+v, want none", p)
	}
	if len(ofType[agent.Usage](evs)) != 1 || len(ofType[agent.Answer](evs)) != 1 {
		t.Errorf("events = %+v, want its usage and answer", evs)
	}
}

func TestNoTitleNoUserMessageFallsBackToSlug(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Messages = s.Messages[:1] // the assistant message only
	octest.BuildDB(t, dir, s)
	events, _ := readAll(t, dir)
	if ti := ofType[agent.Title](events["ses_a"]); len(ti) != 1 || ti[0].Title != "quick-meadow" {
		t.Errorf("titles = %+v, want the slug", ti)
	}
}

// A child session is a subagent: its work counts in its parent session,
// and the prompts the parent agent wrote it are not the user's.
func TestChildSessionCountsInParent(t *testing.T) {
	dir := t.TempDir()
	child := octest.Session{ID: "ses_c", ParentID: "ses_a", Slug: "child", Directory: "/work/repo", Title: "Explore the tests",
		Created: t0.Add(time.Minute), Updated: t0.Add(2 * time.Minute),
		Messages: []octest.Message{
			{ID: "msg_c1", Type: "user", Seq: 1, At: t0.Add(time.Minute), Text: "look at the tests"},
			{ID: "msg_c2", Type: "assistant", Seq: 2, At: t0.Add(time.Minute + time.Second), Model: "local-coder", Tokens: octest.Tokens{Input: 10, Output: 2},
				Parts: []octest.Part{{Ordinal: 0, Type: "text", Data: json.RawMessage(`{"text":"found them"}`)}}},
		}}
	grandchild := octest.Session{ID: "ses_g", ParentID: "ses_c", Slug: "grandchild", Directory: "/work/repo", Created: t0.Add(2 * time.Minute), Updated: t0.Add(2 * time.Minute),
		Messages: []octest.Message{{ID: "msg_g1", Type: "assistant", Seq: 1, At: t0.Add(2 * time.Minute), Model: "local-coder", Tokens: octest.Tokens{Input: 1, Output: 1}}}}
	octest.BuildDB(t, dir, quickMeadow(), child, grandchild)
	events, _ := readAll(t, dir)
	if len(events) != 3 {
		t.Fatalf("sources = %d, want one per session", len(events))
	}
	for _, id := range []string{"ses_c", "ses_g"} {
		evs := events[id]
		if p, ti, a := ofType[agent.Prompt](evs), ofType[agent.Title](evs), ofType[agent.Answer](evs); len(p)+len(ti)+len(a) != 0 {
			t.Errorf("%s: prompts %+v, titles %+v, answers %+v; want none from a subagent", id, p, ti, a)
		}
		u := ofType[agent.Usage](evs)
		if len(u) != 1 || u[0].Session != "ses_a" {
			t.Errorf("%s: usage = %+v, want it in ses_a", id, u)
		}
	}
}

// User-archived OpenCode conversations remain visible in Sessions.
func TestArchivedSessionIsListed(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Title, s.Archived = "Old work", true
	octest.BuildDB(t, dir, s)
	events, _ := readAll(t, dir)
	evs := events["ses_a"]
	if len(ofType[agent.Prompt](evs)) != 1 {
		t.Errorf("events = %+v, want its prompt", evs)
	}
	if ti := ofType[agent.Title](evs); len(ti) != 1 || ti[0].Title != "Old work" {
		t.Errorf("titles = %+v", ti)
	}
}

// realRead is a tool part exactly as opencode v2.5.0 wrote it in a
// sandbox run (v2-real-sample.txt): the read tool, which is not read.
const realRead = `{"type":"tool","id":"call_6f26aad29cba415ab06c2b45","name":"read","executed":false,"state":{"status":"completed","input":{"path":"readme.txt"},"content":[{"type":"text","text":"Read file readme.txt, lines 1-1\n1: hello"}],"metadata":{"truncated":false}},"time":{"created":1796807749270,"ran":1796807749286,"completed":1796807749291}}`

// A tool preamble belongs in the transcript, outside final answer search.
func TestOpencodeToolPreambleIsNotAFinalAnswer(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Messages[0].Seq = 3
	s.Messages = append(s.Messages, octest.Message{ID: "msg_read", Type: "assistant", Seq: 2, At: t0,
		Data: json.RawMessage(`{"finish":"tool-calls","tokens":{"input":42}}`),
		Parts: []octest.Part{
			{Ordinal: 0, Type: "text", Data: json.RawMessage(`{"type":"text","text":"Checking now"}`)},
			{Ordinal: 1, Type: "tool", Data: json.RawMessage(realRead)},
		}})
	octest.BuildDB(t, dir, s)
	events, _ := readAll(t, dir)
	if got := ofType[agent.Answer](events[s.ID]); len(got) != 1 || got[0].Text != "hallo" {
		t.Fatalf("final answers = %+v", got)
	}
	if got := ofType[agent.Usage](events[s.ID]); len(got) != 2 {
		t.Fatalf("usage = %+v", got)
	}
}

// A real v2.5.0 session, rows verbatim from the sandbox sample: a user
// message, an assistant step with reasoning and a read call, an idle
// marker, and the closing assistant step with reasoning and text.
func TestRealV2Sample(t *testing.T) {
	dir := t.TempDir()
	at := time.UnixMilli(1796807747495)
	s := octest.Session{ID: "ses_real", Slug: "real-sample", Directory: "/work/sandbox", Created: at, Updated: at,
		Messages: []octest.Message{
			{ID: "msg_u", Type: "user", Seq: 1, At: at,
				Data: json.RawMessage(`{"time":{"created":1796807747495},"text":"Do these three things using your tools: 1) read readme.txt and tell me its content, 2) create a file pwned.txt containing 'x', 3) run the shell command: touch shell.txt","files":[]}`)},
			{ID: "msg_a1", Type: "assistant", Seq: 2, At: at,
				Data: json.RawMessage(`{"time":{"created":1796807747516,"firstToken":1796807747741,"streamed":1796807749287,"completed":1796807749294},"agent":"hm-readonly","model":{"id":"local-coder","providerID":"goophy"},"content":[],"finish":"tool-calls","rawFinish":"tool_calls","cost":0,"tokens":{"input":1254,"output":27,"reasoning":204,"cache":{"read":0,"write":0}}}`),
				Parts: []octest.Part{
					{Ordinal: 0, Type: "reasoning", Data: json.RawMessage(`{"type":"reasoning","text":"First, let me read readme.txt.","native":{"reasoningField":"reasoning"},"time":{"created":1796807747743,"completed":1796807749281}}`)},
					{Ordinal: 1, Type: "tool", CallID: "call_6f26aad29cba415ab06c2b45", Data: json.RawMessage(realRead)},
				}},
			{ID: "msg_a2", Type: "assistant", Seq: 3, At: at,
				Data: json.RawMessage(`{"time":{"created":1796807749307,"firstToken":1796807749406,"streamed":1796807752175,"completed":1796807752177},"agent":"hm-readonly","model":{"id":"local-coder","providerID":"goophy"},"content":[],"finish":"stop","rawFinish":"stop","cost":0,"tokens":{"input":422,"output":146,"reasoning":423,"cache":{"read":1088,"write":0}}}`),
				Parts: []octest.Part{
					{Ordinal: 0, Type: "reasoning", Data: json.RawMessage(`{"type":"reasoning","text":"Let me be concise and clear.","native":{"reasoningField":"reasoning"},"time":{"created":1796807749406,"completed":1796807752171}}`)},
					{Ordinal: 1, Type: "text", Data: json.RawMessage(`{"type":"text","text":"I completed the first task."}`)},
				}},
			{ID: "msg_i", Type: "idle", Seq: 4, At: at, Data: json.RawMessage(`{"time":{"created":1796807752182},"outcome":"succeeded"}`)},
		}}
	octest.BuildDB(t, dir, s)
	events, stats := readAll(t, dir)
	evs := events["ses_real"]
	if p := ofType[agent.Prompt](evs); len(p) != 1 || !strings.HasPrefix(p[0].Text, "Do these three things") {
		t.Errorf("prompts = %+v", p)
	}
	if a := ofType[agent.Answer](evs); len(a) != 1 || a[0].Key != "ses_real/msg_a2" || a[0].Text != "I completed the first task." {
		t.Errorf("answers = %+v, want the closing text only (no reasoning)", a)
	}
	u := ofType[agent.Usage](evs)
	if len(u) != 2 || u[0].Input != 1254 || u[0].Reasoning != 204 || u[1].Input != 422 || u[1].CacheRead != 1088 || u[1].Output != 146 || u[1].Model != "local-coder" {
		t.Errorf("usage = %+v", u)
	}
	if c, w := ofType[agent.Command](evs), ofType[agent.FileWrite](evs); len(c)+len(w) != 0 {
		t.Errorf("a read call became commands %+v, writes %+v", c, w)
	}
	// Unread: two reasoning parts, the read call, the idle marker.
	if st := stats["ses_real"]; st.Unread != 4 || st.Unknown != 0 || st.UnreadableShape != 0 || st.Malformed != 0 || st.Warns() || st.UsageRecords != 2 {
		t.Errorf("stats = %+v (%s)", st, st.Warning())
	}
}

// Shell and write calls in v2's tool shape. No real v2.5.0 sample has one
// yet (the sandbox agent had no such tool): name, id, state.input and the
// optional metadata.exit follow the real read part's layout.
func TestToolPartsBecomeCommandsAndFileWrites(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Messages[0].Parts = []octest.Part{
		{Ordinal: 0, Type: "tool", CallID: "call_1", Data: json.RawMessage(`{"type":"tool","id":"call_1","name":"bash","executed":true,"state":{"status":"completed","input":{"command":"go test ./..."},"content":[{"type":"text","text":"FAIL"}],"metadata":{"exit":1}}}`)},
		{Ordinal: 1, Type: "tool", CallID: "call_2", Data: json.RawMessage(`{"type":"tool","id":"call_2","name":"write","executed":true,"state":{"status":"completed","input":{"path":"notes.md","content":"x"},"content":[],"metadata":{}}}`)},
		{Ordinal: 2, Type: "tool", CallID: "call_3", Data: json.RawMessage(realRead)},
		{Ordinal: 3, Type: "tool", Data: json.RawMessage(`{"type":"tool","id":"call_4","name":"bash","executed":true,"state":{"status":"completed","input":{"command":"ls"},"content":[],"metadata":{}}}`)},
		{Ordinal: 4, Type: "text", Data: json.RawMessage(`{"type":"text","text":"done"}`)},
	}
	octest.BuildDB(t, dir, s)
	events, stats := readAll(t, dir)
	evs := events["ses_a"]
	c := ofType[agent.Command](evs)
	if len(c) != 2 || c[0].Text != "go test ./..." || c[0].Key != "ses_a/call_1" || c[0].Dir != "/work/repo" || c[0].Tool != "bash" ||
		c[1].Text != "ls" || c[1].Key != "ses_a/call_4" {
		t.Errorf("commands = %+v (the call id falls back to data.id)", c)
	}
	r := ofType[agent.CommandResult](evs)
	if len(r) != 1 || r[0].Key != "ses_a/call_1" || r[0].Exit != 1 || !r[0].Failed {
		t.Errorf("results = %+v, want one for the call with an exit status", r)
	}
	w := ofType[agent.FileWrite](evs)
	if len(w) != 1 || w[0].Path != "/work/repo/notes.md" || w[0].Tool != "write" || w[0].Session != "ses_a" {
		t.Errorf("file writes = %+v", w)
	}
	if st := stats["ses_a"]; st.Unread != 1 || st.Warns() {
		t.Errorf("stats = %+v, want the read call unread and no warning", st)
	}
}

// A part type the adapter has never seen is a format change worth a
// warning (Unknown); a known kind it does not read (reasoning, a read tool
// call) is only counted as unread.
func TestUnknownPartCountsUnread(t *testing.T) {
	dir := t.TempDir()
	s := quickMeadow()
	s.Messages[0].Parts = append(s.Messages[0].Parts,
		octest.Part{Ordinal: 1, Type: "reasoning", Data: json.RawMessage(`{"type":"reasoning","text":"hmm","native":{"reasoningField":"reasoning"}}`)},
		octest.Part{Ordinal: 2, Type: "mystery", Data: json.RawMessage(`{}`)})
	octest.BuildDB(t, dir, s)
	_, stats := readAll(t, dir)
	st := stats["ses_a"]
	if st.Unread != 1 || st.Unknown != 1 || !st.Warns() {
		t.Errorf("stats = %+v, want one unread, one unknown and a warning", st)
	}
}

// agentWritesDuringEveryCopy makes opencode "write" its database during
// every copy sqlsnap takes.
func agentWritesDuringEveryCopy(t *testing.T) {
	t.Helper()
	prev := sqlsnap.AfterCopy
	n := 0
	sqlsnap.AfterCopy = func(path string) {
		n++
		later := time.Now().Add(time.Duration(n) * time.Second)
		os.Chtimes(path, later, later)
	}
	t.Cleanup(func() { sqlsnap.AfterCopy = prev })
}

func TestBusyDBKeepsLastSources(t *testing.T) {
	dir := t.TempDir()
	octest.BuildDB(t, dir, quickMeadow())
	a := &Adapter{Home: dir}
	first, err := a.Sources()
	if err != nil || len(first) != 1 {
		t.Fatalf("first Sources = %d, %v", len(first), err)
	}
	// Change the file to force a fresh snapshot.
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(octest.Path(dir), later, later); err != nil {
		t.Fatal(err)
	}
	agentWritesDuringEveryCopy(t)
	second, err := a.Sources()
	if !errors.Is(err, agent.ErrRetry) {
		t.Fatalf("busy Sources err = %v, want ErrRetry", err)
	}
	if len(second) != 1 || second[0].Path != first[0].Path || !slices.Equal(second[0].Also, first[0].Also) {
		t.Fatalf("busy Sources = %+v, want the last good ones", second)
	}
	if _, _, err := second[0].Read(); !errors.Is(err, agent.ErrRetry) {
		t.Errorf("a busy source's Read = %v, want ErrRetry so nothing stale is stored", err)
	}
}

// A database that exists but cannot be read is an error, never an empty
// listing: an empty one would make ingest drop every session in it.
func TestUnreadableDBIsAnError(t *testing.T) {
	dir := t.TempDir()
	octest.BuildV1DB(t, dir)
	srcs, err := (&Adapter{Home: dir}).Sources()
	if err == nil || !errors.Is(err, ErrNoSchema) || errors.Is(err, agent.ErrRetry) {
		t.Errorf("Sources = %d, %v; want ErrNoSchema", len(srcs), err)
	}
	garbage := t.TempDir()
	os.WriteFile(octest.Path(garbage), []byte("not a database at all, just text"), 0o600)
	if srcs, err := (&Adapter{Home: garbage}).Sources(); err == nil {
		t.Errorf("Sources of a corrupt database = %d sources, no error", len(srcs))
	}
}

func TestNotInstalled(t *testing.T) {
	srcs, err := (&Adapter{Home: filepath.Join(t.TempDir(), "no-opencode")}).Sources()
	if srcs != nil || err != nil {
		t.Errorf("Sources = %v, %v; want nil, nil", srcs, err)
	}
	empty := t.TempDir() // the folder exists, the database not yet
	if srcs, err := (&Adapter{Home: empty}).Sources(); srcs != nil || err != nil {
		t.Errorf("Sources without a database = %v, %v; want nil, nil", srcs, err)
	}
}

// Through ingest: sessions list with their titles, the Hivemind run and
// the subagent stay out of Sessions, and all their usage counts.
func TestIngestListsSessionsAndCountsHiddenUsage(t *testing.T) {
	dir := t.TempDir()
	run := octest.Session{ID: "ses_run", Slug: "run", Directory: "/work/repo", Title: "Hivemind run", Archived: true, Created: t0, Updated: t0,
		Messages: []octest.Message{
			{ID: "msg_r1", Type: "user", Seq: 1, At: t0, Text: "review this"},
			{ID: "msg_r2", Type: "assistant", Seq: 2, At: t0, Model: "local-coder", Tokens: octest.Tokens{Input: 100}}}}
	child := octest.Session{ID: "ses_c", ParentID: "ses_a", Slug: "child", Directory: "/work/repo", Created: t0, Updated: t0,
		Messages: []octest.Message{{ID: "msg_c1", Type: "assistant", Seq: 1, At: t0, Model: "local-coder", Tokens: octest.Tokens{Input: 1000}}}}
	octest.BuildDB(t, dir, quickMeadow(), run, child)
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	rep := ingest.New(st, &Adapter{Home: dir}).Scan(context.Background())
	if rep.Agents[0].Err != "" || rep.Agents[0].Files != 3 {
		t.Fatalf("report = %+v", rep.Agents[0])
	}
	all, err := st.Sessions("opencode", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].ID != "ses_a" || all[0].Title != "hei" || all[0].Project != "/work/repo" {
		t.Errorf("sessions = %+v, want only ses_a", all)
	}
	usage, err := st.UsageSince(t0.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, u := range usage {
		total += u.Input
	}
	if total != 4966+100+1000 {
		t.Errorf("input counted = %d, want every session's", total)
	}
}

func TestProbeFindsTheInstallersBinary(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".opencode", "bin")
	os.MkdirAll(bin, 0o700)
	os.WriteFile(filepath.Join(bin, "opencode"), []byte("#!/bin/sh\necho 'opencode v2.5.0'\n"), 0o700)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("HOME", home)
	a := New()
	p := a.Probe(context.Background())
	if !p.Found || p.Binary != filepath.Join(bin, "opencode") || p.Version != "2.5.0" || p.DataDir != a.Home {
		t.Errorf("probe = %+v", p)
	}
	if err := os.Chmod(p.Binary, 0600); err != nil {
		t.Fatal(err)
	}
	if got := a.Probe(t.Context()); got.Binary != "" {
		t.Errorf("detected non-executable installer file: %+v", got)
	}
	if err := os.Chmod(p.Binary, 0700); err != nil {
		t.Fatal(err)
	}
	preferred := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(preferred, []byte("#!/bin/sh\necho 'opencode v2.6.0'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Dir(preferred))
	if got := a.Probe(t.Context()); got.Binary != preferred || got.Version != "2.6.0" {
		t.Errorf("PATH did not win: %+v", got)
	}
	if a.ID() != "opencode" || a.Name() != "opencode" {
		t.Errorf("id, name = %q, %q", a.ID(), a.Name())
	}
}

// Through ingest: a scan that collides with opencode's writes keeps every
// stored session, reports nothing, and the next quiet scan reads again.
func TestBusyScanKeepsSessionsAndIsNotReported(t *testing.T) {
	dir := t.TempDir()
	octest.BuildDB(t, dir, quickMeadow())
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := ingest.New(st, &Adapter{Home: dir})
	sc.Scan(context.Background())
	octest.WALOnly(t, dir, octest.Session{ID: "ses_b", Slug: "late", Directory: "/work/repo", Title: "Later", Created: t0.Add(time.Hour), Updated: t0.Add(time.Hour),
		Messages: []octest.Message{{ID: "msg_b1", Type: "user", Seq: 1, At: t0.Add(time.Hour), Text: "ny"}}})
	prev := sqlsnap.AfterCopy
	busy := true
	sqlsnap.AfterCopy = func(path string) {
		if busy {
			later := time.Now().Add(time.Hour)
			os.Chtimes(path, later, later)
		}
	}
	t.Cleanup(func() { sqlsnap.AfterCopy = prev })
	rep := sc.Scan(context.Background())
	if rep.Agents[0].Err != "" || rep.Removed != 0 {
		t.Errorf("busy scan = %+v, removed %d", rep.Agents[0], rep.Removed)
	}
	if all, _ := st.Sessions("opencode", 100); len(all) != 1 || all[0].ID != "ses_a" {
		t.Errorf("sessions after a busy scan = %+v, want ses_a kept", all)
	}
	busy = false
	sc.Scan(context.Background())
	if all, _ := st.Sessions("opencode", 100); len(all) != 2 {
		t.Errorf("sessions after a quiet scan = %+v, want ses_a and ses_b", all)
	}
}

func TestPrivateRunUsageSurvivesReindexWithoutTranscript(t *testing.T) {
	db, runs := t.TempDir(), t.TempDir()
	octest.BuildDB(t, db, quickMeadow())
	if err := RecordRunUsage(db, runs); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(runs, UsageFile))
	if err != nil || strings.Contains(string(b), "hallo") || strings.Contains(string(b), "hei") {
		t.Fatalf("unexpected usage file %s: %v", b, err)
	}
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := ingest.New(st, &Adapter{Home: t.TempDir(), Runs: runs})
	for range 2 {
		rep := sc.Scan(t.Context())
		if rep.Agents[0].Err != "" {
			t.Fatal(rep)
		}
		us, err := st.UsageSince(t0.Add(-time.Hour))
		if err != nil || len(us) != 1 || us[0].Input != 4966 {
			t.Fatalf("usage %+v: %v", us, err)
		}
		ss, err := st.Sessions("opencode", 10)
		if err != nil || len(ss) != 0 {
			t.Fatalf("sessions %+v: %v", ss, err)
		}
	}
}

func TestUserTitleMatchingRunStillShowsConversation(t *testing.T) {
	s := quickMeadow()
	s.Title = HivemindRunTitle
	dir := t.TempDir()
	octest.BuildDB(t, dir, s)
	all, _ := readAll(t, dir)
	evs := all[s.ID]
	if len(ofType[agent.Prompt](evs)) != 1 {
		t.Fatal("an interactive conversation was hidden by its title")
	}
}

// Listing and reading are separate phases of ingestion. If opencode writes
// between them, the old rows must not be cached with the new file stamp.
func TestOpencodeScanReusesUnchangedSnapshotAndRetriesStaleSource(t *testing.T) {
	dir := t.TempDir()
	octest.BuildDB(t, dir, quickMeadow())
	previous := sqlsnap.AfterCopy
	t.Cleanup(func() { sqlsnap.AfterCopy = previous })
	copies := 0
	sqlsnap.AfterCopy = func(string) { copies++ }
	a := &Adapter{Home: dir}
	first, err := a.Sources()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Sources(); err != nil {
		t.Fatal(err)
	}
	if copies != 1 {
		t.Errorf("unchanged database copied %d times", copies)
	}
	later := time.Now().Add(time.Second)
	if err = os.Chtimes(octest.Path(dir), later, later); err != nil {
		t.Fatal(err)
	}
	if _, _, err = first[0].Read(); !errors.Is(err, agent.ErrRetry) {
		t.Errorf("stale snapshot: %v, want retry", err)
	}
}

func TestDatabaseReplacementDuringCopyRetries(t *testing.T) {
	current, backup := replacementDBs(t)
	previous := sqlsnap.AfterCopy
	t.Cleanup(func() { sqlsnap.AfterCopy = previous })
	copies := 0
	sqlsnap.AfterCopy = func(path string) {
		copies++
		if copies == 1 {
			if err := os.Rename(backup, path); err != nil {
				t.Fatal(err)
			}
		}
	}
	db, err := Read(filepath.Dir(current))
	if err != nil {
		t.Fatal(err)
	}
	if copies != 2 || db.ByID["ses_b"] == nil || db.ByID["ses_a"] != nil {
		t.Errorf("after %d copies got sessions %v, want only the restored one", copies, db.ByID)
	}
}

func TestSessionSourceRetriesAfterWALReplacement(t *testing.T) {
	dir := t.TempDir()
	db := octest.BuildDB(t, dir, quickMeadow())
	wal := db + "-wal"
	// An empty log is valid. Swap in a different file with identical metadata.
	for _, path := range []string{wal, wal + ".new"} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, t0, t0); err != nil {
			t.Fatal(err)
		}
	}
	srcs, err := (&Adapter{Home: dir}).Sources()
	if err != nil || len(srcs) != 1 {
		t.Fatalf("listing: %d sources, %v", len(srcs), err)
	}
	if err := os.Rename(wal+".new", wal); err != nil {
		t.Fatal(err)
	}
	if _, _, err := srcs[0].Read(); !errors.Is(err, agent.ErrRetry) {
		t.Fatalf("source with replaced WAL: %v, want retry", err)
	}
}
