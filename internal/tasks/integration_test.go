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

func integrationTask(t *testing.T, diverged bool) (*Store, Task) {
	t.Helper()
	s, task := checkedTask(t)
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	os.MkdirAll(filepath.Join(config, "hivemind"), 0700)
	os.WriteFile(filepath.Join(config, "hivemind", "config.toml"), []byte(fmt.Sprintf("[checks]\n%q = \"true\"\n", task.Repo)), 0600)
	os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("task result\n"), 0600)
	run(t, task.Worktree, "git", "commit", "-qam", "task result")
	if diverged {
		os.WriteFile(filepath.Join(task.Repo, "other.txt"), []byte("base work\n"), 0600)
		run(t, task.Repo, "git", "add", ".")
		run(t, task.Repo, "git", "commit", "-qm", "base work")
	}
	checkPass(t, s, task, "true")
	return s, task
}

func TestIntegrationRecordsExactCommitsAndRetestsWithoutTouchingDestination(t *testing.T) {
	for _, diverged := range []bool{false, true} {
		t.Run(fmt.Sprint(diverged), func(t *testing.T) {
			s, task := integrationTask(t, diverged)
			before := run(t, task.Repo, "git", "rev-parse", "HEAD")
			final := tip(t, task)
			if _, err := s.Merge(task.ID, final); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Checks(task.ID, "true"); err != nil {
				t.Fatalf("task checks must remain readable: %v", err)
			}
			v, err := s.Integration(task.ID, "true")
			if err != nil || v.Record == nil {
				t.Fatalf("journal %+v %v", v, err)
			}
			r := v.Record
			after := run(t, task.Repo, "git", "rev-parse", "HEAD")
			if r.BeforeSHA != before || r.TaskSHA != final || r.ResultSHA != after || v.Verified {
				t.Fatalf("wrong integration %+v", v)
			}
			saved, _ := s.Get(task.ID)
			if saved.FinalTaskSHA != final || saved.IntegrationSHA != after {
				t.Fatalf("missing retained SHA %+v", saved)
			}
			for ref, sha := range map[string]string{r.Checkpoint + "/before": before, r.Checkpoint + "/task": final, r.Checkpoint + "/result": after} {
				if got := run(t, task.Repo, "git", "rev-parse", ref); got != sha {
					t.Fatalf("checkpoint %s = %s", ref, got)
				}
			}
			os.WriteFile(filepath.Join(task.Repo, "a.txt"), []byte("user dirty edit\n"), 0600)
			os.WriteFile(filepath.Join(task.Repo, "unrelated.txt"), []byte("keep me\n"), 0600)
			result, err := s.RunIntegrationCheck(context.Background(), task.ID, "test \"$(cat a.txt)\" = 'task result'")
			if err != nil || result.Status != "passed" {
				t.Fatalf("retest %+v %v", result, err)
			}
			v, err = s.Integration(task.ID, result.Command)
			if err != nil || !v.Verified {
				t.Fatalf("not verified %+v %v", v, err)
			}
			b, _ := os.ReadFile(filepath.Join(task.Repo, "a.txt"))
			u, _ := os.ReadFile(filepath.Join(task.Repo, "unrelated.txt"))
			if string(b) != "user dirty edit\n" || string(u) != "keep me\n" {
				t.Fatal("retest touched user files")
			}
			if _, err := os.Stat(result.Directory); !os.IsNotExist(err) {
				t.Fatal("temporary check checkout retained")
			}
			os.WriteFile(filepath.Join(task.Repo, "a.txt"), []byte("later revision\n"), 0600)
			run(t, task.Repo, "git", "commit", "-qam", "later")
			v, err = s.Integration(task.ID, result.Command)
			if err != nil || v.Verified || !strings.Contains(v.Reason, "changed") {
				t.Fatalf("later revision reused evidence %+v %v", v, err)
			}
		})
	}
}

