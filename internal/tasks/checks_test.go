package tasks

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func checkedTask(t *testing.T) (*Store, Task) {
	t.Helper()
	r, s := repo(t), open(t)
	task, err := s.Start(r, "codex", "Check fixture", "")
	if err != nil {
		t.Fatal(err)
	}
	return s, task
}
func checkPass(t *testing.T, s *Store, task Task, command string) {
	t.Helper()
	r, err := s.RunCheck(context.Background(), task.ID, command)
	if err != nil || r.Status != "passed" {
		t.Fatalf("run = %+v, %v", r, err)
	}
}
func TestChecksBindCommandCodeIndexUntrackedBaseAndPersist(t *testing.T) {
	s, task := checkedTask(t)
	command := "printf fixture-output"
	if err := s.RequireCheck(task.ID, command); err == nil {
		t.Fatal("missing check accepted")
	}
	checkPass(t, s, task, command)
	if err := Open(s.dir).RequireCheck(task.ID, command); err != nil {
		t.Fatal(err)
	}
	if err := s.RequireCheck(task.ID, "false"); err == nil {
		t.Fatal("different command accepted")
	}
	for _, change := range []func(){
		func() { os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("changed"), 0644) },
		func() { run(t, task.Worktree, "git", "add", "a.txt") },
		func() { os.WriteFile(filepath.Join(task.Worktree, "new.txt"), []byte("new"), 0644) },
		func() {
			run(t, task.Worktree, "git", "add", ".")
			run(t, task.Worktree, "git", "commit", "-qm", "head moved")
		},
		func() {
			os.WriteFile(filepath.Join(task.Repo, "base.txt"), []byte("base"), 0644)
			run(t, task.Repo, "git", "add", ".")
			run(t, task.Repo, "git", "commit", "-qm", "base moved")
		},
	} {
		change()
		if err := s.RequireCheck(task.ID, command); err == nil {
			t.Fatal("changed snapshot accepted")
		}
		checkPass(t, s, task, command)
	}
	r, err := s.RunCheck(context.Background(), task.ID, "printf failure; exit 7")
	if err != nil || r.Exit != 7 || r.Status != "failed" || r.Output != "failure" {
		t.Fatalf("failure %+v %v", r, err)
	}
	if err := s.RequireCheck(task.ID, command); err == nil {
		t.Fatal("earlier passing record reused after failure")
	}
}
func TestCheckMutationAndCancellationNeverPass(t *testing.T) {
	s, task := checkedTask(t)
	r, err := s.RunCheck(context.Background(), task.ID, "printf edited > a.txt")
	if err != nil || r.Status != "stale" {
		t.Fatalf("modified check %+v %v", r, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan CheckRun, 1)
	go func() { r, _ := s.RunCheck(ctx, task.ID, "printf started; sleep 60"); done <- r }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		v, _ := s.Checks(task.ID, "printf started; sleep 60")
		if v.Latest != nil && v.Latest.Status == "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil {
		t.Fatal("merge raced running check")
	}
	if err := s.Discard(task.ID, ""); err == nil {
		t.Fatal("discard raced running check")
	}
	if _, err := s.RunCheck(context.Background(), task.ID, "true"); err == nil {
		t.Fatal("concurrent check accepted")
	}
	cancel()
	select {
	case r = <-done:
		if r.Status != "cancelled" {
			t.Fatalf("cancel = %+v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop process group")
	}
}
func TestReadChecksDoesNotExecuteRepositoryPrograms(t *testing.T) {
	s, task := checkedTask(t)
	marker := filepath.Join(t.TempDir(), "executed")
	script := filepath.Join(t.TempDir(), "hook")
	os.WriteFile(script, []byte("#!/bin/sh\ntouch '"+marker+"'\n"), 0755)
	run(t, task.Worktree, "git", "config", "core.fsmonitor", script)
	run(t, task.Worktree, "git", "config", "filter.hostile.clean", script)
	run(t, task.Worktree, "git", "config", "diff.external", script)
	os.WriteFile(filepath.Join(task.Worktree, ".gitattributes"), []byte("* filter=hostile diff=hostile\n"), 0644)
	checkPass(t, s, task, "true")
	if err := s.RequireCheck(task.ID, "true"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("repository program executed while checking snapshot")
	}
}
func TestCheckOutputBoundAndInterruptedRecord(t *testing.T) {
	s, task := checkedTask(t)
	r, err := s.RunCheck(context.Background(), task.ID, "head -c 300000 /dev/zero")
	if err != nil || !r.Truncated || len(r.Output) != checkOutputLimit {
		t.Fatalf("bounded output %d %v %v", len(r.Output), r.Truncated, err)
	}
	r.ID = "9999999999999999999"
	r.Started = time.Now().Add(time.Second)
	r.Status = "running"
	r.Ended = time.Time{}
	if err := s.saveCheck(task, r); err != nil {
		t.Fatal(err)
	}
	v, err := s.Checks(task.ID, r.Command)
	if err != nil || v.Ready || v.Latest.Status != "interrupted" {
		t.Fatalf("interrupted %+v %v", v, err)
	}
}
func TestMergeRequiresCurrentPassingConfiguredCommand(t *testing.T) {
	s, task := checkedTask(t)
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	os.MkdirAll(filepath.Join(config, "hivemind"), 0700)
	os.WriteFile(filepath.Join(config, "hivemind", "config.toml"), []byte("[checks]\n\""+task.Repo+"\" = \"true\"\n"), 0600)
	os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("new\n"), 0644)
	run(t, task.Worktree, "git", "commit", "-qam", "change")
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil || !strings.Contains(err.Error(), "check") {
		t.Fatalf("missing gate %v", err)
	}
	checkPass(t, s, task, "true")
	if _, err := s.Merge(task.ID, tip(t, task)); err != nil {
		t.Fatal(err)
	}
}

