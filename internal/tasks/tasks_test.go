package tasks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo is a throwaway git repository with one commit on main.
func repo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	d := t.TempDir()
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.org")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.org")
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	run(t, d, "git", "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(d, "a.txt"), []byte("one\n"), 0o644)
	run(t, d, "git", "add", ".")
	run(t, d, "git", "commit", "-q", "-m", "first")
	return d
}

func run(t *testing.T, dir string, argv ...string) string {
	t.Helper()
	c := exec.Command(argv[0], argv[1:]...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", argv, err, out)
	}
	return strings.TrimSpace(string(out))
}

func open(t *testing.T) *Store { return Open(filepath.Join(t.TempDir(), "data")) }

func TestStartMakesABranchAndWorktreeFromTheBase(t *testing.T) {
	r, s := repo(t), open(t)
	task, err := s.Start(r, "codex", "Fix the flaky login test, please!", "")
	if err != nil {
		t.Fatal(err)
	}
	if task.Branch != "hive/fix-the-flaky-login-test-please" || task.Base != "main" || task.Agent != "codex" {
		t.Errorf("task = %+v", task)
	}
	if !strings.HasPrefix(task.Worktree, s.dir) {
		t.Errorf("worktree %q is not under Hivemind's own directory", task.Worktree)
	}
	if got := run(t, task.Worktree, "git", "rev-parse", "--abbrev-ref", "HEAD"); got != task.Branch {
		t.Errorf("worktree is on %q", got)
	}
	again, _ := s.Start(r, "claude", "Fix the flaky login test", "")
	if again.Branch == task.Branch || again.Worktree == task.Worktree {
		t.Error("a second task with the same title reused the branch or directory")
	}
	if got, _ := Open(s.dir).List(); len(got) != 2 {
		t.Errorf("tasks after reopening: %d", len(got))
	}
	if _, err := s.Start(t.TempDir(), "codex", "x", ""); err == nil {
		t.Error("a directory that is not a git repository was accepted")
	}
}

func TestDiffShowsCommittedUncommittedAndUntracked(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "change things", "")
	os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("two\n"), 0o644)
	run(t, task.Worktree, "git", "commit", "-qam", "edit a")
	os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("three\n"), 0o644)
	os.WriteFile(filepath.Join(task.Worktree, "new.txt"), []byte("n\n"), 0o644)
	d, err := s.Diff(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Commits) != 1 || !d.Dirty || len(d.Untracked) != 1 || d.Untracked[0] != "new.txt" {
		t.Errorf("diff = %+v", d)
	}
	if !strings.Contains(d.Patch, "+three") || !strings.Contains(d.Patch, "-one") {
		t.Errorf("patch does not compare the worktree with the base:\n%s", d.Patch)
	}
}

// Existing merge behavior remains covered behind the new required-check gate.
func prepareMergeCheck(t *testing.T, s *Store, task Task) {
	t.Helper()
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)
	os.MkdirAll(filepath.Join(config, "hivemind"), 0700)
	os.WriteFile(filepath.Join(config, "hivemind", "config.toml"), []byte("[checks]\n\""+task.Repo+"\" = \"true\"\n"), 0600)
	r, err := s.RunCheck(context.Background(), task.ID, "true")
	if err != nil || r.Status != "passed" {
		t.Fatalf("check: %+v %v", r, err)
	}
}

func TestMergeFastForwardsAndCleansUp(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "ff me", "")
	os.WriteFile(filepath.Join(task.Worktree, "b.txt"), []byte("b\n"), 0o644)
	os.WriteFile(filepath.Join(task.Worktree, "b.go"), []byte("package b\n"), 0o644)
	run(t, task.Worktree, "git", "add", ".")
	run(t, task.Worktree, "git", "commit", "-qm", "add b")
	prepareMergeCheck(t, s, task)
	res, err := s.Merge(task.ID, tip(t, task))
	if err != nil {
		t.Fatal(err)
	}
	if res.How != "fast-forward" {
		t.Errorf("merge = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(r, "b.txt")); err != nil {
		t.Error("main checkout does not have the task's file")
	}
	if _, err := os.Stat(task.Worktree); err == nil {
		t.Error("worktree left behind after merging")
	}
	if got, _ := s.Get(task.ID); got.State != Merged || got.Ended.IsZero() || strings.Join(got.Langs, ",") != "Go" {
		t.Errorf("state = %s, ended %v, langs %v", got.State, got.Ended, got.Langs)
	}
}

