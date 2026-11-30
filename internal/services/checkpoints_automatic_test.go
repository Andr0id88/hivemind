package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

func automaticServiceFixture(t *testing.T) (*CheckpointService, tasks.Task, string, string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	data := t.TempDir()
	store := tasks.Open(data)
	task, e := store.Start(issueRepo(t), "claude", "Reviewed saved prompt", "Checkpoint launch")
	if e != nil {
		t.Fatal(e)
	}
	next := task
	next.Model = "fixture-reviewed-model"
	task, e = store.UpdateLaunch(task.ID, tasks.LaunchRevision(task), next)
	if e != nil {
		t.Fatal(e)
	}
	recovery, _ := recoveryFixture(t)
	helper := filepath.Join(t.TempDir(), "hive")
	if e = os.WriteFile(helper, []byte("#!/bin/sh\n[ \"$1 $2\" = 'checkpoint protocol' ] || exit 1\nprintf 'hivemind-checkpoint-v1\\n'\n"), 0700); e != nil {
		t.Fatal(e)
	}
	claude := filepath.Join(t.TempDir(), "claude")
	if e = os.WriteFile(claude, []byte("#!/bin/sh\nprintf '2.1.318 (Claude Code)\\n'\n"), 0700); e != nil {
		t.Fatal(e)
	}
	capture := filepath.Join(t.TempDir(), "arguments")
	login := filepath.Join(t.TempDir(), "login-shell")
	if e = os.WriteFile(login, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> "+shell.Quote(capture)+"\nexec /bin/sleep 60\n"), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("SHELL", login)
	s := &CheckpointService{store: store, data: data, terms: recovery.t, inbox: &InboxService{looked: true}, automaticExecutable: func() (string, error) { return helper, nil }, automaticClaude: func() (string, string, error) { return claude, "2.1.318 (Claude Code)", nil }}
	return s, task, capture, helper
}
func TestAutomaticCheckpointReviewedLaunchIsExplicitImmutableAndOnce(t *testing.T) {
	s, task, capture, _ := automaticServiceFixture(t)
	review, e := s.ReviewAutomatic(task.ID)
	if e != nil {
		t.Fatal(e)
	}
	if review.Prompt != task.Prompt || review.Model != task.Model || review.Token == "" || review.ClaudeVersion == "" {
		t.Fatalf("review=%+v", review)
	}
	if s.terms.ws.Running() {
		t.Fatal("review started terminal")
	}
	status, e := s.AutomaticStatus(task.ID)
	if e != nil || status.Status.Phase != "off" {
		t.Fatalf("review created grant: %+v %v", status, e)
	}
	review.Prompt = "tampered client prompt"
	review.Model = "tampered-model"
	if _, e = s.StartAutomatic(task.ID, review.Token); e != nil {
		t.Fatal(e)
	}
	args := readResumeArgs(t, capture)
	if !strings.Contains(args, task.Prompt) || !strings.Contains(args, task.Model) || strings.Contains(args, "tampered") || !strings.Contains(args, "--settings") || !strings.Contains(args, "--session-id") {
		t.Fatalf("wrong reviewed launch: %s", args)
	}
	status, e = s.AutomaticStatus(task.ID)
	if e != nil || status.Status.Phase != "waiting" || status.Status.SessionID == "" {
		t.Fatalf("launch status=%+v %v", status, e)
	}
	if _, e = s.StartAutomatic(task.ID, review.Token); e == nil {
		t.Fatal("replayed review accepted")
	}
	if _, e = s.ReviewAutomatic(task.ID); e == nil {
		t.Fatal("live worktree accepted for second launch")
	}
	if e = s.RevokeAutomatic(task.ID); e == nil {
		t.Fatal("live grant revoked")
	}
	if _, e = s.Save(task.ID); e == nil {
		t.Fatal("manual capture accepted while terminal alive")
	}
}
func TestAutomaticCheckpointRefusesStaleReviewAndConsumesToken(t *testing.T) {
	for _, which := range []string{"task", "head", "helper", "claude", "expired", "cancelled", "identity", "configuration"} {
		t.Run(which, func(t *testing.T) {
			s, task, _, helper := automaticServiceFixture(t)
			review, e := s.ReviewAutomatic(task.ID)
			if e != nil {
				t.Fatal(e)
			}
			id := task.ID
			switch which {
			case "task":
				next := task
				next.Prompt = "newly reviewed prompt"
				if _, e = s.store.UpdateLaunch(id, tasks.LaunchRevision(task), next); e != nil {
					t.Fatal(e)
				}
			case "head":
				if out, e := exec.Command("git", "-C", task.Worktree, "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--allow-empty", "-m", "Changed after review").CombinedOutput(); e != nil {
					t.Fatal(e, string(out))
				}
			case "helper":
				if e = os.WriteFile(helper, []byte("#!/bin/sh\nprintf changed"), 0700); e != nil {
					t.Fatal(e)
				}
			case "claude":
				p, _, _ := s.automaticClaude()
				if e = os.WriteFile(p, []byte("#!/bin/sh\nprintf changed"), 0700); e != nil {
					t.Fatal(e)
				}
			case "expired":
				s.automaticNow = func() time.Time { return review.Expires.Add(time.Second) }
			case "cancelled":
				s.CancelAutomaticReview(review.Token)
			case "identity":
				id = "other-task"
			case "configuration":
				dir := filepath.Join(task.Worktree, ".claude")
				if e = os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"disableAllHooks":true}`), 0600); e != nil {
					t.Fatal(e)
				}
			}
			if _, e = s.StartAutomatic(id, review.Token); e == nil {
				t.Fatal("changed review accepted")
			}
			if _, e = s.StartAutomatic(task.ID, review.Token); e == nil {
				t.Fatal("failed token remained reusable")
			}
			if s.terms.ws.Running() {
				t.Fatal("failed confirmation created workspace")
			}
			status, e := s.AutomaticStatus(task.ID)
			if e != nil || status.Status.Phase != "off" {
				t.Fatalf("failed review created grant: %+v %v", status, e)
			}
		})
	}
}
func TestAutomaticCheckpointUnsupportedAndUnknownInventory(t *testing.T) {
	for _, which := range []string{"codex", "copilot", "inventory", "old-helper"} {
		t.Run(which, func(t *testing.T) {
			s, task, _, helper := automaticServiceFixture(t)
			if which == "codex" || which == "copilot" {
				next := task
				next.Agent = which
				if _, e := s.store.UpdateLaunch(task.ID, tasks.LaunchRevision(task), next); e != nil {
					t.Fatal(e)
				}
				status, e := s.AutomaticStatus(task.ID)
				if e != nil || status.Supported {
					t.Fatalf("wrong support=%+v %v", status, e)
				}
			}
			if which == "inventory" {
				s.inbox = nil
			}
			if which == "old-helper" {
				if e := os.WriteFile(helper, []byte("#!/bin/sh\nprintf 'old hive\\n'"), 0700); e != nil {
					t.Fatal(e)
				}
			}
			if _, e := s.ReviewAutomatic(task.ID); e == nil {
				t.Fatalf("%s accepted", which)
			}
			if s.terms.ws.Running() {
				t.Fatal("failed review created workspace")
			}
		})
	}
}
