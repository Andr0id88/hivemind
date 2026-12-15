package services

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

func TestUnlinkedTerminalsKeepCodexScreensWithoutGuessingConversation(t *testing.T) {
	start := time.Now()
	procs := []live.Proc{
		{PID: 101, Agent: "codex", Cwd: "/fixture/repo", TTY: "/dev/pts/1", Start: start},
		{PID: 102, Agent: "codex", Cwd: "/fixture/repo", TTY: "/dev/pts/2", Start: start},
		{PID: 103, Agent: "claude", Cwd: "/fixture/repo", TTY: "/dev/pts/3", Start: start, Session: "known"},
		{PID: 104, Agent: "codex", Cwd: "/fixture/repo", Start: start}, // shared/headless process cannot name a screen
	}
	panes := map[string]live.Pane{}
	for i, tty := range []string{"/dev/pts/1", "/dev/pts/2", "/dev/pts/3"} {
		panes[tty] = live.Pane{ID: []string{"%1", "%2", "%3"}[i], Socket: "fixture"}
	}
	// Several roots in the same directory are deliberately ambiguous. Their
	// daemon process has no pane; that must not hide the physical Codex screens.
	mapped := live.Match(procs, panes, []live.Candidate{
		{Agent: "codex", ID: "one", Project: "/fixture/repo", Last: start},
		{Agent: "codex", ID: "two", Project: "/fixture/repo", Last: start},
	})
	mapped["codex/one"] = live.Live{PID: 104, Discovery: "codex-daemon"}
	got := unlinkedTerminals(procs, panes, mapped)
	if len(got) != 2 {
		t.Fatalf("want both Codex terminals, got %+v", got)
	}
	ids := map[string]bool{}
	for id, terminal := range got {
		if terminal.Agent != "codex" || terminal.Project != "/fixture/repo" || terminal.ID != id || terminal.Pane.ID == "%3" {
			t.Fatalf("wrong terminal: %+v", terminal)
		}
		ids[terminal.Pane.ID] = true
	}
	if !ids["%1"] || !ids["%2"] {
		t.Fatalf("missing physical terminals: %+v", got)
	}
	// A reused PID/pane is a different target, so a queued request cannot read it.
	procs[0].Start = start.Add(time.Second)
	replaced := unlinkedTerminals(procs, panes, mapped)
	for id, target := range got {
		if target.Pane.ID == "%1" {
			if _, exists := replaced[id]; exists {
				t.Fatal("reused process kept the old target")
			}
		}
	}
	// Nested processes on one TTY never produce duplicate terminal cards.
	procs = append(procs, live.Proc{PID: 105, Agent: "codex", Cwd: "/fixture/repo", TTY: "/dev/pts/2", Start: start.Add(time.Second)})
	if got := unlinkedTerminals(procs, panes, mapped); len(got) != 2 {
		t.Fatalf("duplicated a pane: %+v", got)
	}
}

func TestSharedCodexDoesNotMistakeLaunchThreadForCurrentScreen(t *testing.T) {
	start := time.Now()
	procs := []live.Proc{{PID: 1, Agent: "codex", Session: "old-resumed-thread", Cwd: "/fixture", TTY: "/dev/pts/1", Start: start}, {PID: 2, Agent: "claude", Session: "known", TTY: "/dev/pts/2", Start: start}}
	panes := map[string]live.Pane{"/dev/pts/1": {ID: "%1"}, "/dev/pts/2": {ID: "%2"}}
	got := matchLiveConversations(procs, panes, []live.Candidate{{Agent: "codex", ID: "only-persisted-thread", Project: "/fixture", Last: start}}, true)
	if len(got) != 1 || got["claude/known"].Pane == nil {
		t.Fatalf("incorrect conversation mapping: %+v", got)
	}
	if len(unlinkedTerminals(procs, panes, got)) != 1 {
		t.Fatal("lost physical Codex target")
	}
}

func TestUnlinkedTerminalProcessFixture(t *testing.T) {
	if os.Getenv("HIVEMIND_TERMINAL_CHILD") != "1" {
		t.Skip("isolated child only")
	}
	fmt.Println("independent Codex terminal fixture")
	for {
		time.Sleep(time.Second)
	}
}

