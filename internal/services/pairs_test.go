package services

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/pairs"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

type pairFixture struct {
	s      *PairService
	ws     *workspace.Workspace
	repo   string
	origin string // the original agent's pane: cat > repo/.handback
	t0     time.Time
}

// pairEnv: a store with claude session "s1" in repo (a git repository), a
// workspace on a throwaway socket whose one pane writes what it is given to
// repo/.handback, and the service. Agents start through a fake login shell
// that only sleeps: no agent runs in a test.
func pairEnv(t *testing.T) pairFixture {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux not installed")
	}
	data := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: data, Cache: filepath.Join(data, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	repo := filepath.Join(data, "repo")
	os.MkdirAll(repo, 0o755)
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	t0 := time.Now().Add(-time.Hour)
	if err := hub.Store.Apply("prompts-s1", storeState(), []agent.Event{
		agent.Prompt{Agent: "claude", Key: "p1", Session: "s1", Project: repo, At: t0, Text: "refactor the store"},
		agent.Prompt{Agent: "claude", Key: "p2", Session: "s1", Project: repo, At: t0.Add(time.Minute), Text: "is the cache safe?"},
	}); err != nil {
		t.Fatal(err)
	}
	ws := &workspace.Workspace{Socket: fmt.Sprintf("hivemind-test-%d-%d", os.Getpid(), time.Now().UnixNano()), Config: "/dev/null", Session: "hivemind"}
	t.Cleanup(func() { exec.Command("tmux", "-L", ws.Socket, "kill-server").Run() })
	if out, err := exec.Command("tmux", "-L", ws.Socket, "-f", "/dev/null", "new-session", "-d", "-s", "hivemind", "-c", repo,
		"cat > "+filepath.Join(repo, ".handback")).CombinedOutput(); err != nil {
		t.Fatalf("tmux: %v %s", err, out)
	}
	origin, _ := exec.Command("tmux", "-L", ws.Socket, "display-message", "-p", "-t", "=hivemind:", "#{pane_id}").Output()
	fake := filepath.Join(t.TempDir(), "sh")
	os.WriteFile(fake, []byte("#!/bin/sh\nexec sleep 60\n"), 0o755)
	terms := NewTerminalService(ws)
	terms.prompts = filepath.Join(data, "prompts")
	s := NewPairService(hub, ws, terms)
	s.shell = fake
	return pairFixture{s: s, ws: ws, repo: repo, origin: strings.TrimSpace(string(origin)), t0: t0}
}

func (f pairFixture) here() Here {
	return Here{Agent: "claude", Session: "s1", Dir: f.repo, Pane: f.origin}
}

func (f pairFixture) window(t *testing.T, pane string) int {
	t.Helper()
	panes, _ := f.ws.Panes()
	for _, p := range panes {
		if p.ID == pane {
			return p.Window
		}
	}
	t.Fatalf("no pane %s in %+v", pane, panes)
	return -1
}

func TestOpenSplitsBesideTheOriginAndRecordsThePair(t *testing.T) {
	f := pairEnv(t)
	id, err := f.s.Open("opinion", f.here(), "codex", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id, "%") || id == f.origin || f.window(t, id) != f.window(t, f.origin) {
		t.Errorf("partner pane %q is not beside the origin %q", id, f.origin)
	}
	if !f.s.IsPartner(id) || f.s.IsPartner(f.origin) {
		t.Error("IsPartner does not tell the partner from the origin")
	}
	p, _ := f.s.book.ByPartner(id)
	if p.From != "claude" || p.Session != "s1" || p.Origin != (pairs.Place{Kind: "pane", ID: f.origin}) || p.Partner != "codex" || p.Action != "opinion" {
		t.Errorf("pair = %+v", p)
	}
}

func TestOpenRefusesWithoutAnAgentOrAPrompt(t *testing.T) {
	f := pairEnv(t)
	if _, err := f.s.Open("opinion", Here{Dir: f.repo, Pane: f.origin}, "codex", ""); err == nil || err.Error() != "Focus a pane running an agent" {
		t.Errorf("no agent: %v", err)
	}
	none := Here{Agent: "claude", Session: "none", Dir: f.repo, Pane: f.origin}
	for _, a := range []string{"opinion", "review"} {
		if _, err := f.s.Open(a, none, "codex", ""); err == nil || err.Error() != "Nothing to look at yet: it has no prompt" {
			t.Errorf("%s with no prompt: %v", a, err)
		}
	}
	if id, err := f.s.Open("pair", none, "codex", ""); err != nil || id == "" {
		t.Errorf("pair with no prompt: %q %v", id, err)
	}
	if _, err := f.s.Council(none); err == nil || err.Error() != "Nothing to look at yet: it has no prompt" {
		t.Errorf("council with no prompt: %v", err)
	}
}

