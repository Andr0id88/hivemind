package tasks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func automaticFixture(t *testing.T) (*Store, Task, AutomaticCheckpointSession) {
	t.Helper()
	s, task := checkpointFixture(t)
	grant, e := s.PrepareAutomaticCheckpoint(task.ID, "session-one")
	if e != nil {
		t.Fatal(e)
	}
	return s, task, grant
}
func automaticCapture(s *Store, t Task, g AutomaticCheckpointSession, prompt string) (Checkpoint, error) {
	return s.CaptureAutomaticCheckpoint(t.ID, g.Token, g.SessionID, prompt, t.Worktree)
}
func TestAutomaticCheckpointCapturesBeforeTurnAndDeduplicatesAfterRestart(t *testing.T) {
	s, task, g := automaticFixture(t)
	writeCP(t, task, "a.txt", "staged before turn")
	run(t, task.Worktree, "git", "add", "a.txt")
	writeCP(t, task, "a.txt", "unstaged before turn")
	writeCP(t, task, "untracked", "before turn")
	before, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || before.Phase != "waiting" {
		t.Fatalf("waiting=%+v %v", before, e)
	}
	first, e := automaticCapture(s, task, g, "prompt-one")
	if e != nil {
		t.Fatal(e)
	}
	if first.Kind != "automatic" || first.SessionID != g.SessionID || first.PromptID != "prompt-one" {
		t.Fatalf("metadata=%+v", first)
	}
	s = Open(s.dir)
	duplicate, e := automaticCapture(s, task, g, "prompt-one")
	if e != nil || duplicate.ID != first.ID {
		t.Fatalf("dedup=%+v %v", duplicate, e)
	}
	rows, e := s.Checkpoints(task.ID)
	if e != nil || len(rows) != 1 {
		t.Fatalf("duplicate snapshot=%v %v", rows, e)
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || status.Phase != "captured" || status.CheckpointID != first.ID || status.CapturedAt.IsZero() {
		t.Fatalf("status=%+v %v", status, e)
	}
	// Actual restore proves capture retained the pre-turn staged and unstaged state.
	writeCP(t, task, "a.txt", "after turn")
	run(t, task.Worktree, "git", "add", "a.txt")
	writeCP(t, task, "untracked", "after turn")
	view, e := s.ReviewCheckpoint(task.ID, first.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreCheckpoint(task.ID, first.ID, view.Revision, func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if got := run(t, task.Worktree, "git", "show", ":a.txt"); got != "staged before turn" {
		t.Fatalf("staged=%q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); string(b) != "unstaged before turn" {
		t.Fatalf("unstaged=%q", b)
	}
}
func TestAutomaticCheckpointGrantBindsSessionTokenDirectoryAndTask(t *testing.T) {
	for _, which := range []string{"token", "session", "cwd", "task", "prompt", "missing-grant"} {
		t.Run(which, func(t *testing.T) {
			s, task, g := automaticFixture(t)
			id, token, session, prompt, cwd := task.ID, g.Token, g.SessionID, "prompt-one", task.Worktree
			switch which {
			case "token":
				token = strings.Repeat("0", 64)
			case "session":
				session = "other-session"
			case "cwd":
				cwd = task.Repo
			case "task":
				other, e := s.Start(task.Repo, "claude", "other task", "")
				if e != nil {
					t.Fatal(e)
				}
				id = other.ID
			case "prompt":
				prompt = "../unsafe"
			case "missing-grant":
				os.Remove(s.automaticCheckpointPath(task))
			}
			if _, e := s.CaptureAutomaticCheckpoint(id, token, session, prompt, cwd); e == nil {
				t.Fatalf("%s accepted", which)
			}
			rows, e := s.Checkpoints(task.ID)
			if e != nil || len(rows) != 0 {
				t.Fatalf("invalid callback captured %v %v", rows, e)
			}
		})
	}
}
func TestAutomaticCheckpointDoesNotReplaceOriginalWhenDuplicateStateChanged(t *testing.T) {
	s, task, g := automaticFixture(t)
	cp, e := automaticCapture(s, task, g, "prompt-one")
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "later writes")
	if _, e = automaticCapture(Open(s.dir), task, g, "prompt-one"); e == nil {
		t.Fatal("replayed prompt recaptured later state")
	}
	rows, _ := s.Checkpoints(task.ID)
	if len(rows) != 1 || rows[0].ID != cp.ID {
		t.Fatalf("original replaced: %v", rows)
	}
	record, e := s.loadCheckpoint(task, cp.ID)
	if e != nil || string(record.State.Files["a.txt"].Data) != "one\n" {
		t.Fatalf("original lost: %v", e)
	}
	status, _ := s.AutomaticCheckpointStatus(task.ID)
	if status.Phase != "error" {
		t.Fatalf("replay shown as coverage: %+v", status)
	}
}
func TestAutomaticCheckpointRejectsOldPromptEvenWhenStateMatches(t *testing.T) {
	s, task, g := automaticFixture(t)
	if _, e := automaticCapture(s, task, g, "prompt-one"); e != nil {
		t.Fatal(e)
	}
	if _, e := automaticCapture(s, task, g, "prompt-two"); e != nil {
		t.Fatal(e)
	}
	if _, e := automaticCapture(s, task, g, "prompt-one"); e == nil {
		t.Fatal("old prompt accepted after later turn")
	}
	rows, _ := s.Checkpoints(task.ID)
	if len(rows) != 2 {
		t.Fatalf("old callback captured again: %v", rows)
	}
}
func TestAutomaticCheckpointConcurrentCallbacksKeepOneSnapshot(t *testing.T) {
	s, task, g := automaticFixture(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	successes := make(chan Checkpoint, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			cp, e := automaticCapture(Open(s.dir), task, g, "same-prompt")
			if e == nil {
				successes <- cp
			}
		}()
	}
	close(start)
	wg.Wait()
	close(successes)
	id := ""
	count := 0
	for cp := range successes {
		count++
		if id != "" && cp.ID != id {
			t.Fatal("concurrent duplicates got distinct snapshots")
		}
		id = cp.ID
	}
	if count == 0 {
		t.Fatal("no callback acquired lock")
	}
	rows, e := s.Checkpoints(task.ID)
	if e != nil || len(rows) != 1 {
		t.Fatalf("concurrent capture=%v %v", rows, e)
	}
	again, e := automaticCapture(s, task, g, "same-prompt")
	if e != nil || again.ID != id {
		t.Fatalf("retry after busy=%+v %v", again, e)
	}
}
func TestAutomaticCheckpointIncompleteAndMissingReceiptsFailClosed(t *testing.T) {
	for _, which := range []string{"pending", "missing-entry", "missing-snapshot", "corrupt"} {
		t.Run(which, func(t *testing.T) {
			s, task, g := automaticFixture(t)
			cp, e := automaticCapture(s, task, g, "prompt-one")
			if e != nil {
				t.Fatal(e)
			}
			state, e := s.loadAutomaticCheckpointGrant(task)
			if e != nil {
				t.Fatal(e)
			}
			switch which {
			case "pending":
				state.Receipts["prompt-one"] = automaticCheckpointReceipt{Phase: "pending"}
				s.saveAutomaticCheckpointGrant(task, state)
			case "missing-entry":
				delete(state.Receipts, "prompt-one")
				s.saveAutomaticCheckpointGrant(task, state)
			case "missing-snapshot":
				os.Remove(filepath.Join(s.checkpointDir(task), cp.ID+".json"))
			case "corrupt":
				b, _ := os.ReadFile(s.automaticCheckpointPath(task))
				b = bytes.Replace(b, []byte("session-one"), []byte("session-two"), 1)
				os.WriteFile(s.automaticCheckpointPath(task), b, 0600)
			}
			if _, e = automaticCapture(Open(s.dir), task, g, "prompt-one"); e == nil {
				t.Fatalf("%s silently accepted", which)
			}
			status, _ := s.AutomaticCheckpointStatus(task.ID)
			if status.Phase != "error" {
				t.Fatalf("%s status=%+v", which, status)
			}
		})
	}
}
func TestAutomaticCheckpointReplacementAndRevocationKeepHistory(t *testing.T) {
	s, task, g := automaticFixture(t)
	cp, e := automaticCapture(s, task, g, "prompt-one")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.PrepareAutomaticCheckpoint(task.ID, g.SessionID); e == nil {
		t.Fatal("reused session ID discarded receipt history")
	}
	newGrant, e := s.PrepareAutomaticCheckpoint(task.ID, "session-two")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = automaticCapture(s, task, g, "prompt-two"); e == nil {
		t.Fatal("old session grant accepted")
	}
	if _, e = automaticCapture(s, task, newGrant, "prompt-one"); e != nil {
		t.Fatal(e)
	}
	if e = s.RevokeAutomaticCheckpoint(task.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = automaticCapture(s, task, newGrant, "prompt-two"); e == nil {
		t.Fatal("revoked session accepted")
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || status.Phase != "revoked" {
		t.Fatalf("revoked=%+v %v", status, e)
	}
	if _, e = s.loadCheckpoint(task, cp.ID); e != nil {
		t.Fatal("revocation deleted history", e)
	}
}
func TestAutomaticCheckpointReservesRecoverySlotAndRecordsCapacityError(t *testing.T) {
	s, task, g := automaticFixture(t)
	var first Checkpoint
	for i := 0; i < checkpointCount-1; i++ {
		cp, e := automaticCapture(s, task, g, fmt.Sprintf("prompt-%d", i))
		if e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			first = cp
		}
	}
	if _, e := automaticCapture(s, task, g, "overflow"); e == nil {
		t.Fatal("automatic capture consumed recovery slot")
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || status.Phase != "error" || status.CheckpointID == "" || status.CapturedAt.IsZero() || !strings.Contains(status.Error, "storage full") {
		t.Fatalf("capacity status=%+v %v", status, e)
	}
	writeCP(t, task, "a.txt", "recover this")
	view, e := s.ReviewCheckpoint(task.ID, first.ID)
	if e != nil {
		t.Fatal(e)
	}
	if result, e := s.RestoreCheckpoint(task.ID, first.ID, view.Revision, func(string) error { return nil }); e != nil || result.Backup == "" {
		t.Fatalf("recovery reservation lost: %+v %v", result, e)
	}
}
func TestAutomaticCheckpointSecretsStayOutOfPublicStatusAndSessionJSON(t *testing.T) {
	s, task, g := automaticFixture(t)
	if _, e := automaticCapture(s, task, g, "prompt-one"); e != nil {
		t.Fatal(e)
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range []any{status, g} {
		b, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		if bytes.Contains(b, []byte(g.Token)) {
			t.Fatal("token exposed in public JSON")
		}
	}
	b, e := os.ReadFile(s.automaticCheckpointPath(task))
	if e != nil {
		t.Fatal(e)
	}
	if bytes.Contains(b, []byte(g.Token)) {
		t.Fatal("raw grant token persisted")
	}
	st, e := os.Stat(s.automaticCheckpointPath(task))
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("grant mode=%v %v", st, e)
	}
}
func TestAutomaticCheckpointRefusesOperationLockAndTaskDrift(t *testing.T) {
	s, task, g := automaticFixture(t)
	lock, e := s.checkLock(task)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = automaticCapture(s, task, g, "prompt-one"); e == nil {
		t.Fatal("captured while checks owned task")
	}
	unlockCheck(lock)
	next := task
	next.Prompt = "rereviewed prompt"
	if _, e = s.UpdateLaunch(task.ID, LaunchRevision(task), next); e != nil {
		t.Fatal(e)
	}
	if _, e = automaticCapture(s, task, g, "prompt-one"); e == nil {
		t.Fatal("old grant survived launch reassignment")
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || status.Phase != "error" {
		t.Fatalf("drift status=%+v %v", status, e)
	}
}

func TestAutomaticCheckpointCapturesLaterCommitButRefusesBranchReplacement(t *testing.T) {
	s, task, g := automaticFixture(t)
	first, e := automaticCapture(s, task, g, "prompt-one")
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "committed turn")
	run(t, task.Worktree, "git", "commit", "-qam", "first turn")
	second, e := automaticCapture(s, task, g, "prompt-two")
	if e != nil {
		t.Fatal(e)
	}
	if first.Head == second.Head {
		t.Fatal("later turn did not retain new HEAD")
	}
	run(t, task.Worktree, "git", "checkout", "--detach", "-q")
	if _, e = automaticCapture(s, task, g, "prompt-three"); e == nil {
		t.Fatal("detached branch accepted")
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || status.Phase != "error" {
		t.Fatalf("moved branch status=%+v %v", status, e)
	}
}

func TestAutomaticCheckpointAcceptsPhysicalCwdForSymlinkedDataDirectory(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real-data")
	alias := filepath.Join(base, "linked-data")
	if e := os.Mkdir(real, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(real, alias); e != nil {
		t.Fatal(e)
	}
	s := Open(alias)
	task, e := s.Start(repo(t), "claude", "symlink fixture", "")
	if e != nil {
		t.Fatal(e)
	}
	g, e := s.PrepareAutomaticCheckpoint(task.ID, "fixture-session")
	if e != nil {
		t.Fatal(e)
	}
	physical, e := filepath.EvalSymlinks(task.Worktree)
	if e != nil {
		t.Fatal(e)
	}
	first, e := s.CaptureAutomaticCheckpoint(task.ID, g.Token, g.SessionID, "prompt-one", physical)
	if e != nil {
		t.Fatal(e)
	}
	same, e := s.CaptureAutomaticCheckpoint(task.ID, g.Token, g.SessionID, "prompt-one", task.Worktree)
	if e != nil || same.ID != first.ID {
		t.Fatalf("logical alias duplicate=%+v %v", same, e)
	}
	sub := filepath.Join(physical, "child")
	os.Mkdir(sub, 0700)
	if _, e = s.CaptureAutomaticCheckpoint(task.ID, g.Token, g.SessionID, "prompt-two", sub); e == nil {
		t.Fatal("subdirectory accepted as exact worktree")
	}
}
func TestAutomaticCheckpointRejectsRetargetedWorktreeAlias(t *testing.T) {
	s, task := checkpointFixture(t)
	original := filepath.Join(t.TempDir(), "original")
	if e := os.Rename(task.Worktree, original); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(original, task.Worktree); e != nil {
		t.Fatal(e)
	}
	g, e := s.PrepareAutomaticCheckpoint(task.ID, "fixture-session")
	if e != nil {
		t.Fatal(e)
	}
	cp, e := s.CaptureAutomaticCheckpoint(task.ID, g.Token, g.SessionID, "prompt-one", original)
	if e != nil {
		t.Fatal(e)
	}
	replacement := t.TempDir()
	for _, name := range []string{".git", "a.txt"} {
		b, e := os.ReadFile(filepath.Join(original, name))
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(replacement, name), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e = os.Remove(task.Worktree); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(replacement, task.Worktree); e != nil {
		t.Fatal(e)
	}
	for _, cwd := range []string{original, replacement, task.Worktree} {
		if _, e = s.CaptureAutomaticCheckpoint(task.ID, g.Token, g.SessionID, "prompt-two", cwd); e == nil {
			t.Fatalf("retargeted worktree accepted through %s", cwd)
		}
	}
	rows, e := s.Checkpoints(task.ID)
	if e != nil || len(rows) != 1 || rows[0].ID != cp.ID {
		t.Fatalf("retargeted capture wrote snapshots: %v %v", rows, e)
	}
	status, e := s.AutomaticCheckpointStatus(task.ID)
	if e != nil || status.Phase != "error" || !strings.Contains(status.Error, "retargeted") {
		t.Fatalf("retargeted status=%+v %v", status, e)
	}
}
