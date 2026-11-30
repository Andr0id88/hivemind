package tasks

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestArchiveRetainsDirtyConflictedWorktreeAndRestoresWithoutEvidence(t *testing.T) {
	r, s := repo(t), open(t)
	task, err := s.Start(r, "codex", "Retain old task", "")
	if err != nil {
		t.Fatal(err)
	}
	task, err = s.RecordWorkflow(task.ID, "guidance", "Keep this context")
	if err != nil {
		t.Fatal(err)
	}
	// A paused Git merge/conflicted file must not prevent metadata-only archival.
	gitdir := run(t, task.Worktree, "git", "rev-parse", "--absolute-git-dir")
	if err = os.WriteFile(filepath.Join(gitdir, "MERGE_HEAD"), []byte(task.BaseCommit+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	contents := map[string]string{"a.txt": "<<<<<<< ours\nimportant edits\n=======\nother edits\n>>>>>>> theirs\n", "untracked.txt": "valuable scratch work"}
	for name, body := range contents {
		if err = os.WriteFile(filepath.Join(task.Worktree, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.ReadFile(filepath.Join(gitdir, "index"))
	if err != nil {
		t.Fatal(err)
	}
	archived, err := s.SetArchived(task.ID, true, func(got Task) error {
		if got.ID != task.ID {
			t.Fatal("wrong task checked")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if archived.State != Archived || archived.ArchivedAt.IsZero() || !archived.Ended.IsZero() || archived.IntegrationSHA != "" || len(archived.Workflow) != 2 {
		t.Fatalf("invented/lost evidence: %+v", archived)
	}
	for name, body := range contents {
		got, readErr := os.ReadFile(filepath.Join(task.Worktree, name))
		if readErr != nil || string(got) != body {
			t.Fatalf("archive changed %s: %q %v", name, got, readErr)
		}
	}
	after, _ := os.ReadFile(filepath.Join(gitdir, "index"))
	if string(before) != string(after) {
		t.Fatal("archive changed Git index")
	}
	if _, err = os.Stat(filepath.Join(gitdir, "MERGE_HEAD")); err != nil {
		t.Fatal("archive changed paused Git operation", err)
	}
	if got := run(t, r, "git", "rev-parse", task.Branch); got != task.BaseCommit {
		t.Fatal("branch changed")
	}
	got, err := Open(s.dir).Get(task.ID)
	if err != nil || got.State != Archived {
		t.Fatalf("not durable: %+v %v", got, err)
	}
	restored, err := s.SetArchived(task.ID, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if restored.State != Active || !restored.ArchivedAt.IsZero() || !restored.Ended.IsZero() || len(restored.Workflow) != 3 {
		t.Fatalf("bad restore %+v", restored)
	}
	if restored.Workflow[0].Text != "Keep this context" {
		t.Fatal("history lost")
	}
}

func TestArchiveRefusesBusyUnknownAndChangedTasks(t *testing.T) {
	r, s := repo(t), open(t)
	task, err := s.Start(r, "codex", "Archive guard", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetArchived(task.ID, true, nil); err == nil {
		t.Fatal("missing idle check accepted")
	}
	if _, err = s.SetArchived(task.ID, true, func(Task) error { return errors.New("session still running") }); err == nil {
		t.Fatal("active task accepted")
	}
	lock, err := s.checkLock(task)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.SetArchived(task.ID, true, func(Task) error { return nil })
	unlockCheck(lock)
	if err == nil {
		t.Fatal("running check accepted")
	}
	_, err = s.SetArchived(task.ID, true, func(Task) error { return s.update(task.ID, func(next *Task) { next.Agent = "claude" }) })
	if err == nil {
		t.Fatal("concurrent task reassignment accepted")
	}
	got, _ := s.Get(task.ID)
	if got.State != Active || len(got.Workflow) != 0 {
		t.Fatalf("refused archive mutated record: %+v", got)
	}
	if err = s.update(task.ID, func(next *Task) { next.State = Merged }); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SetArchived(task.ID, true, func(Task) error { return nil }); err == nil {
		t.Fatal("archive overwrote merged outcome")
	}
}
