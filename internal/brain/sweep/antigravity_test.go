package sweep

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
	"github.com/Andr0id88/hivemind/internal/store"
)

var agyT0 = time.Date(2026, 10, 7, 6, 0, 0, 0, time.UTC)

func agyPairs(n, from int) [][2]string {
	var out [][2]string
	for i := from; i < from+n; i++ {
		out = append(out, [2]string{"prompt number " + string(rune('a'+i)), "reply number " + string(rune('a'+i))})
	}
	return out
}

// An Antigravity conversation's digest is its prompts and replies, read
// through the adapter; its offset is the step after the last one read.
func TestBuildAntigravity(t *testing.T) {
	steps := agytest.Exchange("conv-1", "/work/repo", agyT0, agyPairs(2, 0)...)
	steps = append(steps, agytest.Step{Type: agytest.TypeReply, Payload: agytest.ToolCallStep("conv-1", agyT0.Add(3*time.Minute))},
		agytest.Step{Type: agytest.TypeResult, Payload: agytest.ToolResultStep("conv-1", agyT0.Add(3*time.Minute))})
	path := filepath.Join(t.TempDir(), "conv-1.db")
	agytest.WriteConversation(t, path, steps, nil)
	d, err := Build("gemini", path, 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	want := "USER: prompt number a\nASSISTANT: reply number a\nUSER: prompt number b\nASSISTANT: reply number b"
	if d.Text != want || d.End != 6 || d.Mine != 2 || d.Entries != 4 || !d.Day.Equal(agyT0) {
		t.Fatalf("digest = %+v", d)
	}
	if strings.Contains(d.Text, "thinking") {
		t.Errorf("thinking reached the digest: %q", d.Text)
	}
	// From an offset: only the steps after it.
	d, err = Build("gemini", path, 2, MaxDigest)
	if err != nil || d.Text != "USER: prompt number b\nASSISTANT: reply number b" || d.End != 6 {
		t.Fatalf("from 2: %+v %v", d, err)
	}
	// An offset past the end is a conversation that was replaced: read whole.
	d, err = Build("gemini", path, 50, MaxDigest)
	if err != nil || d.Mine != 2 {
		t.Fatalf("from 50: %+v %v", d, err)
	}
}

func TestBuildAntigravityErrors(t *testing.T) {
	if _, err := Build("gemini", filepath.Join(t.TempDir(), "missing.db"), 0, MaxDigest); err == nil {
		t.Error("a missing database built a digest")
	}
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	if _, err := Build("gemini", "/work/none.db", 0, MaxDigest); !errors.Is(err, agent.ErrRetry) {
		t.Errorf("busy: %v", err)
	}
}

// agySetup is setup with one finished Antigravity conversation of n
// exchanges instead of the Claude transcript.
func agySetup(t *testing.T, n int) (*Sweeper, *fakeRunner, string) {
	s, st, r := setup(t, oneCandidate)
	path := filepath.Join(t.TempDir(), "conversations", "conv-1.db")
	agytest.WriteConversation(t, path, agytest.Exchange("conv-1", "/work/repo", agyT0, agyPairs(n, 0)...), nil)
	st.files = map[string]string{"gemini/conv-1": path}
	st.ss = []store.SessionInfo{{Agent: "gemini", ID: "conv-1", Project: "/work/repo", Last: now.Add(-5 * time.Hour)}}
	return s, r, path
}

// A swept conversation is due again when agy adds steps, which land in its
// write-ahead log before the database file grows; the next sweep reads
// only the new steps.
func TestSweepAntigravityConversationAndItsNewSteps(t *testing.T) {
	s, r, path := agySetup(t, 4)
	if !tick(t, s) || r.calls != 1 || !strings.Contains(r.prompts[0], "USER: prompt number a") {
		t.Fatalf("first sweep: calls %d", r.calls)
	}
	st, _ := s.State.Read()
	if x := st.Sessions[Key("gemini", "conv-1")]; x == nil || x.Offset != 8 || x.Status == "failed" {
		t.Fatalf("after the sweep: %+v", x)
	}
	if tick(t, s) || r.calls != 1 {
		t.Fatal("an unchanged conversation was swept again")
	}
	// agy adds four exchanges; its database file keeps its size.
	before, _ := os.Stat(path)
	db := agytest.Open(t, path)
	agytest.Exec(t, db, "PRAGMA wal_autocheckpoint=0")
	for i, st := range agytest.Exchange("conv-1", "/work/repo", agyT0.Add(time.Hour), agyPairs(4, 10)...) {
		agytest.Exec(t, db, "INSERT INTO steps(idx,step_type,status,step_payload) VALUES(?,?,3,?)", 8+i, st.Type, st.Payload)
	}
	later := time.Now().Add(time.Minute)
	os.Chtimes(path+"-wal", later, later)
	if after, _ := os.Stat(path); after.Size() != before.Size() {
		t.Logf("database file grew too (%d -> %d)", before.Size(), after.Size())
	}
	if !tick(t, s) || r.calls != 2 {
		t.Fatalf("new steps were not swept: calls %d", r.calls)
	}
	if p := r.prompts[1]; strings.Contains(p, "USER: prompt number a") || !strings.Contains(p, "USER: prompt number k") {
		t.Errorf("second sweep did not start at the new steps:\n%s", p)
	}
	db.Close()
}

// agy writing the conversation is no failed sweep: it is tried again soon,
// with no backoff step used up and nothing run.
func TestSweepAntigravityBeingWrittenIsTriedAgainSoon(t *testing.T) {
	s, r, _ := agySetup(t, 4)
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	tick(t, s)
	st, _ := s.State.Read()
	x := st.Sessions[Key("gemini", "conv-1")]
	if r.calls != 0 || x == nil || x.Attempts != 0 || !strings.Contains(x.Reason, "try again") || !x.NextTry.Equal(now.Add(busyRetry)) {
		t.Fatalf("calls %d session %+v", r.calls, x)
	}
	readAgy = antigravity.ReadForView
	s.Now = func() time.Time { return now.Add(busyRetry) }
	if !tick(t, s) || r.calls != 1 {
		t.Fatalf("not tried again: calls %d", r.calls)
	}
}

// A read that failed partway is a failed sweep that records no progress:
// the steps it did not reach are read next time.
func TestSweepAntigravityReadFailedPartwayRecordsNoProgress(t *testing.T) {
	partial := func(string) (antigravity.Conversation, error) {
		var c antigravity.Conversation
		for i, p := range agyPairs(4, 0) {
			c.Turns = append(c.Turns, antigravity.Turn{Index: 2 * i, User: true, At: agyT0, Text: p[0]}, antigravity.Turn{Index: 2*i + 1, At: agyT0, Text: p[1]})
		}
		c.Steps, c.Next = 8, 8
		return c, errors.New("database disk image is malformed")
	}
	if _, err := buildAntigravityWith(partial); err == nil {
		t.Fatal("Build: a read that failed partway built a digest")
	}
	s, r, _ := agySetup(t, 4)
	readAgy = partial
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	tick(t, s)
	st, _ := s.State.Read()
	x := st.Sessions[Key("gemini", "conv-1")]
	if r.calls != 0 || x == nil || x.Status != "failed" || x.Offset != 0 || !strings.Contains(x.Reason, "malformed") {
		t.Fatalf("calls %d session %+v", r.calls, x)
	}
}

func buildAntigravityWith(read func(string) (antigravity.Conversation, error)) (Digest, error) {
	was := readAgy
	readAgy = read
	defer func() { readAgy = was }()
	return Build("gemini", "/work/none.db", 0, MaxDigest)
}