func TestIntegrationRecoveryRequiresExactJournalProof(t *testing.T) {
	for _, external := range []bool{false, true} {
		t.Run(fmt.Sprint(external), func(t *testing.T) {
			s, task := integrationTask(t, false)
			final := tip(t, task)
			r, err := s.beginIntegration(task, final)
			if err != nil {
				t.Fatal(err)
			}
			run(t, task.Repo, "git", "merge", "--ff-only", final)
			if external {
				os.WriteFile(filepath.Join(task.Repo, "other.txt"), []byte("external"), 0600)
				run(t, task.Repo, "git", "add", ".")
				run(t, task.Repo, "git", "commit", "-qm", "external")
			}
			err = s.RecoverIntegration(task.ID)
			if external {
				if err == nil {
					t.Fatal("ambiguous external advancement accepted")
				}
				if _, e := os.Stat(task.Worktree); e != nil {
					t.Fatal("recovery removed worktree")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			v, _ := s.Integration(task.ID, "true")
			if v.Record.ResultSHA != final || v.Verified {
				t.Fatalf("recovery %+v", v)
			}
			saved, _ := s.Get(task.ID)
			if saved.State != Merged || saved.IntegrationSHA != final || !saved.Leftover {
				t.Fatalf("recovered task %+v", saved)
			}
			if run(t, task.Repo, "git", "rev-parse", r.Checkpoint+"/before") != r.BeforeSHA {
				t.Fatal("checkpoint lost")
			}
		})
	}
}

func TestIntegrationFailureAndMutationDoNotVerify(t *testing.T) {
	s, task := integrationTask(t, false)
	if _, err := s.Merge(task.ID, tip(t, task)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ command, status string }{{"printf failed; exit 7", "failed"}, {"printf changed > a.txt", "stale"}} {
		r, err := s.RunIntegrationCheck(context.Background(), task.ID, tc.command)
		if err != nil || r.Status != tc.status {
			t.Fatalf("%s %+v %v", tc.command, r, err)
		}
		v, err := s.Integration(task.ID, tc.command)
		if err != nil || v.Verified {
			t.Fatalf("false proof %+v %v", v, err)
		}
	}
}

func TestIntegrationRecoveryRefusesResetThatLosesDivergedDestination(t *testing.T) {
	s, task := integrationTask(t, true)
	final := tip(t, task)
	if _, err := s.beginIntegration(task, final); err != nil {
		t.Fatal(err)
	}
	run(t, task.Repo, "git", "reset", "--hard", final) // synthetic external reset only
	if err := s.RecoverIntegration(task.ID); err == nil {
		t.Fatal("recovery accepted a reset that lost destination commits")
	}
	saved, _ := s.Get(task.ID)
	if saved.State != Active {
		t.Fatal("ambiguous integration marked merged")
	}
}

func TestIntegrationCancellationInterruptedAndReadNeverExecutes(t *testing.T) {
	s, task := integrationTask(t, false)
	if _, e := s.Merge(task.ID, tip(t, task)); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan CheckRun, 1)
	errs := make(chan error, 1)
	go func() { r, e := s.RunIntegrationCheck(ctx, task.ID, "printf started; sleep 60"); done <- r; errs <- e }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		v, e := s.Integration(task.ID, "printf started; sleep 60")
		if e != nil {
			t.Fatal(e)
		}
		if v.Record.Check != nil && v.Record.Check.Status == "running" {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	r := <-done
	if e := <-errs; e != nil || r.Status != "cancelled" {
		t.Fatalf("cancel %+v %v", r, e)
	}
	journal, _ := s.loadIntegration(task)
	journal.Check.Status = "running"
	if e := s.saveIntegration(task, journal); e != nil {
		t.Fatal(e)
	}
	v, e := s.Integration(task.ID, r.Command)
	if e != nil || v.Record.Check.Status != "interrupted" || v.Verified {
		t.Fatalf("interrupted %+v %v", v, e)
	}
	marker := filepath.Join(t.TempDir(), "must-not-run")
	for i := 0; i < 3; i++ {
		if _, e := s.Integration(task.ID, "touch "+marker); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("read executed command")
	}
}

func TestIntegrationPreparationDoesNotExecuteSourceOrGlobalHooks(t *testing.T) {
	s, task := integrationTask(t, false)
	if _, e := s.Merge(task.ID, tip(t, task)); e != nil {
		t.Fatal(e)
	}
	hooks := t.TempDir()
	marker := filepath.Join(t.TempDir(), "hook-ran")
	os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte("#!/bin/sh\ntouch "+marker+"\n"), 0700)
	run(t, task.Repo, "git", "config", "core.hooksPath", hooks)
	global := filepath.Join(t.TempDir(), "gitconfig")
	os.WriteFile(global, []byte("[core]\n hooksPath = "+hooks+"\n[init]\n templateDir = "+hooks+"\n"), 0600)
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	r, e := s.RunIntegrationCheck(context.Background(), task.ID, "true")
	if e != nil || r.Status != "passed" {
		t.Fatalf("check %+v %v", r, e)
	}
	if _, e := os.Stat(marker); !os.IsNotExist(e) {
		t.Fatal("retest preparation executed hook")
	}
}

func TestIntegrationRefMovementDuringChecksInvalidatesEvidence(t *testing.T) {
	s, task := integrationTask(t, false)
	if _, e := s.Merge(task.ID, tip(t, task)); e != nil {
		t.Fatal(e)
	}
	done := make(chan CheckRun, 1)
	errs := make(chan error, 1)
	gate := filepath.Join(t.TempDir(), "continue")
	go func() {
		r, e := s.RunIntegrationCheck(context.Background(), task.ID, "while [ ! -f '"+gate+"' ]; do sleep 0.01; done")
		done <- r
		errs <- e
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		v, e := s.Integration(task.ID, "")
		if e != nil {
			t.Fatal(e)
		}
		if v.Record.Check != nil && v.Record.Check.Status == "running" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	os.WriteFile(filepath.Join(task.Repo, "later.txt"), []byte("external"), 0600)
	run(t, task.Repo, "git", "add", ".")
	run(t, task.Repo, "git", "commit", "-qm", "external after integration")
	os.WriteFile(gate, nil, 0600)
	r := <-done
	if e := <-errs; e != nil || r.Status != "stale" {
		t.Fatalf("changed destination %+v %v", r, e)
	}
}

func TestIntegrationBoundedOutputRemainsReadableAndUncheckedDestination(t *testing.T) {
	s, task := integrationTask(t, false)
	run(t, task.Repo, "git", "checkout", "-qb", "another-branch")
	if _, e := s.Merge(task.ID, tip(t, task)); e != nil {
		t.Fatal(e)
	}
	r, e := s.RunIntegrationCheck(context.Background(), task.ID, "head -c 300000 /dev/zero")
	if e != nil || r.Status != "passed" || !r.Truncated || len(r.Output) != checkOutputLimit {
		t.Fatalf("bounded %+v %v", r, e)
	}
	v, e := s.Integration(task.ID, r.Command)
	if e != nil || !v.Verified {
		t.Fatalf("bounded evidence unreadable: %v", e)
	}
	if run(t, task.Repo, "git", "branch", "--show-current") != "another-branch" {
		t.Fatal("retest switched user's branch")
	}
}

func TestIntegrationMergeCommitRecoveryKeepsWorktreeAndDoesNotClaimChecks(t *testing.T) {
	s, task := integrationTask(t, true)
	final := tip(t, task)
	if _, e := s.beginIntegration(task, final); e != nil {
		t.Fatal(e)
	}
	run(t, task.Repo, "git", "merge", "--no-ff", "--no-edit", final)
	after := run(t, task.Repo, "git", "rev-parse", "HEAD")
	if e := s.RecoverIntegration(task.ID); e != nil {
		t.Fatal(e)
	}
	v, e := s.Integration(task.ID, "true")
	if e != nil || v.Verified || v.Record.ResultSHA != after {
		t.Fatalf("recovered %+v %v", v, e)
	}
	if _, e = os.Stat(task.Worktree); e != nil {
		t.Fatal("recovery removed task worktree")
	}
	if e = s.RecoverIntegration(task.ID); e == nil {
		t.Fatal("already recorded recovery accepted again")
	}
}

func TestIntegrationRecoveryAfterCleanupDoesNotInventLeftovers(t *testing.T) {
	s, task := integrationTask(t, false)
	final := tip(t, task)
	r, e := s.beginIntegration(task, final)
	if e != nil {
		t.Fatal(e)
	}
	run(t, task.Repo, "git", "merge", "--ff-only", final)
	if e = s.finishIntegration(task, r); e != nil {
		t.Fatal(e)
	}
	run(t, task.Repo, "git", "worktree", "remove", task.Worktree)
	run(t, task.Repo, "git", "branch", "-d", task.Branch)
	if e = s.RecoverIntegration(task.ID); e != nil {
		t.Fatal(e)
	}
	saved, _ := s.Get(task.ID)
	if saved.Leftover {
		t.Fatal("recovery reports already removed task files as leftovers")
	}
}

func TestMergeProtectsIgnoredDestinationFile(t *testing.T) {
	for _, diverged := range []bool{false, true} {
		t.Run(fmt.Sprintf("diverged=%t", diverged), func(t *testing.T) {
			s, task := checkedTask(t)
			commitIn(t, task.Worktree, "local.txt", "task result")
			if diverged {
				commitIn(t, task.Repo, "other.txt", "base work")
			}
			if err := os.WriteFile(filepath.Join(task.Repo, ".git", "info", "exclude"), []byte("local.txt\n"), 0600); err != nil {
				t.Fatal(err)
			}
			saved := filepath.Join(task.Repo, "local.txt")
			if err := os.WriteFile(saved, []byte("keep this draft"), 0600); err != nil {
				t.Fatal(err)
			}
			before := run(t, task.Repo, "git", "rev-parse", "HEAD")
			prepareMergeCheck(t, s, task)
			_, mergeErr := s.Merge(task.ID, tip(t, task))
			if data, err := os.ReadFile(saved); err != nil || string(data) != "keep this draft" {
				t.Errorf("ignored draft lost: %q %v", data, err)
			}
			if mergeErr == nil || run(t, task.Repo, "git", "rev-parse", "HEAD") != before {
				t.Fatalf("merge touched base: %v", mergeErr)
			}
		})
	}
}

func TestMergeAllowsLocalSiblingOfTrackedEdit(t *testing.T) {
	r, s := repo(t), open(t)
	dir := filepath.Join(r, "docs")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	commitIn(t, r, "docs/file.txt", "original")
	task, err := s.Start(r, "codex", "edit", "")
	if err != nil {
		t.Fatal(err)
	}
	commitIn(t, task.Worktree, "docs/file.txt", "edited")
	if err := os.WriteFile(filepath.Join(dir, "local.txt"), []byte("draft"), 0600); err != nil {
		t.Fatal(err)
	}
	prepareMergeCheck(t, s, task)
	if _, err := s.Merge(task.ID, tip(t, task)); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "local.txt")); err != nil || string(data) != "draft" {
		t.Fatalf("missing sibling: %q %v", data, err)
	}
}

