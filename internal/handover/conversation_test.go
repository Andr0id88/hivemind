package handover

import (
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// fakeSeams replaces the process and pane readers for one test.
func fakeSeams(t *testing.T, procs func() []live.Proc) {
	t.Helper()
	oldScan, oldPanes, oldEvery := scanProcs, listPanes, pollEvery
	t.Cleanup(func() { scanProcs, listPanes, pollEvery = oldScan, oldPanes, oldEvery })
	scanProcs = procs
	listPanes = func(*workspace.Workspace) ([]workspace.Pane, error) {
		return []workspace.Pane{{ID: "%7", TTY: "/dev/pts/7"}, {ID: "%8", TTY: "/dev/pts/8"}}, nil
	}
	pollEvery = 5 * time.Millisecond
}

var started = time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)

func partner(tty, session string) live.Proc {
	return live.Proc{PID: 70, Agent: "codex", Cwd: "/work/repo", TTY: tty, Start: started, Session: session}
}

func TestFindConversationUsesTheSessionThePartnerProcessReports(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "known-id")} })
	got, err := FindConversation(nil, "%7", "codex", "/work/repo", started.Add(-time.Minute), func() []live.Candidate { return nil }, time.Second)
	if err != nil || got != "known-id" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFindConversationMatchesTheSingleNewSessionInTheFolder(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "")} })
	candidates := func() []live.Candidate {
		return []live.Candidate{
			{Agent: "codex", ID: "older", Project: "/work/repo", Last: started.Add(-time.Hour)},
			{Agent: "codex", ID: "partner-id", Project: "/work/repo", Last: started.Add(time.Minute)},
		}
	}
	got, err := FindConversation(nil, "%7", "codex", "/work/repo", started.Add(-time.Minute), candidates, time.Second)
	if err != nil || got != "partner-id" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestFindConversationGivesUpWhenTwoSessionsCouldBeThePartner(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "")} })
	candidates := func() []live.Candidate {
		return []live.Candidate{
			{Agent: "codex", ID: "a", Project: "/work/repo", Last: started.Add(time.Minute)},
			{Agent: "codex", ID: "b", Project: "/work/repo", Last: started.Add(2 * time.Minute)},
		}
	}
	got, _ := FindConversation(nil, "%7", "codex", "/work/repo", started.Add(-time.Minute), candidates, 30*time.Millisecond)
	if got != "" {
		t.Fatalf("guessed %q from two possible sessions", got)
	}
}

func TestFindConversationWaitsForALateIndexedSession(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "")} })
	calls := 0
	candidates := func() []live.Candidate {
		calls++
		if calls < 3 {
			return nil
		}
		return []live.Candidate{{Agent: "codex", ID: "late", Project: "/work/repo", Last: started.Add(time.Minute)}}
	}
	got, err := FindConversation(nil, "%7", "codex", "/work/repo", started.Add(-time.Minute), candidates, time.Second)
	if err != nil || got != "late" {
		t.Fatalf("got %q, %v after %d reads", got, err, calls)
	}
}

func TestFindConversationIgnoresAnotherAgentOnThePane(t *testing.T) {
	fakeSeams(t, func() []live.Proc {
		p := partner("/dev/pts/7", "claude-id")
		p.Agent = "claude"
		return []live.Proc{p}
	})
	got, _ := FindConversation(nil, "%7", "codex", "/work/repo", started.Add(-time.Minute), func() []live.Candidate { return nil }, 30*time.Millisecond)
	if got != "" {
		t.Fatalf("took %q from a different agent", got)
	}
}

func TestPartnerOnPaneReportsThePaneCommandOnlyForTheExpectedAgent(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "")} })
	listPanes = func(*workspace.Workspace) ([]workspace.Pane, error) {
		return []workspace.Pane{{ID: "%7", TTY: "/dev/pts/7", Command: "node"}}, nil
	}
	if cmd, ok := PartnerOnPane(nil, "%7", "codex", started.Add(-time.Minute)); !ok || cmd != "node" {
		t.Fatalf("got %q %v; want the pane's own command for a codex process on it", cmd, ok)
	}
	if _, ok := PartnerOnPane(nil, "%7", "claude", started.Add(-time.Minute)); ok {
		t.Fatal("confirmed a partner of the wrong agent")
	}
	if _, ok := PartnerOnPane(nil, "%9", "codex", started.Add(-time.Minute)); ok {
		t.Fatal("confirmed a pane that does not exist")
	}
}

// tmux reuses pane numbers after a restart: a same-kind agent that was
// already running before this handover started is never its partner.
func TestFindConversationIgnoresAProcessOlderThanTheHandover(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "someone-else")} })
	got, _ := FindConversation(nil, "%7", "codex", "/work/repo", started.Add(time.Hour), func() []live.Candidate { return nil }, 30*time.Millisecond)
	if got != "" {
		t.Fatalf("took %q from a process that started before the handover", got)
	}
}

func TestPartnerOnPaneIgnoresAProcessOlderThanTheHandover(t *testing.T) {
	fakeSeams(t, func() []live.Proc { return []live.Proc{partner("/dev/pts/7", "")} })
	if _, ok := PartnerOnPane(nil, "%7", "codex", started.Add(time.Hour)); ok {
		t.Fatal("confirmed a process that started before the handover")
	}
	if _, ok := PartnerOnPane(nil, "%7", "codex", started.Add(-time.Minute)); !ok {
		t.Fatal("refused the partner that started after the handover")
	}
}
