package services

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/issues"
)

type fakeDraftRunner struct {
	run     hive.Run
	spec    hive.Spec
	why     string
	starts  int
	cancels int
}

func (r *fakeDraftRunner) StartWhy(s hive.Spec, why string) (hive.Run, error) {
	r.starts++
	r.spec = s
	r.why = why
	r.run = hive.Run{ID: "fake-run", Agent: s.Agent, Status: hive.Running}
	return r.run, nil
}
func (r *fakeDraftRunner) Get(id string) (hive.Run, bool) { return r.run, id == r.run.ID }
func (r *fakeDraftRunner) Cancel(id string) error {
	r.cancels++
	r.run.Status = hive.Cancelled
	return nil
}
func TestIssueDraftAgentHandoffNeverPublishes(t *testing.T) {
	dir := issueRepo(t)
	data := t.TempDir()
	runner := &fakeDraftRunner{}
	s := IssueService{drafts: issues.OpenDrafts(data), runner: runner, client: issues.Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		if program != "git" {
			t.Error("unexpected remote action", program, args)
			return nil, errors.New("unexpected remote action")
		}
		return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	}}}
	d, err := s.StartDraft(dir, "owner/repo", "codex", "Improve keyboard navigation")
	if err != nil || d.Status != "running" || runner.starts != 1 || runner.spec.Dir != dir || !strings.Contains(runner.spec.Prompt, "acceptance criteria") {
		t.Fatal(d, err, runner)
	}
	if err = s.RemoveDraft(d.ID); err == nil {
		t.Fatal("removed running draft")
	}
	runner.run.Status = hive.Done
	runner.run.Output = `{"title":"Keyboard focus","body":"## Acceptance criteria\n- Focus returns to the list."}`
	list, err := s.Drafts(dir)
	if err != nil || len(list) != 1 || list[0].Status != "ready" || list[0].Title != "Keyboard focus" {
		t.Fatal(list, err)
	}
	// Reopening the durable store preserves the handoff and resolved agent output.
	s.drafts = issues.OpenDrafts(data)
	list, err = s.Drafts("")
	if err != nil || len(list) != 1 || list[0].Body == "" {
		t.Fatal(list, err)
	}
	list, err = s.Drafts(t.TempDir())
	if err != nil || len(list) != 0 {
		t.Fatal("cross-project leak", list, err)
	}
	runner.run.Output = "Unstructured but useful findings"
	list, err = s.Drafts("")
	if err != nil || list[0].Status != "failed" || list[0].Output != runner.run.Output || list[0].Brief == "" {
		t.Fatal(list, err)
	}
	if _, err = s.StartDraft(dir, "wrong/repo", "codex", "brief"); err == nil || runner.starts != 1 {
		t.Fatal("changed remote launched an agent")
	}
	if _, err = s.StartDraft(dir, "owner/repo", "codex", strings.Repeat("x", 16001)); err == nil || runner.starts != 1 {
		t.Fatal("oversized brief launched an agent")
	}
	runner.run.Status = hive.Running
	if err = s.CancelDraft(d.ID); err != nil || runner.cancels != 1 {
		t.Fatal(err)
	}
	if err = s.RemoveDraft(d.ID); err != nil {
		t.Fatal(err)
	}
	list, err = s.Drafts("")
	if err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}
