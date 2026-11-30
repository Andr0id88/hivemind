package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Andr0id88/hivemind/internal/publication"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

type publicationRemoteFixture struct {
	writes      int
	observation publication.Observation
}

func (f *publicationRemoteFixture) Observe(publication.Record, publication.Action, string) (publication.Observation, error) {
	return f.observation, nil
}
func (f *publicationRemoteFixture) Execute(p publication.Plan) (publication.Receipt, error) {
	f.writes++
	return publication.Receipt{SHA: p.Record.Head, Detail: "Fixture acknowledged"}, nil
}
func TestPublicationServiceDerivesIdentityAndRequiresCurrentCommittedChecks(t *testing.T) {
	repo := issueRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "Makefile"), []byte("test:\n\t@true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "Makefile"}, {"-c", "user.name=Fixture", "-c", "user.email=fixture@example.test", "-c", "commit.gpgsign=false", "commit", "-m", "fixture check"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	data := t.TempDir()
	store := tasks.Open(data)
	task, err := store.StartIssue(repo, "codex", "Fixture", "Fixture", "https://github.com/owner/repo/issues/7")
	if err != nil {
		t.Fatal(err)
	}
	s := &PublicationService{store: store}
	remote := &publicationRemoteFixture{observation: publication.Observation{Repository: "owner/repo", PushURL: "https://github.com/owner/repo.git", IssueState: "open"}}
	s.engine = publication.Engine{Dir: filepath.Join(data, "publications"), Local: s.snapshot, Remote: remote}
	if _, err = s.Preview(task.ID, "push", "", ""); err == nil {
		t.Fatal("unchecked task published")
	}
	command, err := store.RequiredCommand(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	// The committed fixture Makefile runs true, with no network or agent.
	result, err := store.RunCheck(context.Background(), task.ID, command)
	if err != nil || result.Status != "passed" {
		t.Fatal(result, err)
	}
	op, err := s.Preview(task.ID, "push", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if op.Plan.Record.Repository != "owner/repo" || op.Plan.Record.Issue != 7 || op.Plan.Record.TaskID != task.ID || remote.writes != 0 {
		t.Fatal(op, remote.writes)
	}
	if err = os.WriteFile(filepath.Join(task.Worktree, "uncommitted.txt"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Apply(op.Plan.ID); err == nil || remote.writes != 0 {
		t.Fatal("stale preview wrote", err)
	}
	result, err = store.RunCheck(context.Background(), task.ID, command)
	if err != nil || result.Status != "passed" {
		t.Fatal(result, err)
	}
	if _, err = s.Preview(task.ID, "push", "", ""); err == nil || remote.writes != 0 {
		t.Fatal("passing uncommitted check published", err)
	}
}
