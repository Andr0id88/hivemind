package services

import (
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

func issueRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "start"}, {"remote", "add", "origin", "https://github.com/owner/repo.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	return dir
}
func TestIssueBoardDiscoversDeduplicatesAndAssignsWithoutRemoteWrites(t *testing.T) {
	dir := issueRepo(t)
	data := t.TempDir()
	ts := tasks.Open(data)
	wt := filepath.Join(t.TempDir(), "worktree")
	if out, err := exec.Command("git", "-C", dir, "worktree", "add", "-q", "-b", "existing-agent", wt).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	var ghCalls, remoteWrites atomic.Int32
	issue := issues.Issue{Number: 7, Title: "Keyboard navigation", Body: "# Details\n\n<script>alert(1)</script>\n\nFix keyboard focus.", State: "OPEN"}
	c := issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program == "git" {
			return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		}
		ghCalls.Add(1)
		if args[0] != "issue" {
			remoteWrites.Add(1)
			return nil, errors.New("unexpected remote write")
		}
		if args[1] == "list" {
			return json.Marshal([]issues.Issue{issue})
		}
		return json.Marshal(issue)
	}}
	s := IssueService{client: c, tasks: ts, activeDirs: func() []string { return []string{dir, dir, wt} }}
	b, err := s.List("", "open", "")
	if err != nil || len(b.Projects) != 1 || len(b.Projects[0].Issues) != 1 || b.Projects[0].Dir != dir || ghCalls.Load() != 1 {
		t.Fatal(b, err, ghCalls.Load())
	}
	detail, err := s.Detail(dir, "owner/repo", 7)
	if err != nil || strings.Contains(detail.HTML, "<script") || !strings.Contains(detail.HTML, "Fix keyboard focus") {
		t.Fatal(detail, err)
	}
	task, err := s.Assign(wt, "owner/repo", 7, "codex", "main")
	if err != nil || task.Repo != dir || task.Base != "main" || task.IssueURL != "https://github.com/owner/repo/issues/7" || !strings.Contains(task.Prompt, "external task context") {
		t.Fatal(task, err)
	}
	if _, err = s.Assign(dir, "owner/repo", 7, "claude", "main"); err == nil {
		t.Fatal("duplicate assignment")
	}
	all, _ := tasks.Open(data).List()
	if len(all) != 1 || all[0].IssueURL != task.IssueURL {
		t.Fatal(all)
	}
	before := ghCalls.Load()
	if _, err = s.Create(dir, "another/repo", "Wrong repo", ""); err == nil || ghCalls.Load() != before {
		t.Fatal("changed remote accepted", err)
	}
	if _, err = s.Assign(dir, "owner/repo", 7, "shell", "main"); err == nil || ghCalls.Load() != before {
		t.Fatal("unknown agent accepted", err)
	}
	if _, err = s.Assign(dir, "owner/repo", 7, "codex", "old-branch"); err == nil || ghCalls.Load() != before {
		t.Fatal("branch change accepted", err)
	}
	issue.State = "CLOSED"
	issue.Number = 8
	if _, err = s.Assign(dir, "owner/repo", 8, "codex", "main"); err == nil {
		t.Fatal("closed issue assigned")
	}
	if remoteWrites.Load() != 0 {
		t.Fatal("browsing/assignment wrote to GitHub")
	}
}
func TestIssueBoardKeepsRepositoryWhenGitHubIsUnavailable(t *testing.T) {
	dir := issueRepo(t)
	s := IssueService{tasks: tasks.Open(t.TempDir()), client: issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program == "git" {
			return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		}
		return nil, errors.New("sign in with gh auth login")
	}}}
	b, err := s.List(dir, "open", "")
	if err != nil || len(b.Projects) != 1 || !strings.Contains(b.Projects[0].Error, "gh auth login") {
		t.Fatal(b, err)
	}
}
