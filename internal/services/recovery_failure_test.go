package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Andr0id88/hivemind/internal/recovery"
)

func TestRecoveryRejectsFailedTmuxReadsBeforeSavingOrLaunching(t *testing.T) {
	for _, tc := range []struct{ name, script string }{
		{"unreachable", "echo 'permission denied' >&2; exit 1"},
		{"unknown server", `case "$5" in
has-session) exit 0 ;;
list-panes) printf '%%1\t/dev/pts/42\t25\t/tmp\t0\twindow\t1\t1\tsh\t0\t\t\t0\t:\n'; exit 0 ;;
*) exit 1 ;;
esac`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := recoveryFixture(t)
			seed(t, s, recovery.Entry{ID: "known", Kind: "shell", Pane: "%1", Server: "previous-boot", Dir: t.TempDir()})
			rev := s.revision
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			path := os.Getenv("PATH")
			t.Setenv("PATH", bin)
			st := s.State()
			if st.Problem == "" || len(st.Items) != 1 || st.Items[0].Available {
				t.Errorf("offered launch on uncertain workspace: %+v", st)
			}
			if _, err := s.Resume([]string{"known"}, rev); err == nil || s.decided || s.revision != rev {
				t.Errorf("accepted recovery despite failed read: %v, decided %t, revision %s", err, s.decided, s.revision)
			}
			s.snap.Entries[0].Pending = false
			s.captureLocked()
			got, current, err := recovery.Read(s.path)
			if s.State().Problem == "" || err != nil || current != rev || len(got.Entries) != 1 || got.Entries[0].ID != "known" {
				t.Fatalf("failed capture altered saved workspace: %+v, %q, %v", got, s.State().Problem, err)
			}
			s.snap.Entries[0].Pending = true
			t.Setenv("PATH", path)
			capture(t, s)
			if s.revision != rev {
				t.Fatal("unchanged capture churned the revision after a retry")
			}
		})
	}
}

func TestRecoveryCaptureChecksSessionRead(t *testing.T) {
	s, _ := recoveryFixture(t)
	hub, dir := agyHub(t)
	s.hub = hub
	seed(t, s, recovery.Entry{ID: "known", Kind: "codex", Pane: "%1", Server: "previous-boot", Dir: dir, Conversation: "saved"})
	rev := s.revision
	s.snap.Entries[0].Pending = false
	if err := hub.Store.Close(); err != nil {
		t.Fatal(err)
	}
	s.captureLocked()
	if !strings.Contains(s.State().Problem, "closed") || s.revision != rev {
		t.Errorf("ignored failed session read: %q, snapshot %+v", s.State().Problem, s.snap)
	}
}