func TestMergePreservesIgnoredWorkInTask(t *testing.T) {
	s, task := checkedTask(t)
	commitIn(t, task.Worktree, "work.txt", "ready")
	if err := os.WriteFile(filepath.Join(task.Repo, ".git", "info", "exclude"), []byte("local.txt\n"), 0600); err != nil {
		t.Fatal(err)
	}
	draft := filepath.Join(task.Worktree, "local.txt")
	if err := os.WriteFile(draft, []byte("draft"), 0600); err != nil {
		t.Fatal(err)
	}
	prepareMergeCheck(t, s, task)
	if _, err := s.Merge(task.ID, tip(t, task)); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(draft); err != nil || string(data) != "draft" {
		t.Fatalf("merge cleanup removed ignored draft: %q %v", data, err)
	}
	current, err := s.Get(task.ID)
	if err != nil || current.State != Merged || !current.Leftover {
		t.Fatalf("expected a merged task with retained work: %+v %v", current, err)
	}
}

func TestMergeRefusesHiddenIndexEdits(t *testing.T) {
	for _, flag := range []string{"--assume-unchanged", "--skip-worktree"} {
		t.Run(flag, func(t *testing.T) {
			s, task := checkedTask(t)
			commitIn(t, task.Worktree, "work.txt", "ready")
			run(t, task.Worktree, "git", "update-index", flag, "a.txt")
			writeCP(t, task, "a.txt", "hidden draft")
			prepareMergeCheck(t, s, task)
			if _, err := s.Merge(task.ID, tip(t, task)); err == nil {
				t.Error("merged a task with edits hidden from Git status")
			}
			if head := run(t, task.Repo, "git", "rev-parse", "HEAD"); head != task.BaseCommit {
				t.Error("destination advanced")
			}
			if data, err := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); err != nil || string(data) != "hidden draft" {
				t.Fatalf("lost uncommitted draft: %q %v", data, err)
			}
		})
	}
}

func TestMergeRechecksHiddenEditsBeforeCleanup(t *testing.T) {
	s, task := checkedTask(t)
	commitIn(t, task.Worktree, "work.txt", "ready")
	prepareMergeCheck(t, s, task)
	hook := filepath.Join(task.Repo, ".git", "hooks", "post-merge")
	t.Setenv("TASK_FIXTURE_DIR", task.Worktree)
	script := `#!/bin/sh
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_PREFIX
cd "$TASK_FIXTURE_DIR" || exit 1
git update-index --assume-unchanged a.txt && printf draft > a.txt
`
	if err := os.WriteFile(hook, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Merge(task.ID, tip(t, task)); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(task.Worktree, "a.txt")); err != nil || string(data) != "draft" {
		t.Fatalf("lost edit during integration: %q %v", data, err)
	}
	current, err := s.Get(task.ID)
	if err != nil || current.State != Merged || !current.Leftover {
		t.Fatalf("missing cleanup warning: %+v %v", current, err)
	}
}
