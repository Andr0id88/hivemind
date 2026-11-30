package launch

import (
	"strings"
	"testing"
)

func TestCodexApprovalReviewStaysAnExplicitLaunchOption(t *testing.T) {
	for _, resume := range []string{"", "session-123"} {
		r := Request{Kind: "codex", Dir: t.TempDir(), CodexReview: true, Resume: resume, Prompt: "check it"}
		s, err := Terminal(r, "/bin/zsh", r.Dir)
		if err != nil {
			t.Fatal(err)
		}
		command := strings.Join(s.Argv, " ")
		if !strings.Contains(command, "--approve-for-me") || strings.Contains(command, "dangerously") {
			t.Fatalf("wrong approval mode: %s", command)
		}
		if resume != "" && !strings.Contains(command, "--approve-for-me resume session-123") {
			t.Fatalf("resume lost approval mode: %s", command)
		}
		r.CodexReview = false
		s, err = Terminal(r, "/bin/zsh", r.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.Join(s.Argv, " "), "--approve-for-me") {
			t.Fatal("default became automatic")
		}
	}
	if _, err := Terminal(Request{Kind: "claude", Dir: t.TempDir(), CodexReview: true}, "/bin/sh", ""); err == nil {
		t.Fatal("accepted Codex flag for Claude")
	}
}

func TestCodexExplicitHumanReviewNewAndResume(t *testing.T) {
	for _, resume := range []string{"", "session-123"} {
		r := Request{Kind: "codex", Dir: t.TempDir(), Resume: resume, CodexPermission: "ask"}
		s, err := Terminal(r, "/bin/sh", r.Dir)
		if err != nil {
			t.Fatal(err)
		}
		command := strings.Join(s.Argv, " ")
		for _, want := range []string{"--sandbox workspace-write", "--ask-for-approval on-request", `approvals_reviewer="user"`} {
			if !strings.Contains(command, want) {
				t.Fatalf("missing %s: %s", want, command)
			}
		}
		if strings.Contains(command, "--approve-for-me") || strings.Contains(command, "dangerously") {
			t.Fatal(command)
		}
	}
	for _, mode := range []string{"configured", "automatic", "ask"} {
		r := Request{Kind: "codex", Dir: t.TempDir(), CodexPermission: mode, CodexReview: true}
		s, err := Terminal(r, "/bin/sh", r.Dir)
		if err != nil {
			t.Fatal(err)
		}
		command := strings.Join(s.Argv, " ")
		if strings.Contains(command, "--approve-for-me") != (mode == "automatic") {
			t.Fatal("explicit mode must override legacy bool", mode, command)
		}
	}
	if _, err := Terminal(Request{Kind: "codex", Dir: t.TempDir(), CodexPermission: "bypass"}, "/bin/sh", ""); err == nil {
		t.Fatal("accepted unknown permission mode")
	}
}