func TestMergeWithACommitWhenTheBaseMoved(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "parallel", "")
	os.WriteFile(filepath.Join(task.Worktree, "b.txt"), []byte("b\n"), 0o644)
	run(t, task.Worktree, "git", "add", ".")
	run(t, task.Worktree, "git", "commit", "-qm", "add b")
	os.WriteFile(filepath.Join(r, "c.txt"), []byte("c\n"), 0o644)
	run(t, r, "git", "add", ".")
	run(t, r, "git", "commit", "-qm", "add c on main")
	prepareMergeCheck(t, s, task)
	res, err := s.Merge(task.ID, tip(t, task))
	if err != nil || res.How != "merge commit" {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	if !strings.Contains(run(t, r, "git", "log", "-1", "--format=%s"), "parallel") {
		t.Error("merge commit does not name the task")
	}
}

func TestMergeConflictIsAbortedAndNamed(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "conflict", "")
	os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("task\n"), 0o644)
	run(t, task.Worktree, "git", "commit", "-qam", "task edit")
	os.WriteFile(filepath.Join(r, "a.txt"), []byte("main\n"), 0o644)
	run(t, r, "git", "commit", "-qam", "main edit")
	prepareMergeCheck(t, s, task)
	_, err := s.Merge(task.ID, tip(t, task))
	if err == nil || !strings.Contains(err.Error(), "a.txt") {
		t.Fatalf("conflict: %v", err)
	}
	if st := run(t, r, "git", "status", "--porcelain"); st != "" {
		t.Errorf("main checkout left mid-merge: %q", st)
	}
	if got, _ := s.Get(task.ID); got.State != Active {
		t.Errorf("a failed merge changed the state to %s", got.State)
	}
}

func TestMergeRefusesUncommittedWorkAndADirtyBase(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "dirty", "")
	os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("uncommitted\n"), 0o644)
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Errorf("merge with uncommitted work in the task: %v", err)
	}
	run(t, task.Worktree, "git", "commit", "-qam", "now committed")
	os.WriteFile(filepath.Join(r, "a.txt"), []byte("my own edit\n"), 0o644)
	prepareMergeCheck(t, s, task)
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil || !strings.Contains(err.Error(), r) {
		t.Errorf("merge into a checkout with the user's own changes: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(r, "a.txt")); string(b) != "my own edit\n" {
		t.Error("the user's own change was touched")
	}
}

func TestDiscardSaysWhatIsLostThenRemoves(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "throw away", "")
	os.WriteFile(filepath.Join(task.Worktree, "b.txt"), []byte("b\n"), 0o644)
	run(t, task.Worktree, "git", "add", ".")
	run(t, task.Worktree, "git", "commit", "-qm", "kept nowhere")
	os.WriteFile(filepath.Join(task.Worktree, "c.txt"), []byte("c\n"), 0o644)
	os.WriteFile(filepath.Join(task.Worktree, "c.py"), []byte("x = 1\n"), 0o644)
	loss, err := s.Losses(task.ID)
	if err != nil || len(loss.Commits) != 1 || len(loss.Uncommitted) != 2 {
		t.Fatalf("losses = %+v, %v", loss, err)
	}
	if err := s.Discard(task.ID, loss.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(task.Worktree); err == nil {
		t.Error("worktree still there")
	}
	if out := run(t, r, "git", "branch", "--list", task.Branch); out != "" {
		t.Errorf("branch still there: %q", out)
	}
	if got, _ := s.Get(task.ID); got.State != Discarded || strings.Join(got.Langs, ",") != "Python" {
		t.Errorf("state = %s, langs %v (untracked work counts)", got.State, got.Langs)
	}
}

func TestDiscardRefusesAWorktreeOutsideItsOwnDirectory(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "tampered", "")
	// tasks.json edited to point at the user's own checkout
	s.update(task.ID, func(x *Task) { x.Worktree = r })
	if err := s.Discard(task.ID, "x"); err == nil || !strings.Contains(err.Error(), "not one of Hivemind's worktrees") {
		t.Fatalf("discard of a foreign path: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r, "a.txt")); err != nil {
		t.Error("the user's checkout was touched")
	}
}

// tip is the task branch's commit, as the user saw it in the diff.
func tip(t *testing.T, task Task) string { return run(t, task.Repo, "git", "rev-parse", task.Branch) }

func commitIn(t *testing.T, dir, file, msg string) {
	os.WriteFile(filepath.Join(dir, file), []byte(msg+"\n"), 0o644)
	run(t, dir, "git", "add", ".")
	run(t, dir, "git", "commit", "-qm", msg)
}