func TestUnlinkedTerminalCaptureAndOpenInIsolatedTmux(t *testing.T) {
	if os.Getenv("HIVEMIND_THUMBNAIL_TEST") != "1" {
		t.Skip("requires isolated process namespace and home")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	root := t.TempDir()
	t.Setenv("TMUX_TMPDIR", root)
	ws := &workspace.Workspace{Socket: "unlinked-fixture", Session: "fixture"}
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-L", ws.Socket, "-f", "/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("isolated tmux: %v %s", err, out)
		}
		return string(out)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(root, "codex")
	if err := os.Symlink(exe, cli); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HIVEMIND_TERMINAL_CHILD", "1")
	run("new-session", "-d", "-s", ws.Session, "-x", "120", "-y", "40", cli, "-test.run=^TestUnlinkedTerminalProcessFixture$")
	t.Cleanup(func() { exec.Command("tmux", "-L", ws.Socket, "kill-server").Run() })
	panes := workspacePanes(ws)
	var procs []live.Proc
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, p := range live.Scan() {
			if _, inFixture := panes[p.TTY]; inFixture && p.Agent == "codex" && p.Cwd != "" {
				procs = append(procs, p)
			}
		}
		if len(procs) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(procs) != 1 {
		t.Fatalf("expected one isolated Codex process, got %d", len(procs))
	}
	s := &SessionsService{ws: ws, liveAt: time.Now(), liveMap: map[string]live.Live{}, unlinked: unlinkedTerminals(procs, panes, nil)}
	var id string
	for key := range s.unlinked {
		id = key
	}
	if id == "" {
		t.Fatal("unmatched Codex process was dropped")
	}
	run("new-window", "-t", ws.Session+":", "sleep 30")
	state := func() string {
		return run("list-panes", "-a", "-F", "#{pane_id}:#{pane_pid}:#{window_active}:#{pane_active}:#{pane_width}:#{pane_height}")
	}
	before := state()
	var shot TerminalSnapshot
	for time.Now().Before(deadline) {
		shot, err = s.UnlinkedTerminalSnapshot(id)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(shot.Text, "independent Codex terminal fixture") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(shot.Text, "independent Codex terminal fixture") || shot.Unavailable != "" {
		t.Fatalf("missing terminal output: %+v", shot)
	}
	// Searching transcripts can hold the index lock for longer than a refresh.
	s.mu.Lock()
	duringSearch, err := s.UnlinkedTerminalSnapshot(id)
	s.mu.Unlock()
	if err != nil || !strings.Contains(duringSearch.Text, "independent Codex terminal fixture") {
		t.Fatalf("search interrupted a verified preview: %+v %v", duringSearch, err)
	}
	if state() != before {
		t.Fatal("snapshot selected, resized or replaced a terminal")
	}
	if err := s.JumpUnlinkedTerminal(id); err != nil {
		t.Fatal(err)
	}
	if active := strings.TrimSpace(run("display-message", "-p", "-t", ws.Session, "#{pane_id}")); active != s.unlinked[id].Pane.ID {
		t.Fatalf("opened wrong pane: %s", active)
	}
	run("kill-pane", "-t", s.unlinked[id].Pane.ID)
	shot, err = s.UnlinkedTerminalSnapshot(id)
	if err == nil && shot.Unavailable == "" {
		t.Fatal("ended terminal remained readable")
	}
	if err := s.JumpUnlinkedTerminal(id); err == nil {
		t.Fatal("ended terminal remained selectable")
	}
}

func TestUnlinkedSnapshotRejectsUnverifiedTargets(t *testing.T) {
	for _, mode := range []string{"unknown", "stale", "read failed", "foreign socket", "reused process", "busy"} {
		t.Run(mode, func(t *testing.T) {
			s := &SessionsService{ws: &workspace.Workspace{Socket: "fixture"}, liveAt: time.Now(), liveMap: map[string]live.Live{}}
			s.unlinked = unlinkedTerminals([]live.Proc{{PID: 99999999, Agent: "codex", TTY: "/dev/pts/1", Start: time.Now()}}, map[string]live.Pane{"/dev/pts/1": {ID: "%1", Socket: "fixture"}}, nil)
			id := "unknown"
			for key, terminal := range s.unlinked {
				if mode != "unknown" {
					id = key
				}
				if mode == "foreign socket" {
					terminal.Pane.Socket = "foreign"
					s.unlinked[key] = terminal
				}
			}
			if mode == "stale" {
				s.liveAt = time.Now().Add(-time.Minute)
			}
			if mode == "read failed" {
				s.terminalError = errors.New("unreachable")
			}
			if mode == "busy" {
				s.liveMu.Lock()
				defer s.liveMu.Unlock()
			}
			got, err := s.UnlinkedTerminalSnapshot(id)
			if err != nil || got.Unavailable == "" || got.Text != "" || got.Busy != (mode == "busy") {
				t.Fatalf("unsafe preview: %+v %v", got, err)
			}
		})
	}
}
