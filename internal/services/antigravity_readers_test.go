package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/pairs"
	"github.com/Andr0id88/hivemind/internal/takeover"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// agyIngest writes a synthetic agy home holding one conversation in dir,
// and scans it into the hub through the real adapter, as the app does: the
// stored file of its prompts is its conversation database.
func agyIngest(t *testing.T, hub *overview.Hub, conv, dir string, at time.Time, pairs ...[2]string) string {
	t.Helper()
	home := agytest.BuildHome(t, agytest.Conv{ID: conv, Title: "Parser fix", Workspace: dir, LastUser: at, LastModified: at.Add(time.Minute),
		Steps: agytest.Exchange(conv, dir, at, pairs...)})
	rep := ingest.New(hub.Store, &antigravity.Adapter{Home: home}).Scan(context.Background())
	if len(rep.Agents) != 1 || rep.Agents[0].Err != "" {
		t.Fatalf("ingest: %+v", rep)
	}
	db := filepath.Join(home, "conversations", conv+".db")
	if f := hub.Store.SessionFile("gemini", conv); f != db {
		t.Fatalf("session file = %q, want %q", f, db)
	}
	return db
}

func agyHub(t *testing.T) (*overview.Hub, string) {
	t.Helper()
	data := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: data, Cache: filepath.Join(data, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	proj := filepath.Join(data, "repo")
	os.Mkdir(proj, 0o755)
	return hub, proj
}

var agyAt = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

// A handoff from an Antigravity session: my prompts from the store, its
// last reply from its database, and a plain word that its changed files
// are not known.
func TestTakeoverFromAntigravity(t *testing.T) {
	hub, proj := agyHub(t)
	agyIngest(t, hub, "conv-1", proj, agyAt, [2]string{"fix the parser", "Looking."}, [2]string{"go on", "Both forms parse now; tests next."})
	s := NewTakeoverService(hub)
	d, err := s.Prepare("gemini", "conv-1", "claude")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Continuing a task from Gemini", "fix the parser", "go on", "Both forms parse now; tests next.", "cannot tell which files Gemini changed"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("handoff lacks %q:\n%s", want, d.Text)
		}
	}
	if d.Dir != proj || d.From != "gemini" {
		t.Errorf("draft = %+v", d)
	}
	if d2, err := s.PrepareDir("gemini", proj, "codex"); err != nil || d2.Session != "conv-1" {
		t.Errorf("by directory: %+v %v", d2, err)
	}
}

// agy writing the conversation is an error that says so, not a handoff
// without its last message.
func TestTakeoverFromAntigravityBeingWritten(t *testing.T) {
	hub, proj := agyHub(t)
	agyIngest(t, hub, "conv-1", proj, agyAt, [2]string{"fix the parser", "Looking."})
	readTakeover = func(string, string, string) (takeover.Summary, error) {
		return takeover.Summary{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readTakeover = takeover.Read })
	if _, err := NewTakeoverService(hub).Prepare("gemini", "conv-1", "claude"); !errors.Is(err, agent.ErrRetry) || !strings.Contains(err.Error(), "try again") {
		t.Fatalf("err = %v", err)
	}
}

// The timeline of an Antigravity session follows agy's new steps, which
// land in the database's write-ahead log while the file keeps its size.
func TestTimelineOfAntigravityFollowsTheWriteAheadLog(t *testing.T) {
	hub, proj := agyHub(t)
	db := agyIngest(t, hub, "conv-1", proj, agyAt, [2]string{"fix the parser", "Looking."})
	s := &SessionsService{hub: hub}
	st, err := s.Timeline("gemini", "conv-1")
	if err != nil || len(st.Rows) != 2 || st.Rows[0].Text != "fix the parser" {
		t.Fatalf("timeline = %+v %v", st, err)
	}
	w := agytest.Open(t, db)
	defer w.Close()
	agytest.Exec(t, w, "PRAGMA wal_autocheckpoint=0")
	agytest.Exec(t, w, "INSERT INTO steps(idx,step_type,status,step_payload) VALUES(2,14,3,?)", agytest.UserStep("conv-1", "and a test", proj, agyAt.Add(time.Hour)))
	later := time.Now().Add(time.Minute)
	os.Chtimes(db+"-wal", later, later)
	st, err = s.Timeline("gemini", "conv-1")
	if err != nil || len(st.Rows) != 3 || st.Rows[2].Text != "and a test" {
		t.Fatalf("after agy wrote: %+v %v", st, err)
	}
}

func TestExportOfAntigravity(t *testing.T) {
	hub, proj := agyHub(t)
	agyIngest(t, hub, "conv-1", proj, agyAt, [2]string{"fix the parser", "Looking."})
	p, err := (&SessionsService{hub: hub}).PreviewExport("gemini", "conv-1")
	if err != nil || !strings.Contains(p.Markdown, "fix the parser") || !strings.Contains(p.Markdown, "Looking.") || !strings.Contains(p.Markdown, "Parser fix") {
		t.Fatalf("export: %v\n%s", err, p.Markdown)
	}
}

