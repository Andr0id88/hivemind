package tasks

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkpointFixture(t *testing.T) (*Store, Task) {
	t.Helper()
	s := open(t)
	task, e := s.Start(repo(t), "codex", "checkpoint", "")
	if e != nil {
		t.Fatal(e)
	}
	return s, task
}
func writeCP(t *testing.T, task Task, name, data string) {
	t.Helper()
	if e := os.WriteFile(filepath.Join(task.Worktree, name), []byte(data), 0644); e != nil {
		t.Fatal(e)
	}
}
func TestCheckpointRestoresIndexWorktreeAndUntrackedAfterRestart(t *testing.T) {
	s, task := checkpointFixture(t)
	writeCP(t, task, "a.txt", "staged\n")
	run(t, task.Worktree, "git", "add", "a.txt")
	writeCP(t, task, "a.txt", "unstaged\n")
	writeCP(t, task, "binary", string([]byte{0, 1, 255}))
	writeCP(t, task, ".gitignore", "secret\n")
	writeCP(t, task, "secret", "private")
	if e := os.Symlink("a.txt", filepath.Join(task.Worktree, "link")); e != nil {
		t.Fatal(e)
	}
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(cp.Excluded) != 2 {
		t.Fatalf("exclusions=%v", cp.Excluded)
	}
	writeCP(t, task, "a.txt", "later\n")
	run(t, task.Worktree, "git", "add", "a.txt")
	os.Remove(filepath.Join(task.Worktree, "binary"))
	writeCP(t, task, "new-unrelated", "keep")
	s = Open(s.dir)
	review, e := s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(review.Preserved) != 1 || review.Preserved[0] != "new-unrelated" {
		t.Fatalf("preserved=%v", review.Preserved)
	}
	result, e := s.RestoreCheckpoint(task.ID, cp.ID, review.Revision, func(string) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	if result.Backup == "" {
		t.Fatal("missing backup")
	}
	if b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); string(b) != "unstaged\n" {
		t.Fatalf("worktree=%q", b)
	}
	if got := run(t, task.Worktree, "git", "show", ":a.txt"); got != "staged" {
		t.Fatalf("index=%q", got)
	}
	if b, _ := os.ReadFile(filepath.Join(task.Worktree, "binary")); !bytes.Equal(b, []byte{0, 1, 255}) {
		t.Fatalf("binary=%v", b)
	}
	for name, want := range map[string]string{"secret": "private", "new-unrelated": "keep"} {
		b, _ := os.ReadFile(filepath.Join(task.Worktree, name))
		if string(b) != want {
			t.Fatalf("%s=%q", name, b)
		}
	}
	list, e := s.Checkpoints(task.ID)
	if e != nil || len(list) != 2 {
		t.Fatalf("list %v %v", list, e)
	}
	// A recovery checkpoint can itself be reviewed and restored.
	review, e = s.ReviewCheckpoint(task.ID, result.Backup)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreCheckpoint(task.ID, result.Backup, review.Revision, func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if got := run(t, task.Worktree, "git", "show", ":a.txt"); got != "later" {
		t.Fatalf("recovery index=%q", got)
	}
}
func TestCheckpointRejectsStaleHeadBusyAndSymlinkTargets(t *testing.T) {
	s, task := checkpointFixture(t)
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	view, e := s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "new")
	if _, e = s.RestoreCheckpoint(task.ID, cp.ID, view.Revision, func(string) error { return nil }); e == nil || !strings.Contains(e.Error(), "changed since review") {
		t.Fatalf("stale=%v", e)
	}
	lock, e := s.checkLock(task)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveCheckpoint(task.ID); e == nil {
		t.Error("check lock ignored")
	}
	unlockCheck(lock)
	view, _ = s.ReviewCheckpoint(task.ID, cp.ID)
	if _, e = s.RestoreCheckpoint(task.ID, cp.ID, view.Revision, func(string) error { return errors.New("agent running") }); e == nil {
		t.Error("agent guard ignored")
	}
	os.Remove(filepath.Join(task.Worktree, "a.txt"))
	os.Symlink("outside", filepath.Join(task.Worktree, "a.txt"))
	if _, e = s.ReviewCheckpoint(task.ID, cp.ID); e == nil {
		t.Error("symlink target accepted")
	}
	os.Remove(filepath.Join(task.Worktree, "a.txt"))
	writeCP(t, task, "a.txt", "new")
	run(t, task.Worktree, "git", "commit", "-qam", "later")
	if _, e = s.ReviewCheckpoint(task.ID, cp.ID); e == nil {
		t.Error("changed HEAD accepted")
	}
}
func TestCheckpointInterruptedRestoreRetainsRecoveryAndCannotDeleteIt(t *testing.T) {
	s, task := checkpointFixture(t)
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "valuable")
	review, e := s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	result, e := s.RestoreCheckpoint(task.ID, cp.ID, review.Revision, func(string) error {
		calls++
		if calls == 2 {
			return errors.New("writer started")
		}
		return nil
	})
	if e == nil || result.Backup == "" {
		t.Fatalf("result=%+v %v", result, e)
	}
	b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt"))
	if string(b) != "valuable" {
		t.Fatal("guard failure wrote files")
	}
	if e = s.DeleteCheckpoint(task.ID, result.Backup); e == nil {
		t.Fatal("deleted recovery for interrupted restore")
	}
	if _, e = Open(s.dir).ReviewCheckpoint(task.ID, result.Backup); e != nil {
		t.Fatal(e)
	}
}
func TestCheckpointCorruptionFailsClosed(t *testing.T) {
	s, task := checkpointFixture(t)
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.checkpointDir(task), cp.ID+".json")
	b, _ := os.ReadFile(path)
	b = bytes.Replace(b, []byte(`b25lCg==`), []byte(`dHdvCg==`), 1)
	os.WriteFile(path, b, 0600)
	if _, e = s.ReviewCheckpoint(task.ID, cp.ID); e == nil {
		t.Fatal("corrupt checkpoint accepted")
	}
}

