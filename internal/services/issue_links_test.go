package services

import (
	"errors"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/issues"
	"os/exec"
	"testing"
)

func TestIssueSessionLinkValidatesLiveRepositoryWithoutLaunching(t *testing.T) {
	dir := issueRepo(t)
	other := issueRepo(t)
	if out, err := exec.Command("git", "-C", other, "remote", "set-url", "origin", "https://github.com/other/repo.git").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	live := []attention.Item{{Agent: "codex", Session: "session", Project: dir}}
	s := IssueService{links: issues.OpenLinks(t.TempDir()), liveSessions: func() []attention.Item { return live }, client: issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program != "git" {
			t.Errorf("unexpected external command: %s", program)
			return nil, errors.New("unexpected command")
		}
		return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	}}}
	l, err := s.LinkSession(dir, "owner/repo", 7, "codex", "session")
	if err != nil {
		t.Fatal(err)
	}
	if l.IssueURL != "https://github.com/owner/repo/issues/7" {
		t.Fatal(l)
	}
	got, err := s.SessionLinks(dir)
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	live[0].Project = other
	if _, err = s.LinkSession(dir, "owner/repo", 8, "codex", "session"); err == nil {
		t.Fatal("cross-repository session accepted")
	}
	live = nil
	if _, err = s.LinkSession(dir, "owner/repo", 8, "codex", "session"); err == nil {
		t.Fatal("stopped session accepted")
	}
	got, err = s.SessionLinks(dir)
	if err != nil || len(got) != 1 {
		t.Fatal("failed link changed saved state", got, err)
	}
	if err = s.UnlinkSession(l.ID); err != nil {
		t.Fatal(err)
	}
	got, err = s.SessionLinks(dir)
	if err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}
