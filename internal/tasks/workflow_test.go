package tasks

import (
	"os"
	"strings"
	"testing"
)

func TestWorkflowRecordsAndLaunchChoicesPersistWithoutCheckEvidence(t *testing.T) {
	r, s := repo(t), open(t)
	task, err := s.Start(r, "codex", "Original task", "Fixture")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"guidance", "cancellation-request", "completion"} {
		if _, err := s.RecordWorkflow(task.ID, kind, "User record for "+kind); err != nil {
			t.Fatal(err)
		}
	}
	next := task
	next.Agent = "claude"
	next.Model = "fixture-model"
	next.Prompt = "Reviewed handoff"
	if _, err := s.UpdateLaunch(task.ID, LaunchRevision(task), next); err != nil {
		t.Fatal(err)
	}
	reopened := Open(s.dir)
	stored, err := reopened.Get(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Workflow) != 4 || stored.Agent != "claude" || stored.Prompt != "Reviewed handoff" || stored.Branch != task.Branch {
		t.Fatalf("reopened history: %+v", stored)
	}
	if stored.Workflow[3].Launch == nil || stored.Workflow[3].Launch.Prompt != next.Prompt {
		t.Fatal("lost reviewed launch snapshot")
	}
	checks, err := reopened.Checks(task.ID, "true")
	if err != nil || checks.Ready {
		t.Fatalf("summary became check evidence: %+v %v", checks, err)
	}
	if _, err := reopened.UpdateLaunch(task.ID, LaunchRevision(task), task); err == nil {
		t.Fatal("stale launch overwrite accepted")
	}
	for _, row := range [][2]string{{"unknown", "text"}, {"guidance", " "}, {"guidance", strings.Repeat("a", 32001)}} {
		if _, err := reopened.RecordWorkflow(task.ID, row[0], row[1]); err == nil {
			t.Fatal("invalid record accepted")
		}
	}
	before, err := os.ReadFile(s.file())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.file(), []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := reopened.RecordWorkflow(task.ID, "completion", "must not erase corrupt history"); err == nil {
		t.Fatal("corrupt history overwritten")
	}
	raw, _ := os.ReadFile(s.file())
	if string(raw) != "damaged" {
		t.Fatal("corrupt history erased")
	}
	if err := os.WriteFile(s.file(), before, 0600); err != nil {
		t.Fatal(err)
	}
}