func TestPassingChecksDoNotBypassMergeScan(t *testing.T) {
	for _, binary := range []bool{false, true} {
		t.Run(fmt.Sprint(binary), func(t *testing.T) {
			s, task := checkedTask(t)
			data := []byte("blocked-fixture-text\n")
			if binary {
				data = []byte{'a', 0, 'b'}
			}
			os.WriteFile(filepath.Join(task.Worktree, "new.txt"), data, 0644)
			run(t, task.Worktree, "git", "add", ".")
			run(t, task.Worktree, "git", "commit", "-qm", "fixture")
			prepareMergeCheck(t, s, task)
			config := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "hivemind", "config.toml")
			f, err := os.OpenFile(config, os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			f.WriteString("\n[merge_scan.patterns]\nfixture = \"blocked-fixture-text\"\n")
			f.Close()
			before := run(t, task.Repo, "git", "rev-parse", "HEAD")
			_, err = s.Merge(task.ID, tip(t, task))
			if err == nil {
				t.Fatal("scan was bypassed")
			}
			if strings.Contains(err.Error(), "blocked-fixture-text") {
				t.Fatal("matched text leaked in merge error")
			}
			if after := run(t, task.Repo, "git", "rev-parse", "HEAD"); after != before {
				t.Fatal("base moved on rejected scan")
			}
			if _, err := os.Stat(task.Worktree); err != nil {
				t.Fatal("rejected scan removed worktree")
			}
		})
	}
}

func TestMergeSerializesTasksSharingRepository(t *testing.T) {
	s, task := checkedTask(t)
	prepareMergeCheck(t, s, task)
	lock, err := s.repoMergeLock(task)
	if err != nil {
		t.Fatal(err)
	}
	defer unlockCheck(lock)
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil || !strings.Contains(err.Error(), "another task") {
		t.Fatalf("repository merge overlap: %v", err)
	}
}

func TestOperationRereadsStateAndRefusesChangedLocations(t *testing.T) {
	s, task := checkedTask(t)
	if err := s.update(task.ID, func(t *Task) { t.State = Discarded }); err != nil {
		t.Fatal(err)
	}
	fresh, err := s.refreshOperationTask(task)
	if err != nil || fresh.State != Discarded {
		t.Fatalf("stale state retained %+v %v", fresh, err)
	}
	if _, err := s.RunCheck(context.Background(), task.ID, "true"); err == nil {
		t.Fatal("closed task checked")
	}
	if _, err := s.Merge(task.ID, ""); err == nil {
		t.Fatal("closed task merged")
	}
	if err := s.update(task.ID, func(t *Task) { t.State = Active; t.Base = "different" }); err != nil {
		t.Fatal(err)
	}
	if _, err := s.refreshOperationTask(task); err == nil {
		t.Fatal("changed location accepted")
	}
}
