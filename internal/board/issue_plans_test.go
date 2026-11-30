package board

import (
	"os"
	"strings"
	"testing"
)

func planned(prompt, url string) Item {
	return Item{Prompt: prompt, Title: prompt, Repo: "/fixture", Agent: "codex", Model: "fixture-model", IssueURL: url}
}
func TestImportedIssuesStayHeldAndImmediateStartSharesBound(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.SetConcurrency(1)
	e.SetStarted(true)
	a, err := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	if err != nil {
		t.Fatal(err)
	}
	e.Tick()
	if len(f.started) != 0 {
		t.Fatal("import dispatched automatically")
	}
	e.SetStarted(false)
	running, err := e.StartQueued(a.ID)
	if err != nil || running.TaskID != "ta" {
		t.Fatalf("explicit start %+v %v", running, err)
	}
	b, _ := e.AddIssue(planned("b", "https://github.com/fixture/repo/issues/2"))
	if _, err := e.StartQueued(b.ID); err == nil {
		t.Fatal("immediate start ignored shared bound")
	}
	snap, _ := e.Get()
	if snap.Started {
		t.Fatal("explicit start enabled global dispatch")
	}
	e.Release(b.ID)
	e.Tick()
	if len(f.started) != 1 {
		t.Fatal("release enabled paused board")
	}
	f.tasks["ta"].Closed = "merged"
	e.SetStarted(true)
	e.Tick()
	if len(f.started) != 2 {
		t.Fatal("queued work did not reuse free slot")
	}
}
func TestIssueDependenciesWaitForIntegrationAndRejectCycles(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	a, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	bplan := planned("b", "https://github.com/fixture/repo/issues/2")
	bplan.Dependencies = []string{a.ID}
	b, _ := e.AddIssue(bplan)
	if err := e.SetDependencies(a.ID, []string{b.ID}); err == nil {
		t.Fatal("cycle accepted")
	}
	if _, err := e.StartQueued(b.ID); err == nil {
		t.Fatal("dependent launched early")
	}
	e.StartQueued(a.ID)
	f.tasks["ta"].CheckReady = true
	f.tasks["ta"].Live = "idle"
	f.tasks["ta"].Commits = 1
	if _, err := e.StartQueued(b.ID); err == nil {
		t.Fatal("passing checks substituted for integration")
	}
	f.tasks["ta"].Closed = "merged"
	e.Tick()
	if _, err := e.StartQueued(b.ID); err != nil {
		t.Fatal(err)
	}
}
func TestMissingFailedAndDiscardedPrerequisitesRemainVisible(t *testing.T) {
	for _, state := range []State{Failed, Done} {
		reason := dependencyReason(Item{Dependencies: []string{"a"}}, map[string]Item{"a": {ID: "a", State: state, Note: "discarded"}})
		if reason == "" {
			t.Fatal("failed or discarded dependency allowed")
		}
	}
	if reason := dependencyReason(Item{Dependencies: []string{"gone"}}, nil); !strings.Contains(reason, "Missing") {
		t.Fatal(reason)
	}
}
func TestIssueMetadataAndPartialLaunchFailureSurviveRestart(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	var seen Item
	e.deps.StartItem = func(it Item) (string, error) {
		seen = it
		return "task-existing", assertionError("fixture launcher failed")
	}
	a, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	result, err := e.StartQueued(a.ID)
	if err != nil || result.TaskID != "task-existing" || result.State != Running || !strings.Contains(result.Note, "did not start") {
		t.Fatalf("partial result %+v %v", result, err)
	}
	reopened, _ := New(e.path, f.deps()).Get()
	if reopened.Items[0].TaskID != result.TaskID || seen.Model != "fixture-model" || seen.IssueURL != a.IssueURL {
		t.Fatal("launch metadata or task identity lost")
	}
}

type assertionError string