func TestReviewNeedsAGitRepository(t *testing.T) {
	f := pairEnv(t)
	plain := filepath.Join(t.TempDir(), "plain")
	os.MkdirAll(plain, 0o755)
	f.s.hub.Store.Apply("prompts-s2", storeState(), []agent.Event{
		agent.Prompt{Agent: "claude", Key: "q1", Session: "s2", Project: plain, At: f.t0, Text: "tidy up"},
	})
	if _, err := f.s.Open("review", Here{Agent: "claude", Session: "s2", Dir: plain, Pane: f.origin}, "codex", ""); err == nil || err.Error() != "Not a git repository" {
		t.Errorf("review outside a repository: %v", err)
	}
}

func TestALongBriefStillStarts(t *testing.T) {
	f := pairEnv(t)
	f.s.hub.Store.Apply("prompts-s3", storeState(), []agent.Event{
		agent.Prompt{Agent: "claude", Key: "r1", Session: "s3", Project: f.repo, At: f.t0, Text: strings.Repeat("long task ", 4<<10)},
	})
	id, err := f.s.Open("pair", Here{Agent: "claude", Session: "s3", Dir: f.repo, Pane: f.origin}, "codex", "")
	if err != nil || id == "" {
		t.Fatalf("a 40 KiB brief: %q %v", id, err)
	}
	files, _ := filepath.Glob(filepath.Join(f.s.terms.prompts, "prompt-*"))
	if len(files) == 0 {
		t.Error("the long brief did not go through a file")
	}
}

// partner: a pane beside the origin standing in for a partner agent, and a
// codex session in the repo since the pair started, whose transcript's last
// message is the fixture's.
func (f pairFixture) partner(t *testing.T, withAnswer bool) string {
	t.Helper()
	pane, err := f.ws.RunID(workspace.Place{Where: workspace.Right, Target: f.origin, Command: "sleep 60"})
	if err != nil {
		t.Fatal(err)
	}
	f.s.book.Add(pairs.Pair{Action: "opinion", From: "claude", Session: "s1", Dir: f.repo, Origin: pairs.Place{Kind: "pane", ID: f.origin},
		Partner: "codex", PartnerPane: pane, Started: time.Now().Add(-time.Minute), Server: f.ws.ServerID()})
	if withAnswer {
		fixture, _ := filepath.Abs("../takeover/testdata/codex.jsonl")
		f.s.hub.Store.Apply(fixture, storeState(), []agent.Event{
			agent.Prompt{Agent: "codex", Key: "c1p", Session: "c1", Project: f.repo, At: time.Now(), Text: "second opinion please"},
		})
	}
	return pane
}

func TestHandBackPastesThePartnersLastAnswerIntoTheOrigin(t *testing.T) {
	f := pairEnv(t)
	pane := f.partner(t, true)
	got, err := f.s.HandBack(pane)
	if err != nil {
		t.Fatal(err)
	}
	if got != (pairs.Place{Kind: "pane", ID: f.origin}) {
		t.Errorf("handed back to %+v", got)
	}
	time.Sleep(300 * time.Millisecond)
	exec.Command("tmux", "-L", f.ws.Socket, "send-keys", "-t", f.origin, "C-d").Run()
	time.Sleep(300 * time.Millisecond)
	b, _ := os.ReadFile(filepath.Join(f.repo, ".handback"))
	if string(b) != "The index is in; batching is next." {
		t.Errorf("the origin got %q (the answer, and no Enter)", b)
	}
}

func TestHandBackRefusals(t *testing.T) {
	f := pairEnv(t)
	if _, err := f.s.HandBack(f.origin); err == nil || err.Error() != "Not a partner pane" {
		t.Errorf("not a partner: %v", err)
	}
	silent := f.partner(t, false)
	if _, err := f.s.HandBack(silent); err == nil || err.Error() != "It has not answered yet" {
		t.Errorf("no answer yet: %v", err)
	}
	g := pairEnv(t)
	pane := g.partner(t, true)
	exec.Command("tmux", "-L", g.ws.Socket, "kill-pane", "-t", g.origin).Run()
	if _, err := g.s.HandBack(pane); err == nil || err.Error() != "The original pane is gone" {
		t.Errorf("origin gone: %v", err)
	}
}

