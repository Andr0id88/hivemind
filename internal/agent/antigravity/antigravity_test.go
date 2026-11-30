package antigravity

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/store"
)

func scanInto(t *testing.T, a *Adapter) (*store.Store, ingest.Report) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, ingest.New(st, a).Scan(context.Background())
}

func sessions(t *testing.T, st *store.Store) map[string]store.SessionInfo {
	t.Helper()
	all, err := st.Sessions("gemini", 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.SessionInfo{}
	for _, s := range all {
		out[s.ID] = s
	}
	return out
}

func promptTexts(t *testing.T, st *store.Store, id string) []string {
	t.Helper()
	rows, err := st.SessionPrompts("gemini", id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range rows {
		out = append(out, r.Text)
	}
	return out
}

func TestConversationsListAsSessionsWithPromptsTitleAndProject(t *testing.T) {
	plan := fixConv{id: "conv-plan", preview: "Plan the change", workspace: "/work/other", lastUser: t0.Add(time.Hour), lastModified: t0.Add(time.Hour + time.Minute),
		steps: []fixStep{
			{14, userStep("conv-plan", "Plan the change", "/work/other", t0.Add(time.Hour))},
			{15, toolCallStep("conv-plan", t0.Add(time.Hour+time.Second))},
			{132, toolResultStep("conv-plan", t0.Add(time.Hour+2*time.Second))},
			{15, replyStep("conv-plan", "The plan is written.", t0.Add(time.Hour+3*time.Second))},
			{14, userStep("conv-plan", "Go ahead", "/work/other", t0.Add(time.Hour+time.Minute))},
		}}
	a := &Adapter{Home: buildHome(t, greeting("conv-hi"), plan)}
	st, rep := scanInto(t, a)
	if rep.Agents[0].Err != "" || rep.Agents[0].Skipped != 0 {
		t.Fatalf("scan: %+v", rep.Agents[0])
	}
	got := sessions(t, st)
	hi, ok := got["conv-hi"]
	if !ok {
		t.Fatalf("greeting not listed: %+v", got)
	}
	if hi.Title != "General Greeting" || hi.Project != "/work/repo" || hi.Prompts != 1 || !hi.First.Equal(t0.Truncate(time.Millisecond)) {
		t.Errorf("greeting = %+v", hi)
	}
	if p := promptTexts(t, st, "conv-plan"); !slices.Equal(p, []string{"Plan the change", "Go ahead"}) {
		t.Errorf("plan prompts = %v", p)
	}
	if got["conv-plan"].Title != "" || got["conv-plan"].Project != "/work/other" {
		t.Errorf("an untitled conversation = %+v", got["conv-plan"])
	}
	if f := st.SessionFile("gemini", "conv-plan"); f != filepath.Join(a.Home, "conversations", "conv-plan.db") {
		t.Errorf("session file = %q", f)
	}
	stats, _ := st.FormatStats()
	if stats["gemini"].Warns() {
		t.Errorf("a well-formed conversation warns: %s", stats["gemini"].Warning())
	}
}

func TestRepliesAreReadAndToolTurnsAreNot(t *testing.T) {
	c := greeting("conv-hi")
	c.steps = append(c.steps, fixStep{15, toolCallStep("conv-hi", t0.Add(time.Minute))})
	conv, err := ReadConversation(filepath.Join(buildHome(t, c), "conversations", "conv-hi.db"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Turn{{Index: 0, User: true, At: t0, Text: "Hi"}, {Index: 1, At: t0.Add(6 * time.Second), Text: "Hi! How can I help you today?"}}
	if !slices.Equal(conv.Turns, want) {
		t.Errorf("turns = %+v, want %+v", conv.Turns, want)
	}
	if conv.Model != "gemini-test-model" || conv.Unknown != 0 {
		t.Errorf("conversation = %+v", conv)
	}
}

// agy has more step types than the three read here, and real use with
// tools writes them: a well-formed step of another type is known but not
// read, shown in the diagnostics detail with no warning. A step of another
// type that is no protocol buffer still raises the warning.
func TestOtherStepTypesAreKnownButUnread(t *testing.T) {
	c := greeting("conv-hi")
	c.steps = append(c.steps, fixStep{999, concat(pbUint(1, 999), meta("conv-hi", t0))}, fixStep{998, concat(pbUint(1, 998), meta("conv-hi", t0))})
	a := &Adapter{Home: buildHome(t, c)}
	st, rep := scanInto(t, a)
	if rep.Agents[0].Err != "" {
		t.Fatalf("another step type is not an error: %+v", rep.Agents[0])
	}
	if p := promptTexts(t, st, "conv-hi"); !slices.Equal(p, []string{"Hi"}) {
		t.Errorf("prompts = %v", p)
	}
	stats, _ := st.FormatStats()
	if s := stats["gemini"]; s.Unknown != 0 || s.Unread != 2 || s.Warns() || s.Warning() != "" {
		t.Errorf("well-formed steps of other types: %+v %q", s, s.Warning())
	}
}

func TestUndecodableStepsOfOtherTypesStillWarn(t *testing.T) {
	c := greeting("conv-hi")
	c.steps = append(c.steps, fixStep{997, []byte{0xff, 0xff, 0xff}}, fixStep{999, concat(pbUint(1, 999), meta("conv-hi", t0))})
	st, rep := scanInto(t, &Adapter{Home: buildHome(t, c)})
	if rep.Agents[0].Err != "" {
		t.Fatalf("an undecodable step of another type is not an error: %+v", rep.Agents[0])
	}
	stats, _ := st.FormatStats()
	if s := stats["gemini"]; s.Unknown != 1 || s.Unread != 1 || !strings.Contains(s.Warning(), "1 unrecognized record") {
		t.Errorf("undecodable step: %+v %q", s, s.Warning())
	}
}

// A database that cannot be opened still lists its conversation from the
// summary, with the prompt history's text for its last prompt, and the scan
// names the file.
func TestUnreadableDatabaseListsFromItsSummaryAndNamesTheFile(t *testing.T) {
	c := greeting("conv-hi")
	home := buildHome(t, c)
	db := filepath.Join(home, "conversations", "conv-hi.db")
	if err := os.WriteFile(db, []byte("this is not a database, it is long enough to have a header......................................................"), 0o600); err != nil {
		t.Fatal(err)
	}
	hist := fmt.Sprintf(`{"display":"Hi there","timestamp":%d,"workspace":"/work/repo"}`+"\n"+`{"display":"elsewhere","timestamp":%d,"workspace":"/work/else"}`+"\n",
		t0.Add(-20*time.Millisecond).UnixMilli(), t0.UnixMilli())
	os.WriteFile(filepath.Join(home, "history.jsonl"), []byte(hist), 0o600)
	st, rep := scanInto(t, &Adapter{Home: home})
	if !strings.Contains(rep.Agents[0].Err, db) || rep.Agents[0].Skipped != 1 {
		t.Errorf("the scan does not name the unreadable database: %+v", rep.Agents[0])
	}
	s, ok := sessions(t, st)["conv-hi"]
	if !ok || s.Title != "General Greeting" || s.Project != "/work/repo" {
		t.Fatalf("not listed from its summary: %+v", sessions(t, st))
	}
	if p := promptTexts(t, st, "conv-hi"); !slices.Equal(p, []string{"Hi there"}) {
		t.Errorf("fallback prompt = %v, want the history line typed in that folder at that time", p)
	}
	stats, _ := st.FormatStats()
	if !stats["gemini"].Warns() {
		t.Error("no persistent format warning")
	}
}

func TestUndecodableStepIsCountedAndTheRestIsRead(t *testing.T) {
	c := greeting("conv-hi")
	c.steps = append(c.steps, fixStep{15, []byte{0xff, 0xff, 0xff}})
	a := &Adapter{Home: buildHome(t, c)}
	st, rep := scanInto(t, a)
	if !strings.Contains(rep.Agents[0].Err, "conv-hi.db") || !strings.Contains(rep.Agents[0].Err, "step 2") || rep.Agents[0].Skipped != 1 {
		t.Errorf("an undecodable step is not reported: %+v", rep.Agents[0])
	}
	if p := promptTexts(t, st, "conv-hi"); !slices.Equal(p, []string{"Hi"}) {
		t.Errorf("readable steps were dropped: %v", p)
	}
}

// A conversation in the summaries whose own database is gone (or not yet
// written) still lists, and is read again when the summaries change.
func TestSummaryWithoutDatabaseLists(t *testing.T) {
	c := greeting("conv-hi")
	c.noDB = true
	a := &Adapter{Home: buildHome(t, c)}
	srcs, err := a.Sources()
	if err != nil || len(srcs) != 1 {
		t.Fatalf("sources = %+v, %v", srcs, err)
	}
	if !slices.Contains(srcs[0].Also, filepath.Join(a.Home, "conversation_summaries.db")) {
		t.Errorf("a summary-only source is not reread when the summaries change: %+v", srcs[0].Also)
	}
	st, rep := scanInto(t, a)
	if !strings.Contains(rep.Agents[0].Err, "conv-hi.db") {
		t.Errorf("a missing database is not reported: %+v", rep.Agents[0])
	}
	if p := promptTexts(t, st, "conv-hi"); !slices.Equal(p, []string{"General Greeting"}) {
		t.Errorf("fallback prompt = %v, want the summary's preview", p)
	}
}

// A conversation database not in the summaries (written before its summary)
// is read on its own; the project comes from the step's workspace.
func TestDatabaseWithoutSummaryIsRead(t *testing.T) {
	home := buildHome(t, greeting("conv-hi"))
	sum := openFixture(t, filepath.Join(home, "conversation_summaries.db"))
	exec(t, sum, "DELETE FROM conversation_summaries")
	sum.Close()
	st, rep := scanInto(t, &Adapter{Home: home})
	if rep.Agents[0].Err != "" {
		t.Fatal(rep.Agents[0].Err)
	}
	if s := sessions(t, st)["conv-hi"]; s.Project != "/work/repo" || s.Prompts != 1 {
		t.Errorf("session = %+v", s)
	}
}

func fingerprint(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		info, _ := d.Info()
		out[p] = fmt.Sprintf("%x %d", sha256.Sum256(b), info.ModTime().UnixNano())
		return nil
	})
	return out
}

// agy keeps its databases open in WAL mode and may be writing. Reading sees
// what is still only in the write-ahead log, works while agy holds an
// exclusive lock, and changes none of agy's files.
func TestReadsTheWriteAheadLogWithoutTouchingAgysFiles(t *testing.T) {
	home := buildHome(t, greeting("conv-hi"))
	path := filepath.Join(home, "conversations", "conv-hi.db")
	w, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=wal_autocheckpoint(0)&_pragma=locking_mode(EXCLUSIVE)")
	if err != nil {
		t.Fatal(err)
	}
	w.SetMaxOpenConns(1)
	defer w.Close()
	exec(t, w, "INSERT INTO steps(idx,step_type,status,step_payload) VALUES(2,14,3,?)", userStep("conv-hi", "only in the log", "/work/repo", t0.Add(time.Minute)))
	if st, err := os.Stat(path + "-wal"); err != nil || st.Size() == 0 {
		t.Fatalf("the fixture has no write-ahead log: %v", err)
	}
	before := fingerprint(t, home)
	conv, err := ReadConversation(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(conv.Turns); n != 3 || conv.Turns[2].Text != "only in the log" {
		t.Errorf("turns = %+v", conv.Turns)
	}
	if after := fingerprint(t, home); !maps.Equal(before, after) {
		t.Errorf("reading changed agy's files:\nbefore %v\nafter  %v", before, after)
	}
	// agy can still write after the read.
	exec(t, w, "INSERT INTO steps(idx,step_type,status,step_payload) VALUES(3,15,3,?)", replyStep("conv-hi", "ok", t0.Add(2*time.Minute)))
}

func TestProbeAndFormatKind(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	a := &Adapter{Home: buildHome(t, greeting("conv-hi"))}
	p := a.Probe(context.Background())
	if !p.Found || p.Binary != "" || p.DataDir != a.Home {
		t.Errorf("probe = %+v", p)
	}
	if a.ID() != "gemini" || a.Name() != "Gemini" || a.FormatKind() != "antigravity-conversation" {
		t.Errorf("identity = %s %s %s", a.ID(), a.Name(), a.FormatKind())
	}
	var _ agent.FormatParser = a
	if (&Adapter{Home: filepath.Join(t.TempDir(), "none")}).Probe(context.Background()).Found {
		t.Error("found without a binary or a data directory")
	}
}

func TestNewHonoursTheRegistryHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := New().Home; got != filepath.Join(home, ".gemini", "antigravity-cli") {
		t.Errorf("home = %q", got)
	}
}

func TestSummariesAreRead(t *testing.T) {
	c := greeting("conv-hi")
	home := buildHome(t, c)
	got, err := ReadSummaries(filepath.Join(home, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	want := Summary{ID: "conv-hi", Title: "General Greeting", Preview: "General Greeting", Workspace: "/work/repo", Steps: 2,
		LastModified: c.lastModified, LastUserInput: c.lastUser, Status: "CASCADE_RUN_STATUS_IDLE"}
	if len(got) != 1 || got[0] != want {
		t.Errorf("summaries = %+v, want %+v", got, want)
	}
}

// agyWritesDuringEveryCopy makes every copy of the named database collide
// with a write, as when agy is busy in that conversation.
func agyWritesDuringEveryCopy(t *testing.T, name string) *int {
	t.Helper()
	n := 0
	afterCopy = func(path string) {
		if filepath.Base(path) != name {
			return
		}
		n++
		later := time.Now().Add(time.Duration(n) * time.Second)
		os.Chtimes(path, later, later)
	}
	t.Cleanup(func() { afterCopy = func(string) {} })
	return &n
}

// A conversation agy writes to through every copy attempt keeps what was
// stored, with no error and no warning, and is read again next scan.
func TestBusyConversationKeepsItsRowsAndIsNotAWarning(t *testing.T) {
	a := &Adapter{Home: buildHome(t, greeting("conv-hi"))}
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := ingest.New(st, a)
	sc.Scan(context.Background())
	db := filepath.Join(a.Home, "conversations", "conv-hi.db")
	os.WriteFile(db+"-wal", nil, 0o600) // agy wrote: the source changed
	copies := agyWritesDuringEveryCopy(t, "conv-hi.db")
	rep := sc.Scan(context.Background())
	if *copies != copyAttempts {
		t.Fatalf("copies = %d, want %d attempts", *copies, copyAttempts)
	}
	if rep.Agents[0].Err != "" || rep.Agents[0].Skipped != 0 {
		t.Errorf("a busy conversation is reported as unreadable: %+v", rep.Agents[0])
	}
	if p := promptTexts(t, st, "conv-hi"); !slices.Equal(p, []string{"Hi"}) {
		t.Errorf("a busy conversation's prompts became %v", p)
	}
	if stats, _ := st.FormatStats(); stats["gemini"].Warns() {
		t.Errorf("a busy conversation warns: %s", stats["gemini"].Warning())
	}
	if _, err := ReadConversation(db); !errors.Is(err, agent.ErrRetry) {
		t.Errorf("a busy copy is not a retry: %v", err)
	}
}

// The summaries are copied too; one agy keeps writing leaves every
// conversation as it was, titles and summary-only listings included.
func TestBusySummariesKeepTitlesAndSummaryOnlyConversations(t *testing.T) {
	only := greeting("conv-only")
	only.noDB = true
	a := &Adapter{Home: buildHome(t, greeting("conv-hi"), only)}
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	sc := ingest.New(st, a)
	sc.Scan(context.Background())
	os.WriteFile(filepath.Join(a.Home, "conversations", "conv-hi.db-wal"), nil, 0o600)
	agyWritesDuringEveryCopy(t, "conversation_summaries.db")
	rep := sc.Scan(context.Background())
	if rep.Agents[0].Err != "" {
		t.Errorf("busy summaries are reported: %+v", rep.Agents[0])
	}
	got := sessions(t, st)
	if got["conv-hi"].Title != "General Greeting" || got["conv-only"].Title != "General Greeting" {
		t.Errorf("busy summaries lost titles or listings: %+v", got)
	}
}