func TestMergeRefusesCommitsTheUserDidNotSee(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "pinned", "")
	commitIn(t, task.Worktree, "b.txt", "reviewed")
	seen := tip(t, task)
	commitIn(t, task.Worktree, "c.txt", "added after the review")
	if _, err := s.Merge(task.ID, seen); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("merge of unseen commits: %v", err)
	}
}

func TestDiscardRefusesWhatTheUserDidNotSee(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "pinned discard", "")
	loss, _ := s.Losses(task.ID)
	commitIn(t, task.Worktree, "b.txt", "late work")
	if err := s.Discard(task.ID, loss.Fingerprint); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("discard of unseen work: %v", err)
	}
	if _, err := os.Stat(task.Worktree); err != nil {
		t.Error("the worktree went anyway")
	}
}

// Work that changes no status line is still work the user did not see:
// a modified file edited again, an untracked file rewritten, a new file in
// an untracked directory.
func TestDiscardRefusesUnseenEditsToDirtyFiles(t *testing.T) {
	for name, edit := range map[string]func(wt string){
		"tracked file edited again": func(wt string) { os.WriteFile(filepath.Join(wt, "a.txt"), []byte("second edit\n"), 0o644) },
		"untracked file rewritten":  func(wt string) { os.WriteFile(filepath.Join(wt, "new.txt"), []byte("second\n"), 0o644) },
		"file added to new dir":     func(wt string) { os.WriteFile(filepath.Join(wt, "dir", "two.txt"), []byte("2\n"), 0o644) },
	} {
		t.Run(name, func(t *testing.T) {
			r, s := repo(t), open(t)
			task, _ := s.Start(r, "codex", "dirty "+name, "")
			os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("first edit\n"), 0o644)
			os.WriteFile(filepath.Join(task.Worktree, "new.txt"), []byte("first\n"), 0o644)
			os.MkdirAll(filepath.Join(task.Worktree, "dir"), 0o755)
			os.WriteFile(filepath.Join(task.Worktree, "dir", "one.txt"), []byte("1\n"), 0o644)
			loss, err := s.Losses(task.ID)
			if err != nil {
				t.Fatal(err)
			}
			edit(task.Worktree)
			if err := s.Discard(task.ID, loss.Fingerprint); err == nil || !strings.Contains(err.Error(), "changed since") {
				t.Errorf("discard of unseen work: %v", err)
			}
			if _, err := os.Stat(task.Worktree); err != nil {
				t.Error("the worktree went anyway")
			}
		})
	}
}

// worktree remove --force deletes ignored files too (a .env, build output):
// discarding lists them, and an edit to one after looking is refused.
func TestDiscardShowsAndGuardsIgnoredFiles(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "ignored files", "")
	wt := task.Worktree
	os.WriteFile(filepath.Join(wt, ".gitignore"), []byte(".env\nbuild/\n"), 0o644)
	os.WriteFile(filepath.Join(wt, ".env"), []byte("TOKEN=one\n"), 0o644)
	os.MkdirAll(filepath.Join(wt, "build"), 0o755)
	os.WriteFile(filepath.Join(wt, "build", "out.bin"), []byte("1"), 0o644)
	loss, err := s.Losses(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(loss.Ignored, ",") != ".env,build/" {
		t.Errorf("ignored = %q", loss.Ignored)
	}
	os.WriteFile(filepath.Join(wt, "build", "out.bin"), []byte("22"), 0o644)
	if err := s.Discard(task.ID, loss.Fingerprint); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("discard after an ignored file changed: %v", err)
	}
	loss, _ = s.Losses(task.ID)
	if err := s.Discard(task.ID, loss.Fingerprint); err != nil {
		t.Errorf("discard as seen: %v", err)
	}
}

func TestDiscardOnlyDeletesItsOwnBranch(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "tampered branch", "")
	s.update(task.ID, func(x *Task) { x.Branch = "main" })
	loss, _ := s.Losses(task.ID)
	if err := s.Discard(task.ID, loss.Fingerprint); err == nil {
		t.Fatal("a record naming main was discarded")
	}
	if out := run(t, r, "git", "branch", "--list", "main"); out == "" {
		t.Fatal("main was deleted")
	}
}

func TestLossesFailWhenGitCannotTell(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "base renamed", "")
	run(t, r, "git", "branch", "-m", "main", "trunk")
	if _, err := s.Losses(task.ID); err == nil {
		t.Error("losses read as nothing while the base branch is gone")
	}
}