func TestCouncilRunsHiveCouncilInAPaneBeside(t *testing.T) {
	f := pairEnv(t)
	f.s.hive = "/bin/echo"
	id, err := f.s.Council(f.here())
	if err != nil {
		t.Fatal(err)
	}
	if id == "" || id == f.origin || f.window(t, id) != f.window(t, f.origin) {
		t.Errorf("council pane %q not beside the origin", id)
	}
	qs, _ := filepath.Glob(filepath.Join(f.s.hub.Paths.Data, "handoffs", "council", "*.txt"))
	if len(qs) != 1 {
		t.Fatalf("question files: %v", qs)
	}
	if b, _ := os.ReadFile(qs[0]); !strings.Contains(string(b), "is the cache safe?") {
		t.Errorf("question = %q", b)
	}
}

func TestAPairFromAnotherTmuxServerIsNotAPartner(t *testing.T) {
	f := pairEnv(t)
	pane, err := f.ws.RunID(workspace.Place{Where: workspace.Right, Target: f.origin, Command: "sleep 60"})
	if err != nil {
		t.Fatal(err)
	}
	// Recorded before a reboot: the same pane id now belongs to something else.
	f.s.book.Add(pairs.Pair{Action: "opinion", From: "claude", Session: "s1", Dir: f.repo, Origin: pairs.Place{Kind: "pane", ID: f.origin},
		Partner: "codex", PartnerPane: pane, Started: time.Now().Add(-time.Hour), Server: "12345:1700000000"})
	if f.s.IsPartner(pane) {
		t.Error("a pair from another tmux server matched a new pane with its id")
	}
	if _, err := f.s.HandBack(pane); err == nil || err.Error() != "Not a partner pane" {
		t.Errorf("hand back from a stale pair: %v", err)
	}
}

func TestHandBackTakesTheCodexThatGotThisBriefNotTheNewestOne(t *testing.T) {
	brief := "# A second opinion\n\nClaude Code is working in this directory."
	testHandBackByBrief(t, brief, pairs.BriefHead(brief))
}

func TestHandBackRecognizesOldBriefSplitInsideRune(t *testing.T) {
	// The old 200-byte cut split this character and JSON replaced the partial bytes.
	brief := strings.Repeat("a", 198) + "🐝 and the actual task"
	testHandBackByBrief(t, brief, brief[:200])
}

func testHandBackByBrief(t *testing.T, brief, saved string) {
	t.Helper()
	f := pairEnv(t)
	pane, err := f.ws.RunID(workspace.Place{Where: workspace.Right, Target: f.origin, Command: "sleep 60"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.book.Add(pairs.Pair{Action: "opinion", From: "claude", Session: "s1", Dir: f.repo, Origin: pairs.Place{Kind: "pane", ID: f.origin},
		Partner: "codex", PartnerPane: pane, Started: time.Now().Add(-time.Minute), Server: f.ws.ServerID(), Brief: saved}); err != nil {
		t.Fatal(err)
	}
	ours, _ := filepath.Abs("../takeover/testdata/codex.jsonl")
	other, _ := filepath.Abs("../takeover/testdata/codex-shell.jsonl")
	f.s.hub.Store.Apply(ours, storeState(), []agent.Event{
		agent.Prompt{Agent: "codex", Key: "ours", Session: "c-ours", Project: f.repo, At: time.Now(), Text: brief},
	})
	// Another codex in the same repository speaks later.
	f.s.hub.Store.Apply(other, storeState(), []agent.Event{
		agent.Prompt{Agent: "codex", Key: "other", Session: "c-other", Project: f.repo, At: time.Now().Add(time.Second), Text: "fix the flaky test"},
	})
	if _, err := f.s.HandBack(pane); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	exec.Command("tmux", "-L", f.ws.Socket, "send-keys", "-t", f.origin, "C-d").Run()
	time.Sleep(300 * time.Millisecond)
	if b, _ := os.ReadFile(filepath.Join(f.repo, ".handback")); string(b) != "The index is in; batching is next." {
		t.Errorf("handed back %q, want the answer of the codex that got the brief", b)
	}
}

func TestBesideFollowsThePartnerSetting(t *testing.T) {
	pane := Here{Pane: "%3"}
	for opens, want := range map[string]string{"right": "right", "down": "down", "window": "window", "": "right"} {
		where, target := pane.beside(opens)
		wantTarget := "%3"
		if want == "window" {
			wantTarget = ""
		}
		if where != want || target != wantTarget {
			t.Errorf("beside(%q) = %q %q; want %q %q", opens, where, target, want, wantTarget)
		}
	}
	// A terminal tab is not a pane to split: a window, whatever the setting.
	if where, _ := (Here{Tab: "t1"}).beside("down"); where != "window" {
		t.Errorf("a tab opens its partner in %q; want a window", where)
	}
}
