package tasks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestDiscardDetectsNewlyExclusiveCommits(t *testing.T) {
	s, task := checkedTask(t)
	commitIn(t, task.Worktree, "feature.go", "feature")
	run(t, task.Repo, "git", "merge", "--ff-only", task.Branch)
	loss, err := s.Losses(task.ID)
	if err != nil || len(loss.Commits) != 0 {
		t.Fatalf("review of integrated task = %+v, %v", loss, err)
	}
	// The base no longer contains the task commit. The task tip did not move.
	run(t, task.Repo, "git", "switch", "--detach", task.BaseCommit)
	run(t, task.Repo, "git", "branch", "-f", task.Base, task.BaseCommit)
	refuseStaleDiscard(t, s, task, loss)
}

func TestDiscardDetectsChangedIndexWithIdenticalWorktree(t *testing.T) {
	s, task := checkedTask(t)
	stage := func(content string) {
		writeCP(t, task, "a.txt", content)
		run(t, task.Worktree, "git", "add", "a.txt")
		writeCP(t, task, "a.txt", "working copy\n")
	}
	stage("original staged change\n")
	loss, err := s.Losses(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	stage("new staged change\n")
	refuseStaleDiscard(t, s, task, loss)
}

func TestDiscardDetectsEditsToIgnoredPathsWithSpaces(t *testing.T) {
	s, task := checkedTask(t)
	writeCP(t, task, ".gitignore", "*.local\n")
	writeCP(t, task, "my notes.local", "original")
	loss, err := s.Losses(task.ID)
	if err != nil || len(loss.Ignored) != 1 {
		t.Fatalf("review = %+v, %v", loss, err)
	}
	writeCP(t, task, "my notes.local", "longer unpublished notes")
	refuseStaleDiscard(t, s, task, loss)
}

func refuseStaleDiscard(t *testing.T, s *Store, task Task, loss Loss) {
	t.Helper()
	if err := s.Discard(task.ID, loss.Fingerprint); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("stale review discarded task or returned unrelated error: %v", err)
	}
	if _, err := os.Stat(task.Worktree); err != nil {
		t.Fatal(err)
	}
}

func TestTaskReviewIncludesUntrackedFilesHiddenByGitSettings(t *testing.T) {
	s, task := checkedTask(t)
	run(t, task.Repo, "git", "config", "status.showUntrackedFiles", "no")
	writeCP(t, task, "draft.md", "notes")
	diff, err := s.Diff(task.ID)
	if err != nil || !diff.Dirty || !slices.Contains(diff.Untracked, "draft.md") {
		t.Errorf("diff = %+v, %v", diff, err)
	}
	loss, err := s.Losses(task.ID)
	if err != nil || !slices.Contains(loss.Uncommitted, "draft.md") {
		t.Errorf("review = %+v, %v", loss, err)
	}
	prepareMergeCheck(t, s, task)
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("merge while dirty: %v", err)
	}
	if _, err := os.Stat(filepath.Join(task.Worktree, "draft.md")); err != nil {
		t.Fatal(err)
	}
}

func TestDiscardReviewRejectsUnreadableWorktree(t *testing.T) {
	s, task := checkedTask(t)
	// A non-directory path component fails with ENOTDIR even as root.
	if err := s.update(task.ID, func(x *Task) {
		x.Worktree = filepath.Join(task.Worktree, "a.txt", "missing")
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Losses(task.ID); err == nil {
		t.Fatal("worktree lookup failure reported as an empty review")
	}
}

func TestDiscardReviewsRenameAndConflictAsLiteralPaths(t *testing.T) {
	s, task := checkedTask(t)
	other := "two words.txt"
	commitIn(t, task.Worktree, other, "original")
	// A staged rename has two NUL-separated paths. A conflicted path has
	// three index entries. Both must survive the review with their bytes.
	commitIn(t, task.Worktree, "a.txt", "task edit")
	commitIn(t, task.Repo, "a.txt", "base edit")
	if _, err := git(task.Worktree, "merge", task.Base); err == nil {
		t.Fatal("expected a merge conflict")
	}
	run(t, task.Worktree, "git", "mv", other, "new name.txt")
	writeCP(t, task, "new name.txt", "first edit")
	loss, err := s.Losses(task.ID)
	if err != nil || !slices.Contains(loss.Uncommitted, "a.txt") || !slices.Contains(loss.Uncommitted, `"two words.txt" -> "new name.txt"`) {
		t.Fatalf("renamed or conflicted path missing: %+v, %v", loss, err)
	}
	writeCP(t, task, "new name.txt", "later edit")
	refuseStaleDiscard(t, s, task, loss)
}

func TestDiscardReviewCoversNestedRepository(t *testing.T) {
	s, task := checkedTask(t)
	nested := filepath.Join(task.Worktree, "nested")
	run(t, task.Worktree, "git", "init", "-q", nested)
	file := filepath.Join(nested, "draft.txt")
	if err := os.WriteFile(file, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	review, err := s.Losses(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("later"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.Discard(task.ID, review.Fingerprint); err == nil {
		t.Error("stale discard removed the nested repository")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "later" {
		t.Fatalf("nested draft lost: %q, %v", got, err)
	}
}