func TestMergeRefusesABaseMidRebaseOrMerge(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "busy base", "")
	commitIn(t, task.Worktree, "b.txt", "task work")
	// a merge of the user's own, not concluded, with nothing to show in status
	run(t, r, "git", "switch", "-q", "-c", "side")
	commitIn(t, r, "s.txt", "side work")
	run(t, r, "git", "switch", "-q", "main")
	run(t, r, "git", "merge", "--no-ff", "--no-commit", "side")
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Errorf("merge into a checkout mid-merge: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r, ".git", "MERGE_HEAD")); err != nil {
		t.Error("the user's own merge was aborted")
	}
}

func TestEverythingChecksTheWorktreeIsStillOnItsBranch(t *testing.T) {
	r, s := repo(t), open(t)
	task, _ := s.Start(r, "codex", "wandered", "")
	run(t, task.Worktree, "git", "switch", "-q", "-c", "elsewhere")
	commitIn(t, task.Worktree, "b.txt", "on another branch")
	if _, err := s.Diff(task.ID); err == nil || !strings.Contains(err.Error(), "elsewhere") {
		t.Errorf("diff of a worktree on another branch: %v", err)
	}
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil {
		t.Error("merged a worktree on another branch")
	}
	os.RemoveAll(task.Worktree)
	if _, err := s.Merge(task.ID, tip(t, task)); err == nil {
		t.Error("merged a task whose worktree is gone")
	}
}

func TestACorruptTaskFileIsAnErrorNotAnEmptyList(t *testing.T) {
	r, s := repo(t), open(t)
	s.Start(r, "codex", "keep me", "")
	os.WriteFile(filepath.Join(s.dir, "tasks.json"), []byte("{broken"), 0o600)
	if _, err := s.Start(r, "codex", "another", ""); err == nil {
		t.Error("started over a corrupt tasks.json, which would write it back empty")
	}
	if b, _ := os.ReadFile(filepath.Join(s.dir, "tasks.json")); string(b) != "{broken" {
		t.Error("the corrupt file was overwritten")
	}
}

func TestLangs(t *testing.T) {
	got := Langs([]string{"a.go", "b.go", "web/x.svelte", "README.md", "Dockerfile", "c.go", "x.unknown"})
	if strings.Join(got, ",") != "Go,Docker,Markdown" {
		t.Errorf("= %v", got)
	}
}

func TestTheWorkLanguageAndAGoneWorktree(t *testing.T) {
	r, s := repo(t), open(t)
	for _, f := range []string{"a.go", "b.go", "c.yaml", "d.yaml", "e.yaml"} {
		os.WriteFile(filepath.Join(r, f), []byte("x\n"), 0o644)
	}
	run(t, r, "git", "add", ".")
	run(t, r, "git", "commit", "-qm", "code and data")
	task, err := s.Start(r, "codex", "fix it", "")
	if err != nil {
		t.Fatal(err)
	}
	if task.Lang != "Go" {
		t.Errorf("lang = %q (code before data: more YAML than Go is still Go)", task.Lang)
	}
	os.WriteFile(filepath.Join(task.Worktree, "x.py"), []byte("x = 1\n"), 0o644)
	run(t, task.Worktree, "git", "add", ".")
	run(t, task.Worktree, "git", "commit", "-qm", "py")
	os.RemoveAll(task.Worktree) // gone by hand: the branch still says what it changed
	loss, err := s.Losses(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Discard(task.ID, loss.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(task.ID); strings.Join(got.Langs, ",") != "Python" || got.Lang != "Go" {
		t.Errorf("langs %v, lang %q", got.Langs, got.Lang)
	}
}

func TestIssueLinkPersistsAndDuplicateAssignmentDoesNotCreateWorktree(t *testing.T) {
	r, s := repo(t), open(t)
	url := "https://github.com/owner/repo/issues/12"
	task, err := s.StartIssue(r, "codex", "Fix the issue", "Issue twelve", url)
	if err != nil {
		t.Fatal(err)
	}
	reopened := Open(s.dir)
	saved, err := reopened.Get(task.ID)
	if err != nil || saved.IssueURL != url {
		t.Fatal(saved, err)
	}
	before := run(t, r, "git", "worktree", "list", "--porcelain")
	if _, err = reopened.StartIssue(r, "claude", "Duplicate", "Another title", strings.ToUpper(url)); err == nil {
		t.Fatal("duplicate issue assignment accepted")
	}
	if after := run(t, r, "git", "worktree", "list", "--porcelain"); after != before {
		t.Fatal("duplicate created an orphan worktree")
	}
	all, _ := reopened.List()
	if len(all) != 1 {
		t.Fatal("duplicate persisted", all)
	}
}