func TestCheckpointPartialFilesystemFailureKeepsRecovery(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission denial requires non-root")
	}
	s, task := checkpointFixture(t)
	os.Mkdir(filepath.Join(task.Worktree, "z"), 0755)
	writeCP(t, task, "z/file", "saved")
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "valuable a")
	writeCP(t, task, "z/file", "valuable z")
	dir := filepath.Join(task.Worktree, "z")
	os.Chmod(dir, 0555)
	defer os.Chmod(dir, 0755)
	review, e := s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	result, e := s.RestoreCheckpoint(task.ID, cp.ID, review.Revision, func(string) error { return nil })
	if e == nil || result.Backup == "" {
		t.Fatalf("expected retained partial failure: %+v %v", result, e)
	}
	if b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); string(b) != "one\n" {
		t.Fatalf("first file not restored before failure: %q", b)
	}
	os.Chmod(dir, 0755)
	view, e := Open(s.dir).ReviewCheckpoint(task.ID, result.Backup)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreCheckpoint(task.ID, result.Backup, view.Revision, func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); string(b) != "valuable a" {
		t.Fatalf("recovery failed: %q", b)
	}
}
func TestCheckpointUnreadablePathFailsRatherThanExcluded(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission denial requires non-root")
	}
	s, task := checkpointFixture(t)
	os.Mkdir(filepath.Join(task.Worktree, "locked"), 0755)
	writeCP(t, task, "locked/file", "secret")
	run(t, task.Worktree, "git", "add", "locked/file")
	dir := filepath.Join(task.Worktree, "locked")
	os.Chmod(dir, 0000)
	defer os.Chmod(dir, 0755)
	if _, e := s.SaveCheckpoint(task.ID); e == nil {
		t.Fatal("unreadable path silently excluded")
	}
}
func TestCheckpointCrashLockFailsClosedUntilManuallyInspected(t *testing.T) {
	s, task := checkpointFixture(t)
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	state, e := captureCheckpoint(task)
	if e != nil {
		t.Fatal(e)
	}
	backup, e := s.saveCheckpoint(task, state, "recovery")
	if e != nil {
		t.Fatal(e)
	}
	durableCheckpointJSON(filepath.Join(s.checkpointDir(task), "restore-"+backup.ID+".journal"), map[string]any{"Checkpoint": cp.ID, "Backup": backup.ID, "Phase": "restoring"})
	lock := filepath.Join(state.GitDir, "index.lock")
	os.WriteFile(lock, []byte("simulated crashed index writer"), 0600)
	if _, e = Open(s.dir).ReviewCheckpoint(task.ID, backup.ID); e == nil || !strings.Contains(e.Error(), "index.lock") {
		t.Fatalf("crash lock not respected: %v", e)
	}
	if _, e = os.Stat(lock); e != nil {
		t.Fatal("automatically removed another process lock")
	}
	if e = s.DeleteCheckpoint(task.ID, backup.ID); e == nil {
		t.Fatal("crash recovery deleted")
	}
	// Stand in for the user's inspection of writers and manual lock removal.
	os.Remove(lock)
	if _, e = Open(s.dir).ReviewCheckpoint(task.ID, backup.ID); e != nil {
		t.Fatal(e)
	}
}
func TestCheckpointDirectoryReplacementIsRefused(t *testing.T) {
	s, task := checkpointFixture(t)
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	os.Remove(filepath.Join(task.Worktree, "a.txt"))
	os.Mkdir(filepath.Join(task.Worktree, "a.txt"), 0755)
	writeCP(t, task, "a.txt/valuable", "keep")
	if _, e = s.ReviewCheckpoint(task.ID, cp.ID); e == nil {
		t.Fatal("directory would be overwritten")
	}
	b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt/valuable"))
	if string(b) != "keep" {
		t.Fatal("unrelated nested content changed")
	}
}

