package tasks

import (
	"os"
	"testing"
)

func TestDiscardReviewCannotBeReusedForAnotherTask(t *testing.T) {
	r, s := repo(t), open(t)
	a, err := s.Start(r, "codex", "First clean task", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Start(r, "codex", "Second clean task", "")
	if err != nil {
		t.Fatal(err)
	}
	lossA, err := s.Losses(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	lossB, err := s.Losses(b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Discard(b.ID, lossA.Fingerprint); err == nil {
		t.Fatal("another task's review authorized discard")
	}
	for _, task := range []Task{a, b} {
		if _, err := os.Stat(task.Worktree); err != nil {
			t.Fatalf("task %s worktree changed: %v", task.ID, err)
		}
	}
	if lossA.Fingerprint == lossB.Fingerprint {
		t.Fatal("identical clean contents must retain distinct task review identities")
	}
	if err := s.Discard(b.ID, lossB.Fingerprint); err != nil {
		t.Fatalf("own reviewed discard failed: %v", err)
	}
}
