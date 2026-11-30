package tasks

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type changingCheckWriter struct {
	change func()
	once   bool
}

func (w *changingCheckWriter) Write(p []byte) (int, error) {
	if !w.once {
		w.once = true
		w.change()
	}
	return len(p), nil
}
func TestFingerprintRejectsReplacedOrChangingFiles(t *testing.T) {
	for _, kind := range []string{"symlink", "fifo", "larger", "during-read", "replaced-during-read", "ancestor-outside"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			os.Mkdir(filepath.Join(dir, "sub"), 0700)
			name := "sub/file"
			path := filepath.Join(dir, name)
			os.WriteFile(path, bytes.Repeat([]byte{'a'}, 64<<10), 0600)
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			before, err := root.Lstat(name)
			if err != nil {
				t.Fatal(err)
			}
			var writer io.Writer = io.Discard
			switch kind {
			case "symlink":
				os.Remove(path)
				os.Symlink(filepath.Join(t.TempDir(), "private"), path)
			case "fifo":
				os.Remove(path)
				if err := syscall.Mkfifo(path, 0600); err != nil {
					t.Fatal(err)
				}
			case "larger":
				os.WriteFile(path, bytes.Repeat([]byte{'b'}, 65<<10), 0600)
			case "during-read":
				writer = &changingCheckWriter{change: func() { f, _ := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0); f.WriteString("grew"); f.Close() }}
			case "replaced-during-read":
				writer = &changingCheckWriter{change: func() { os.Rename(path, path+".old"); os.WriteFile(path, bytes.Repeat([]byte{'b'}, 64<<10), 0600) }}
			case "ancestor-outside":
				outside := t.TempDir()
				os.WriteFile(filepath.Join(outside, "file"), []byte("private fixture"), 0600)
				os.Rename(filepath.Join(dir, "sub"), filepath.Join(dir, "old"))
				os.Symlink(outside, filepath.Join(dir, "sub"))
			}
			done := make(chan error, 1)
			go func() { _, err := hashCheckFile(root, name, before, writer, before.Size()); done <- err }()
			select {
			case err := <-done:
				if err == nil {
					t.Fatal("changed file accepted")
				}
			case <-time.After(time.Second):
				t.Fatal("file read blocked")
			}
		})
	}
}
func TestFingerprintIgnoresInheritedGitRedirects(t *testing.T) {
	s, task := checkedTask(t)
	before, err := checkSnapshot(task)
	if err != nil {
		t.Fatal(err)
	}
	other := repo(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(other, "absent-index"))
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.fsmonitor")
	t.Setenv("GIT_CONFIG_VALUE_0", "false")
	after, err := checkSnapshot(task)
	if err != nil || before != after {
		t.Fatalf("redirect changed evidence: %+v %v", after, err)
	}
	_ = s
}
func TestCheckHistoryOrderingBoundsAndMalformedRecords(t *testing.T) {
	s, task := checkedTask(t)
	checkPass(t, s, task, "true")
	v, _ := s.Checks(task.ID, "true")
	future := *v.Latest
	future.Started = time.Now().Add(24 * time.Hour)
	if err := s.saveCheck(task, future); err != nil {
		t.Fatal(err)
	}
	r, err := s.RunCheck(context.Background(), task.ID, "false")
	if err != nil {
		t.Fatal(err)
	}
	v, err = s.Checks(task.ID, "true")
	if err != nil || v.Ready || v.Latest.ID != r.ID || v.Latest.Status != "failed" {
		t.Fatalf("older pass reused %+v %v", v, err)
	}
	// Saving retains a bounded history, while keeping the newest result.
	for i := 0; i < maxCheckHistory+3; i++ {
		id, err := s.nextCheckID(task, uint64(time.Now().UnixNano()))
		if err != nil {
			t.Fatal(err)
		}
		r.ID = id
		if err := s.saveCheck(task, r); err != nil {
			t.Fatal(err)
		}
	}
	v, err = s.Checks(task.ID, "true")
	if err != nil || len(v.History) != maxCheckHistory {
		t.Fatalf("history count %d %v", len(v.History), err)
	}
	file := filepath.Join(s.checkDir(task), v.Latest.ID+".json")
	os.WriteFile(file, []byte(strings.Repeat("x", maxCheckRecord+1)), 0600)
	if _, err := s.Checks(task.ID, "true"); err == nil {
		t.Fatal("oversized record read")
	}
}

func TestCheckCommandAndMutationsIgnoreCallerGitRedirects(t *testing.T) {
	s, task := checkedTask(t)
	other := repo(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(other, "other-index"))
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.worktree")
	t.Setenv("GIT_CONFIG_VALUE_0", other)
	t.Setenv("GIT_AUTHOR_NAME", "Fixture Author")
	t.Setenv("GIT_COMMITTER_NAME", "Fixture Committer")
	r, err := s.RunCheck(context.Background(), task.ID, "pwd; git rev-parse --show-toplevel; git symbolic-ref --short HEAD; printf '%s/%s' \"$GIT_AUTHOR_NAME\" \"$GIT_COMMITTER_NAME\"")
	if err != nil || r.Status != "passed" || strings.Count(r.Output, task.Worktree) != 2 || !strings.Contains(r.Output, task.Branch) || !strings.Contains(r.Output, "Fixture Author/Fixture Committer") {
		t.Fatalf("redirected command %+v %v", r, err)
	}
	if _, err := git(task.Worktree, "config", "fixture.location", "intended"); err != nil {
		t.Fatal(err)
	}
	if got, err := checkGit(task.Worktree, "config", "--get", "fixture.location"); err != nil || strings.TrimSpace(string(got)) != "intended" {
		t.Fatalf("mutation target %s %v", got, err)
	}
	if _, err := checkGit(other, "config", "--get", "fixture.location"); err == nil {
		t.Fatal("mutation escaped to other repository")
	}
}