func TestCheckpointBoundedRetentionReservesRecoverySlot(t *testing.T) {
	s, task := checkpointFixture(t)
	var first Checkpoint
	for i := 0; i < checkpointCount-1; i++ {
		cp, e := s.SaveCheckpoint(task.ID)
		if e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			first = cp
		}
	}
	if _, e := s.SaveCheckpoint(task.ID); e == nil {
		t.Fatal("manual snapshots consumed recovery slot")
	}
	writeCP(t, task, "a.txt", "restore me")
	view, e := s.ReviewCheckpoint(task.ID, first.ID)
	if e != nil {
		t.Fatal(e)
	}
	result, e := s.RestoreCheckpoint(task.ID, first.ID, view.Revision, func(string) error { return nil })
	if e != nil || result.Backup == "" {
		t.Fatalf("reserved recovery unavailable: %v", e)
	}
	if e = s.DeleteCheckpoint(task.ID, first.ID); e != nil {
		t.Fatal(e)
	}
}
func TestCheckpointRejectsOversizedCaptureBeforePublishing(t *testing.T) {
	s, task := checkpointFixture(t)
	f, e := os.Create(filepath.Join(task.Worktree, "oversized"))
	if e != nil {
		t.Fatal(e)
	}
	f.Truncate(checkpointBytes + 1)
	f.Close()
	if _, e = s.SaveCheckpoint(task.ID); e == nil {
		t.Fatal("oversized capture accepted")
	}
	rows, e := s.Checkpoints(task.ID)
	if e != nil || len(rows) != 0 {
		t.Fatalf("partial capture published: %v %v", rows, e)
	}
}

func TestCheckpointIndexCleanupNeverDeletesAnotherWritersLock(t *testing.T) {
	for _, commit := range []bool{true, false} {
		t.Run(map[bool]string{true: "after successful install", false: "after external replacement"}[commit], func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "index.lock")
			writer, e := newCheckpointIndexWriter(path)
			if e != nil {
				t.Fatal(e)
			}
			writer.Write([]byte("our index"))
			if commit {
				if e = writer.commit(filepath.Join(dir, "index")); e != nil {
					t.Fatal(e)
				}
			} else {
				if e = os.Rename(path, filepath.Join(dir, "replaced-lock")); e != nil {
					t.Fatal(e)
				}
			}
			if e = os.WriteFile(path, []byte("another Git writer"), 0600); e != nil {
				t.Fatal(e)
			}
			writer.cleanup()
			got, e := os.ReadFile(path)
			if e != nil || string(got) != "another Git writer" {
				t.Fatalf("foreign lock removed: %q %v", got, e)
			}
		})
	}
}