func TestRecoveryRestoredAgentKeepsIDWhileStartingAndAfterServerLoss(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	fakeAgentsAfter(t, t.TempDir(), "5", "codex")
	seed(t, s, recovery.Entry{ID: "known", Kind: "codex", Pane: "%9", Server: "previous-boot", Dir: dir, Conversation: "saved-id", AgentPID: 1234})
	if _, err := s.Resume([]string{"known"}, s.revision); err != nil {
		t.Fatal(err)
	}
	capture(t, s)
	if len(s.snap.Entries) != 1 || s.snap.Entries[0].Kind != "codex" || s.snap.Entries[0].Conversation != "saved-id" || s.snap.Entries[0].AgentPID == 1234 {
		t.Errorf("slow launch lost recovery metadata: %+v", s.snap.Entries)
	}
	if err := exec.Command("tmux", "-L", w.Socket, "kill-server").Run(); err != nil {
		t.Fatal(err)
	}
	// kill-server can return before tmux has finished shutting down.
	for deadline := time.Now().Add(3 * time.Second); ; {
		panes, _, err := w.RecoveryPanes()
		if err == nil && len(panes) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not exit: %v %v", panes, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	capture(t, s)
	st := s.State()
	if len(st.Items) != 1 || st.Items[0].Conversation != "saved-id" || !st.Items[0].Available {
		t.Fatalf("lost retry after server exit: %+v", st)
	}
}

func TestRecoveryFailedFreshKeepsStartupGate(t *testing.T) {
	s, _ := recoveryFixture(t)
	s.snap.UI.Project = t.TempDir()
	rev, err := recovery.Write(s.path, "", s.snap)
	if err != nil {
		t.Fatal(err)
	}
	s.revision = rev
	if err := os.Remove(s.path + ".lock"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(s.path+".lock", 0700); err != nil {
		t.Fatal(err)
	}
	if st, err := s.Fresh(rev); err == nil || st.Decided {
		t.Fatalf("capture enabled after failed Fresh: %+v %v", st, err)
	}
}

// Terminal shutdown closes PTYs as soon as stop returns. Both shutdown
// callbacks must wait for the capture worker and its final save.
func TestRecoveryConcurrentShutdownWaitsForWorker(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		s := &RecoveryService{cancel: cancel, done: make(chan struct{})}
		go s.ServiceShutdown()
		<-ctx.Done()
		returned := make(chan struct{})
		go func() {
			s.stop()
			close(returned)
		}()
		synctest.Wait()
		select {
		case <-returned:
			t.Error("terminal shutdown could close PTYs before the final capture")
		default:
		}
		close(s.done)
		<-returned
	})
}

func TestRecoveryStatusPollSkipsTmuxWithNoPendingItems(t *testing.T) {
	s, _ := recoveryFixture(t)
	s.decided = true
	s.snap.Entries = []recovery.Entry{{ID: "running", Kind: "shell"}}
	bin := t.TempDir()
	called := filepath.Join(bin, "called")
	if err := os.WriteFile(filepath.Join(bin, "tmux"), []byte("#!/bin/sh\n: >\"$POLL_MARKER\"\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("POLL_MARKER", called)
	t.Setenv("PATH", bin)
	state := s.State()
	if _, err := os.Stat(called); !os.IsNotExist(err) {
		t.Fatal("status poll launched tmux without an item to check")
	}
	if state.Problem != "" || len(state.Items) > 0 {
		t.Fatal(state)
	}
	s.captureErr = os.ErrPermission
	if s.State().Problem == "" {
		t.Fatal("capture failure was hidden")
	}
}

func TestRecoveryReleasesClosedTerminalMetadata(t *testing.T) {
	s, w := recoveryFixture(t)
	s.decided = true
	dir := t.TempDir()
	if err := w.Ensure(dir); err != nil {
		t.Fatal(err)
	}
	tab, err := s.t.Open(OpenRequest{Kind: "shell", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.t.Place(OpenRequest{Kind: "shell", Dir: dir}, "window"); err != nil {
		t.Fatal(err)
	}
	capture(t, s)
	panes, _, err := w.RecoveryPanes()
	if err != nil || len(panes) != 2 || len(s.t.metadata) != 2 {
		t.Fatalf("open panes %v metadata %v err %v", panes, s.t.metadata, err)
	}
	s.t.Close(tab.ID)
	capture(t, s)
	if _, ok := s.t.metadata[tab.ID]; ok {
		t.Error("retained closed tab metadata")
	}
	if len(s.t.metadata) == 0 {
		t.Fatal("lost metadata for a live pane")
	}
	if err := exec.Command("tmux", "-L", w.Socket, "kill-pane", "-t", panes[1].ID).Run(); err != nil {
		t.Fatal(err)
	}
	capture(t, s)
	if len(s.t.metadata) != 0 {
		t.Fatalf("retained closed terminal metadata: %+v", s.t.metadata)
	}
	if len(s.snap.Entries) != 1 || s.snap.Entries[0].Pane != panes[0].ID {
		t.Fatalf("remaining pane lost: %+v", s.snap.Entries)
	}
}