func (e assertionError) Error() string { return string(e) }
func TestFailedPreparationHasActionableRetryWithoutTaskDuplication(t *testing.T) {
	f := newFake()
	f.startErr = assertionError("fixture worktree failure")
	e := engine(t, f)
	item, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	result, err := e.StartQueued(item.ID)
	if err != nil || result.State != Failed || result.TaskID != "" || result.Note != "fixture worktree failure" {
		t.Fatalf("failure %+v %v", result, err)
	}
	if err := e.RetryPreparation(item.ID); err != nil {
		t.Fatal(err)
	}
	f.startErr = nil
	result, err = e.StartQueued(item.ID)
	if err != nil || result.TaskID != "ta" {
		t.Fatalf("retry %+v %v", result, err)
	}
	if err := e.RetryPreparation(item.ID); err == nil {
		t.Fatal("partial/active task was requeued")
	}
}
func TestMissingDependencyDoesNotPreventUnrelatedQueueAdd(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	a, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	next := planned("b", "https://github.com/fixture/repo/issues/2")
	next.Dependencies = []string{a.ID}
	b, _ := e.AddIssue(next)
	e.Remove(a.ID)
	snap, _ := e.Get()
	if len(snap.Items) != 1 || !strings.Contains(snap.Items[0].Note, "Missing prerequisite") {
		t.Fatalf("missing state %+v", snap)
	}
	if _, err := e.AddIssue(planned("c", "https://github.com/fixture/repo/issues/3")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.StartQueued(b.ID); err == nil {
		t.Fatal("missing prerequisite started")
	}
}
func TestReadyRevokesStaleChecksWithoutLosingReviewFailure(t *testing.T) {
	e := engine(t, newFake())
	item := Item{ID: "item", State: InReview, Note: ""}
	item, _ = e.advance(item, observed{st: TaskState{}, review: "failed"}, false)
	if item.State != AwaitChecks || item.Note != "the review did not finish" || item.CheckReason == "" {
		t.Fatalf("failed review %+v", item)
	}
	item, _ = e.advance(item, observed{st: TaskState{CheckReady: true}}, false)
	if item.State != Ready || item.CheckReason != "" || item.Note != "the review did not finish" {
		t.Fatalf("passed check %+v", item)
	}
	item, _ = e.advance(item, observed{st: TaskState{CheckReason: "Code changed"}}, false)
	if item.State != AwaitChecks || item.CheckReason != "Code changed" {
		t.Fatalf("stale %+v", item)
	}
}
func TestInterruptedIssueStartReconcilesWithoutFreeingSlotOrRelaunch(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.SetConcurrency(1)
	a, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	b, _ := e.AddIssue(planned("b", "https://github.com/fixture/repo/issues/2"))
	e.change(func(board *Board) error { board.Items[0].State = starting; return nil })
	e.deps.RecoverStart = func(Item) (string, bool, error) { return "", false, assertionError("lookup unavailable") }
	e.Tick()
	if _, err := e.StartQueued(b.ID); err == nil {
		t.Fatal("unknown launch freed slot")
	}
	e.deps.RecoverStart = func(Item) (string, bool, error) { return "existing-task", true, nil }
	e.Tick()
	snap, _ := e.Get()
	if snap.Items[0].TaskID != "existing-task" || snap.Items[0].State != Running || len(f.started) != 0 {
		t.Fatalf("recovery %+v", snap)
	}
	if err := e.RetryPreparation(a.ID); err == nil {
		t.Fatal("recovered task would be duplicated")
	}
}
func TestLaunchSaveFailureReturnsIdentityAndCanReconcile(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	a, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	e.deps.StartItem = func(Item) (string, error) {
		if err := os.Rename(e.path, e.path+".saved"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(e.path, 0700); err != nil {
			t.Fatal(err)
		}
		return "recorded-task", nil
	}
	result, err := e.StartQueued(a.ID)
	if err == nil || result.TaskID != "recorded-task" || result.LaunchFailed || !strings.Contains(err.Error(), "recorded-task") {
		t.Fatalf("save failure %+v %v", result, err)
	}
	os.Remove(e.path)
	os.Rename(e.path+".saved", e.path)
	e.deps.RecoverStart = func(Item) (string, bool, error) { return "recorded-task", true, nil }
	e.Tick()
	snap, _ := e.Get()
	if snap.Items[0].TaskID != "recorded-task" {
		t.Fatal("task was not recovered")
	}
}
func TestInitialReservationFailureNeverLaunches(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	a, _ := e.AddIssue(planned("a", "https://github.com/fixture/repo/issues/1"))
	os.Remove(e.path + ".lock")
	os.Mkdir(e.path+".lock", 0700)
	if _, err := e.StartQueued(a.ID); err == nil || len(f.started) != 0 {
		t.Fatalf("reservation failure launched %v %v", f.started, err)
	}
}
func TestUnknownReviewKeepsSlotUntilExplicitRelink(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	item := Item{ID: "a", State: Running, TaskID: "task", ReviewStarting: true}
	next, _ := e.advance(item, observed{}, true)
	if !next.ReviewStarting || next.State != Running {
		t.Fatal("unknown review freed slot")
	}
	e.change(func(b *Board) error { b.Items = []Item{next}; return nil })
	if err := e.RelinkReview("a", "saved-review"); err != nil {
		t.Fatal(err)
	}
	snap, _ := e.Get()
	if snap.Items[0].ReviewStarting || snap.Items[0].State != InReview || snap.Items[0].ReviewRun != "saved-review" {
		t.Fatal(snap)
	}
	stale, _ := e.advance(Item{State: Ready}, observed{err: assertionError("read failed")}, true)
	if stale.State != AwaitChecks || stale.CheckReason == "" {
		t.Fatal("unavailable checks stayed ready")
	}
}

func TestExplicitUnstartedReviewRecoveryKeepsUnknownReserved(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.change(func(b *Board) error {
		b.Items = []Item{{ID: "a", TaskID: "task", State: Running, ReviewStarting: true, ReviewAttempt: strings.Repeat("a", 32)}}
		return nil
	})
	if err := e.ResolveUnstartedReview("a", func(Item) error { return assertionError("runtime read failed") }); err == nil {
		t.Fatal("failed inspection released")
	}
	snap, _ := e.Get()
	if !snap.Items[0].ReviewStarting {
		t.Fatal("reservation lost")
	}
	if err := e.ResolveUnstartedReview("a", func(Item) error { return nil }); err != nil {
		t.Fatal(err)
	}
	snap, _ = e.Get()
	if snap.Items[0].ReviewStarting || snap.Items[0].State != AwaitChecks || snap.Items[0].ReviewRun != "" {
		t.Fatalf("invalid recovery %+v", snap.Items[0])
	}
	e.change(func(b *Board) error { b.Items[0].ReviewStarting = true; b.Items[0].ReviewAttempt = ""; return nil })
	if err := e.ResolveUnstartedReview("a", func(Item) error { t.Fatal("legacy attempt reached proof callback"); return nil }); err == nil {
		t.Fatal("legacy uncertainty released")
	}
}

func TestKnownReviewIDSurvivesMetadataFailureAndRetainsCapacity(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.SetConcurrency(1)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.SetStarted(true)
	e.Tick()
	f.tasks["ta"].Live = "idle"
	f.tasks["ta"].Commits = 1
	e.deps.StartReviewAttempt = func(taskID, attempt string) (string, error) {
		if taskID != "ta" || len(attempt) != 32 {
			t.Fatalf("invalid attempt %s %s", taskID, attempt)
		}
		snap, _ := e.Get()
		if snap.Items[0].ReviewAttempt != attempt || !snap.Items[0].ReviewStarting {
			t.Fatal("attempt not persisted before review")
		}
		f.reviews["known-run"] = "running"
		return "known-run", assertionError("review metadata save failed")
	}
	if _, err := e.Tick(); err != nil {
		t.Fatal(err)
	}
	snap, _ := e.Get()
	if snap.Items[0].State != InReview || snap.Items[0].ReviewRun != "known-run" || snap.Items[0].Note == "" {
		t.Fatalf("lost known run %+v", snap.Items[0])
	}
	e.Add(Item{Prompt: "b", Repo: "/r"})
	e.Tick()
	if len(f.started) != 1 {
		t.Fatal("active review freed concurrency slot")
	}
	f.reviews["known-run"] = "unknown"
	e.Tick()
	if len(f.started) != 1 {
		t.Fatal("unknown review freed concurrency slot")
	}
}

func TestReviewOutcomePersistenceFailureReportsKnownRunAndKeepsReservation(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.SetStarted(true)
	e.Tick()
	f.tasks["ta"].Live = "idle"
	f.tasks["ta"].Commits = 1
	var reserved []byte
	e.deps.StartReviewAttempt = func(taskID, attempt string) (string, error) {
		var err error
		reserved, err = os.ReadFile(e.path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(e.path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(e.path, 0700); err != nil {
			t.Fatal(err)
		}
		return "paid-review-id", nil
	}
	if _, err := e.Tick(); err == nil || !strings.Contains(err.Error(), "paid-review-id") {
		t.Fatalf("lost outcome identity: %v", err)
	}
	os.Remove(e.path)
	os.WriteFile(e.path, reserved, 0600)
	e.Tick()
	snap, _ := e.Get()
	if !snap.Items[0].ReviewStarting || snap.Items[0].State != Running {
		t.Fatalf("lost reservation %+v", snap.Items[0])
	}
}