func TestCheckpointIgnoredBuildTreeDoesNotConsumeFileCapacity(t *testing.T) {
	s, task := checkpointFixture(t)
	writeCP(t, task, ".gitignore", "node_modules/\n")
	os.Mkdir(filepath.Join(task.Worktree, "node_modules"), 0755)
	for i := 0; i < checkpointFiles+1; i++ {
		writeCP(t, task, fmt.Sprintf("node_modules/%d.js", i), "ignored dependency")
	}
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	if cp.Files != 2 || len(cp.Excluded) != 1 || cp.Excluded[0] != "node_modules/ (ignored)" {
		t.Fatalf("ignored tree not aggregated: %+v", cp)
	}
}
func TestCheckpointLaterRestoreDoesNotUnprotectEarlierInterruptedBackup(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission denial requires non-root")
	}
	s, task := checkpointFixture(t)
	os.Mkdir(filepath.Join(task.Worktree, "z"), 0755)
	writeCP(t, task, "z/file", "saved")
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "valuable original")
	writeCP(t, task, "z/file", "valuable z")
	dir := filepath.Join(task.Worktree, "z")
	os.Chmod(dir, 0555)
	defer os.Chmod(dir, 0755)
	view, e := s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	first, e := s.RestoreCheckpoint(task.ID, cp.ID, view.Revision, func(string) error { return nil })
	if e == nil {
		t.Fatal("expected partial failure")
	}
	os.Chmod(dir, 0755)
	view, e = s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreCheckpoint(task.ID, cp.ID, view.Revision, func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if e = Open(s.dir).DeleteCheckpoint(task.ID, first.Backup); e == nil {
		t.Fatal("later restore removed protection of sole original recovery copy")
	}
	view, e = s.ReviewCheckpoint(task.ID, first.Backup)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreCheckpoint(task.ID, first.Backup, view.Revision, func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(filepath.Join(task.Worktree, "a.txt"))
	if string(b) != "valuable original" {
		t.Fatalf("original recovery lost: %q", b)
	}
	if e = s.DeleteCheckpoint(task.ID, first.Backup); e != nil {
		t.Fatalf("successfully recovered checkpoint still protected: %v", e)
	}
}

func TestCheckpointRejectsInvalidUTF8BeforePublishing(t *testing.T) {
	for _, ignored := range []bool{false, true} {
		t.Run(fmt.Sprintf("ignored=%v", ignored), func(t *testing.T) {
			s, task := checkpointFixture(t)
			if ignored {
				writeCP(t, task, ".gitignore", "b*\n")
			}
			name := string([]byte{'b', 0xff})
			writeCP(t, task, name, "preserve")
			if _, e := s.SaveCheckpoint(task.ID); e == nil {
				t.Fatal("non-UTF8 filename accepted")
			}
			list, e := s.Checkpoints(task.ID)
			if e != nil || len(list) != 0 {
				t.Fatalf("invalid path poisoned checkpoint list: %v %v", list, e)
			}
			b, e := os.ReadFile(filepath.Join(task.Worktree, name))
			if e != nil || string(b) != "preserve" {
				t.Fatal("rejected file altered")
			}
		})
	}
}

func TestCheckpointRetainsIndexedBlobAfterGarbageCollection(t *testing.T) {
	s, task := checkpointFixture(t)
	writeCP(t, task, "a.txt", "staged and never committed")
	run(t, task.Worktree, "git", "add", "a.txt")
	blob := run(t, task.Worktree, "git", "rev-parse", ":a.txt")
	cp, e := s.SaveCheckpoint(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	writeCP(t, task, "a.txt", "replacement")
	run(t, task.Worktree, "git", "add", "a.txt")
	run(t, task.Worktree, "git", "gc", "--prune=now")
	if _, e = checkGit(task.Worktree, "cat-file", "-e", blob); e == nil {
		t.Fatal("test did not prune original indexed blob")
	}
	view, e := s.ReviewCheckpoint(task.ID, cp.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RestoreCheckpoint(task.ID, cp.ID, view.Revision, func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	if got := run(t, task.Worktree, "git", "show", ":a.txt"); got != "staged and never committed" {
		t.Fatalf("indexed bytes lost after GC: %q", got)
	}
}

func TestCheckpointRestoreRequiresReviewOfSelectedSnapshot(t *testing.T) {
	s, task := checkpointFixture(t)
	first, err := s.SaveCheckpoint(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	writeCP(t, task, "a.txt", "other checkpoint")
	other, err := s.SaveCheckpoint(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	writeCP(t, task, "a.txt", "current")
	review, err := s.ReviewCheckpoint(task.ID, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	result, err := s.RestoreCheckpoint(task.ID, other.ID, review.Revision, func(string) error { return nil })
	if err == nil || result.Backup != "" {
		t.Errorf("accepted revision for a different checkpoint: %+v, %v", result, err)
	}
	if got, err := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); err != nil || string(got) != "current" {
		t.Errorf("file changed to %q, %v", got, err)
	}
}

func TestCheckpointReviewReportsIndexDiffFailure(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	saved := checkpointRecord{State: checkpointState{Index: []byte("saved"), IndexEntries: "saved"}}
	current := checkpointState{Index: []byte("current"), IndexEntries: "current"}
	if _, err := checkpointReview(saved, current); err == nil {
		t.Fatal("review silently omitted the changed index")
	}
}

func TestCheckpointKeepsOriginalIndexBlobsWithReplacementRefs(t *testing.T) {
	_, task := checkpointFixture(t)
	original := run(t, task.Worktree, "git", "rev-parse", ":a.txt")
	writeCP(t, task, "empty", "")
	writeCP(t, task, "copy", "one\n")
	writeCP(t, task, "binary", "\x00\xff\n")
	run(t, task.Worktree, "git", "add", "empty", "copy", "binary")
	other := run(t, task.Worktree, "git", "rev-parse", ":binary")
	empty := run(t, task.Worktree, "git", "rev-parse", ":empty")
	run(t, task.Worktree, "git", "replace", original, other)
	state, err := captureCheckpoint(task)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := state.Blobs[empty]; !ok || len(got) != 0 || len(state.Blobs) != 3 || string(state.Blobs[original]) != "one\n" || string(state.Blobs[other]) != "\x00\xff\n" {
		t.Fatalf("bytes cannot recreate the original index after GC: %q", state.Blobs)
	}
}

func TestCheckpointCaptureManyFiles(t *testing.T) {
	_, task := checkpointFixture(t)
	for i := range 250 {
		writeCP(t, task, fmt.Sprintf("file%d", i), fmt.Sprintf("content%d\n", i))
	}
	run(t, task.Worktree, "git", "add", ".")
	started := time.Now()
	state, err := captureCheckpoint(task)
	t.Logf("251 files: %v", time.Since(started))
	if err != nil || len(state.Blobs) != 251 || len(state.Files) != 251 {
		t.Fatalf("captured %d blobs and %d files: %v", len(state.Blobs), len(state.Files), err)
	}
}

func TestCheckpointMissingIndexBlobCannotBePublished(t *testing.T) {
	s, task := checkpointFixture(t)
	id := run(t, task.Worktree, "git", "rev-parse", ":a.txt")
	// A staged object that does not exist makes cat-file --batch print a
	// missing entry and exit successfully.
	run(t, task.Worktree, "git", "update-index", "--add", "--cacheinfo", "100644,"+strings.Repeat("1", len(id))+",missing")
	if _, err := s.SaveCheckpoint(task.ID); err == nil {
		t.Fatal("checkpoint accepted a missing index blob")
	}
	if list, err := s.Checkpoints(task.ID); err != nil || len(list) != 0 {
		t.Fatalf("published a partial checkpoint: %v, %v", list, err)
	}
}
