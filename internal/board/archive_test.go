package board

import (
	"errors"
	"strings"
	"testing"
)

func TestArchivedTaskDoesNotReleaseMergedDependency(t *testing.T) {
	e := &Engine{}
	next, start := e.advance(Item{ID: "old", TaskID: "task", State: Running}, observed{st: TaskState{Closed: "archived"}}, true)
	if start || next.State != Done || next.Note != "archived" {
		t.Fatalf("archived task advanced incorrectly: %+v review=%v", next, start)
	}
	dependent := Item{ID: "next", Dependencies: []string{"old"}}
	if reason := dependencyReason(dependent, map[string]Item{"old": next}); reason == "" {
		t.Fatal("archived task was treated as integrated")
	}
}

func TestArchivedBoardTaskReconcilesRestoreAndLaterMerge(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	first, err := e.Add(Item{Prompt: "archive-first", Repo: "/r"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.Add(Item{Prompt: "dependent", Repo: "/r", Dependencies: []string{first.ID}}); err != nil {
		t.Fatal(err)
	}
	if err = e.SetStarted(true); err != nil {
		t.Fatal(err)
	}
	tick := func() {
		t.Helper()
		if _, err := e.Tick(); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	task := f.tasks["tarchive-first"]
	task.Live = "stopped"
	task.Closed = "archived"
	tick()
	if states(t, e)["archive-first"] != string(Done) || len(f.started) != 1 {
		t.Fatal("archive launched a dependency")
	}
	task.ReadErr = errors.New("fixture read unavailable")
	tick()
	b, _ := e.Get()
	if b.Items[0].State != Done || b.Items[0].Note != "archived" || !strings.Contains(b.Items[0].CheckReason, "fixture read unavailable") {
		t.Fatalf("failed read lost archive identity: %+v", b.Items[0])
	}
	task.ReadErr = nil
	task.Closed = ""
	task.Live = "idle"
	task.Commits = 1
	tick()
	if states(t, e)["archive-first"] != string(AwaitChecks) || len(f.started) != 1 || len(f.reviews) != 0 {
		t.Fatal("restore must observe existing task without starting work or review")
	}
	task.Closed = "merged"
	tick()
	if len(f.started) != 2 || f.started[1] != "dependent" {
		t.Fatalf("merged restored task did not release dependency: %v", f.started)
	}
	b, _ = e.Get()
	if b.Items[0].State != Done || b.Items[0].Note != "merged" {
		t.Fatalf("merged evidence not reconciled: %+v", b.Items[0])
	}
}