// Antigravity as the source of a pair: the Agent menu opens a partner
// briefed from its session.
func TestPairFromAntigravity(t *testing.T) {
	f := pairEnv(t)
	agyIngest(t, f.s.hub, "conv-1", f.repo, time.Now().Add(-time.Hour), [2]string{"refactor the cache", "The cache is split in two now."})
	here := Here{Agent: "gemini", Session: "conv-1", Dir: f.repo, Pane: f.origin}
	for _, action := range []string{"opinion", "review", "pair"} {
		id, err := f.s.Open(action, here, "codex", "")
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		p, _ := f.s.book.ByPartner(id)
		if p.From != "gemini" || p.Session != "conv-1" || p.Brief == "" {
			t.Errorf("%s pair = %+v", action, p)
		}
	}
	// A terminal tab knows no session id: the newest in its folder.
	id, err := f.s.Open("opinion", Here{Agent: "gemini", Dir: f.repo, Pane: f.origin}, "claude", "")
	if p, _ := f.s.book.ByPartner(id); err != nil || p.Session != "conv-1" {
		t.Errorf("without a session id: %+v %v", p, err)
	}
	sum, err := f.s.takeover.summary("gemini", "conv-1", f.repo)
	if err != nil {
		t.Fatal(err)
	}
	brief, _ := sum.Brief(takeover.Opinion, "codex")
	if !strings.Contains(brief, "refactor the cache") || !strings.Contains(brief, "The cache is split in two now.") {
		t.Errorf("brief:\n%s", brief)
	}
}

// Antigravity as a partner: Hand back pastes its last reply.
func TestHandBackFromAnAntigravityPartner(t *testing.T) {
	f := pairEnv(t)
	pane, err := f.ws.RunID(workspace.Place{Where: workspace.Right, Target: f.origin, Command: "sleep 60"})
	if err != nil {
		t.Fatal(err)
	}
	f.s.book.Add(pairs.Pair{Action: "opinion", From: "claude", Session: "s1", Dir: f.repo, Origin: pairs.Place{Kind: "pane", ID: f.origin},
		Partner: "gemini", PartnerPane: pane, Started: time.Now().Add(-time.Minute), Server: f.ws.ServerID()})
	agyIngest(t, f.s.hub, "conv-2", f.repo, time.Now(), [2]string{"second opinion please", "Looks safe to me."})
	if _, err := f.s.HandBack(pane); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	exec.Command("tmux", "-L", f.ws.Socket, "send-keys", "-t", f.origin, "C-d").Run()
	time.Sleep(300 * time.Millisecond)
	if b, _ := os.ReadFile(filepath.Join(f.repo, ".handback")); string(b) != "Looks safe to me." {
		t.Errorf("the origin got %q", b)
	}
	// agy writing: said so, not "the partner has not answered yet".
	readTakeover = func(string, string, string) (takeover.Summary, error) {
		return takeover.Summary{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readTakeover = takeover.Read })
	if _, err := f.s.HandBack(pane); !errors.Is(err, agent.ErrRetry) {
		t.Errorf("busy partner: %v", err)
	}
}

// A Gemini conversation that cannot be read is an error that says so: not
// a handoff of my prompts alone, nor "the partner has not answered yet".
func TestUnreadableAntigravityConversationIsAnError(t *testing.T) {
	broken := errors.New("file is not a database")
	readTakeover = func(string, string, string) (takeover.Summary, error) { return takeover.Summary{}, broken }
	t.Cleanup(func() { readTakeover = takeover.Read })

	hub, proj := agyHub(t)
	agyIngest(t, hub, "conv-1", proj, agyAt, [2]string{"fix the parser", "Looking."})
	_, err := NewTakeoverService(hub).Prepare("gemini", "conv-1", "claude")
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "could not read the Gemini conversation") {
		t.Errorf("takeover: %v", err)
	}

	f := pairEnv(t)
	agyIngest(t, f.s.hub, "conv-2", f.repo, time.Now(), [2]string{"second opinion please", "Looks safe to me."})
	p := pairs.Pair{Action: "opinion", From: "claude", Session: "s1", Dir: f.repo, Partner: "gemini", Started: time.Now().Add(-time.Minute)}
	_, err = f.s.partnerAnswer(p)
	if !errors.Is(err, broken) || strings.Contains(err.Error(), "not answered") {
		t.Errorf("hand back: %v", err)
	}
}

// The timeline carries the note on the Gemini steps it leaves out.
func TestTimelineOfAntigravityNotesOmittedSteps(t *testing.T) {
	hub, proj := agyHub(t)
	home := agytest.BuildHome(t, agytest.Conv{ID: "conv-1", Title: "Parser fix", Workspace: proj, LastUser: agyAt, LastModified: agyAt.Add(time.Minute),
		Steps: append(agytest.Exchange("conv-1", proj, agyAt, [2]string{"fix the parser", "Looking."}),
			agytest.Step{Type: agytest.TypeReply, Payload: agytest.ToolCallStep("conv-1", agyAt.Add(time.Minute))})})
	if rep := ingest.New(hub.Store, &antigravity.Adapter{Home: home}).Scan(context.Background()); len(rep.Agents) != 1 || rep.Agents[0].Err != "" {
		t.Fatalf("ingest: %+v", rep)
	}
	st, err := (&SessionsService{hub: hub}).Timeline("gemini", "conv-1")
	if err != nil || len(st.Rows) != 2 || !strings.Contains(st.Note, "1 other step ") {
		t.Fatalf("timeline = %+v %v", st, err)
	}
}
