package board

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// fake is the world the engine acts on: tasks, agents, reviews.
type fake struct {
	room     map[string]bool // agents with room; none means every agent is low
	started  []string        // prompts started, in order
	tasks    map[string]*TaskState
	reviews  map[string]string // run -> status
	startErr error
	halfFail bool // the worktree is made, the agent cannot be opened
}

func newFake() *fake {
	return &fake{room: map[string]bool{"claude": true, "codex": true}, tasks: map[string]*TaskState{}, reviews: map[string]string{}}
}

func (f *fake) deps() Deps {
	return Deps{
		Route: func(pinned, repo, prompt string) (string, bool, string) {
			if pinned != "" {
				if pinned == "not-an-agent" {
					return "", false, "not-an-agent is not installed"
				}
				return pinned, true, "pinned"
			}
			for _, a := range []string{"claude", "codex"} {
				if f.room[a] {
					return a, true, a + " has room"
				}
			}
			return "", false, "every agent is low"
		},
		StartTask: func(repo, agent, prompt string) (string, error) {
			if f.startErr != nil {
				return "", f.startErr
			}
			f.started = append(f.started, prompt)
			id := "t" + prompt
			f.tasks[id] = &TaskState{Live: "working", Author: agent}
			if f.halfFail {
				return id, errors.New("tmux: no server")
			}
			return id, nil
		},
		TaskState: func(id string) (TaskState, error) {
			t, ok := f.tasks[id]
			if !ok || t.Gone {
				return TaskState{Gone: true}, errors.New("gone")
			}
			if t.ReadErr != nil {
				return TaskState{}, t.ReadErr
			}
			return *t, nil
		},
		StartReview: func(id string) (string, error) { run := "r" + id; f.reviews[run] = "running"; return run, nil },
		ReviewState: func(run string) string { return f.reviews[run] },
		Now:         func() time.Time { return time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC) },
	}
}

func engine(t *testing.T, f *fake) *Engine {
	return New(filepath.Join(t.TempDir(), "board.json"), f.deps())
}

func states(t *testing.T, e *Engine) map[string]string {
	b, err := e.Get()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, it := range b.Items {
		out[it.Prompt] = string(it.State)
	}
	return out
}

func TestNothingRunsUntilStarted(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.Tick()
	if len(f.started) != 0 {
		t.Fatal("a queued task started before the board was started")
	}
	e.SetStarted(true)
	e.Tick()
	if len(f.started) != 1 {
		t.Errorf("started %v after Start", f.started)
	}
}

func TestConcurrencyLimit(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	for _, p := range []string{"a", "b", "c"} {
		e.Add(Item{Prompt: p, Repo: "/r"})
	}
	e.SetConcurrency(2)
	e.SetStarted(true)
	e.Tick()
	e.Tick()
	if len(f.started) != 2 || states(t, e)["c"] != string(Queued) {
		t.Errorf("started %v; the third should wait for a free slot", f.started)
	}
	// A review keeps its worker's slot until it finishes.
	f.tasks["ta"].Live, f.tasks["ta"].Commits = "idle", 1
	e.Tick()
	if st := states(t, e); st["a"] != string(InReview) || st["c"] != string(Queued) {
		t.Errorf("states = %v", st)
	}
	f.reviews["rta"] = "done"
	e.Tick()
	if states(t, e)["c"] != string(Running) {
		t.Fatal("finished review did not release slot")
	}
}

func TestFlowToReadyAndDone(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.SetStarted(true)
	e.Tick()
	// finished its turn without committing: it needs the user, no review
	f.tasks["ta"].Live = "idle"
	e.Tick()
	if st := states(t, e)["a"]; st != string(Running) {
		t.Errorf("idle without commits went to %s", st)
	}
	if b, _ := e.Get(); b.Items[0].Note == "" {
		t.Error("no note that it needs the user")
	}
	f.tasks["ta"].Commits, f.tasks["ta"].Dirty = 1, true
	e.Tick()
	if st := states(t, e)["a"]; st != string(Running) {
		t.Errorf("uncommitted work went to %s", st)
	}
	f.tasks["ta"].Dirty = false
	e.Tick()
	if st := states(t, e)["a"]; st != string(InReview) {
		t.Fatalf("committed and idle = %s, want in review", st)
	}
	f.reviews["rta"] = "done"
	e.Tick()
	if st := states(t, e)["a"]; st != string(AwaitChecks) {
		t.Errorf("review done = %s, want checks", st)
	}
	f.tasks["ta"].CheckReady = true
	e.Tick()
	if st := states(t, e)["a"]; st != string(Ready) {
		t.Errorf("verified checks = %s, want ready", st)
	}
	f.tasks["ta"].Closed = "merged"
	e.Tick()
	if st := states(t, e)["a"]; st != string(Done) {
		t.Errorf("merged = %s, want done", st)
	}
}

func TestStopsItselfWhenEveryAgentIsLow(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	f.room = map[string]bool{}
	e.SetStarted(true)
	e.Tick()
	b, _ := e.Get()
	if b.Started || b.Stopped == "" || len(f.started) != 0 {
		t.Errorf("board = %+v, started %v; want it stopped, saying why", b.Settings, f.started)
	}
	// A pinned agent is the user's choice and still runs once started.
	f2 := newFake()
	f2.room = map[string]bool{}
	e2 := engine(t, f2)
	e2.Add(Item{Prompt: "p", Repo: "/r", Agent: "codex"})
	e2.SetStarted(true)
	e2.Tick()
	if len(f2.started) != 1 {
		t.Error("a pinned task did not run")
	}
}

func TestAFailedStartIsFailedNotRetriedForever(t *testing.T) {
	f := newFake()
	f.startErr = errors.New("not a git repository")
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/nope"})
	e.SetStarted(true)
	e.Tick()
	e.Tick()
	b, _ := e.Get()
	if b.Items[0].State != Failed || b.Items[0].Note == "" {
		t.Errorf("item = %+v", b.Items[0])
	}
}

func TestOnlyQueuedItemsCanBeRemoved(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	a, _ := e.Add(Item{Prompt: "a", Repo: "/r"})
	b, _ := e.Add(Item{Prompt: "b", Repo: "/r"})
	e.SetConcurrency(1)
	e.SetStarted(true)
	e.Tick()
	if err := e.Remove(a.ID); err == nil {
		t.Error("removed a running item")
	}
	if err := e.Remove(b.ID); err != nil {
		t.Errorf("could not remove a queued item: %v", err)
	}
}

func TestNoReviewWhilePaused(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.SetStarted(true)
	e.Tick()
	e.SetStarted(false)
	f.tasks["ta"].Live, f.tasks["ta"].Commits = "idle", 1
	e.Tick()
	if len(f.reviews) != 0 {
		t.Error("a review started while the board was paused")
	}
	e.SetStarted(true)
	e.Tick()
	if len(f.reviews) != 1 {
		t.Error("the review did not start once the board was started again")
	}
}

func TestAReadErrorKeepsTheTaskAndItsSlot(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.Add(Item{Prompt: "b", Repo: "/r"})
	e.SetConcurrency(1)
	e.SetStarted(true)
	e.Tick()
	f.tasks["ta"].ReadErr = errors.New("git hiccup")
	e.Tick()
	if st := states(t, e); st["a"] != string(Running) || st["b"] != string(Queued) {
		t.Errorf("after a read error: %v; want a still running and b still waiting", st)
	}
	f.tasks["ta"].Gone = true
	e.Tick()
	if st := states(t, e)["a"]; st != string(Failed) {
		t.Errorf("a vanished task = %s, want failed", st)
	}
}

func TestPinnedItemsRunPastABlockedQueueAndBadPinsFailAlone(t *testing.T) {
	f := newFake()
	f.room = map[string]bool{}
	e := engine(t, f)
	e.Add(Item{Prompt: "auto", Repo: "/r"})
	e.Add(Item{Prompt: "ghost", Repo: "/r", Agent: "not-an-agent"})
	e.Add(Item{Prompt: "pinned", Repo: "/r", Agent: "codex"})
	e.SetConcurrency(4)
	e.SetStarted(true)
	e.Tick()
	st := states(t, e)
	if st["pinned"] != string(Running) || st["auto"] != string(Queued) || st["ghost"] != string(Failed) {
		t.Errorf("states = %v", st)
	}
	if b, _ := e.Get(); b.Started || b.Stopped == "" {
		t.Errorf("the board should stop itself for the unpinned one: %+v", b.Settings)
	}
}

func TestAHalfFailedStartKeepsItsTask(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	f.halfFail = true
	e.SetStarted(true)
	e.Tick()
	b, _ := e.Get()
	if b.Items[0].TaskID == "" || b.Items[0].State != Running || b.Items[0].Note == "" {
		t.Errorf("item = %+v; the worktree exists, the item must keep it", b.Items[0])
	}
}

func TestAnInterruptedStartIsNotRepeated(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	// as if the app died between claiming the item and saving the result
	e.change(func(b *Board) error { b.Items[0].State = starting; b.Started = true; return nil })
	e.Tick()
	if len(f.started) != 0 {
		t.Error("an item left starting was started again")
	}
	if b, _ := e.Get(); b.Items[0].State != Failed || b.Items[0].Note == "" {
		t.Errorf("item = %+v", b.Items[0])
	}
}

func TestAReviewWhoseRuntimeIsUnknownKeepsReservation(t *testing.T) {
	f := newFake()
	e := engine(t, f)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.SetStarted(true)
	e.Tick()
	f.tasks["ta"].Live, f.tasks["ta"].Commits = "idle", 1
	e.Tick()
	f.reviews["rta"] = "unknown"
	e.Tick()
	if st := states(t, e)["a"]; st != string(InReview) {
		t.Errorf("review with an unknown run = %s, want retained review", st)
	}
}

// A pause that lands while a tick is routing wins: the start that tick
// decided on before the pause is not claimed.
func TestAPauseDuringRoutingStartsNothing(t *testing.T) {
	f := newFake()
	d := f.deps()
	var e *Engine
	route := d.Route
	d.Route = func(pinned, repo, prompt string) (string, bool, string) {
		e.SetStarted(false) // the user pauses while the agent is being chosen
		return route(pinned, repo, prompt)
	}
	e = New(filepath.Join(t.TempDir(), "board.json"), d)
	e.Add(Item{Prompt: "a", Repo: "/r"})
	e.SetStarted(true)
	e.Tick()
	if len(f.started) != 0 || states(t, e)["a"] != string(Queued) {
		t.Errorf("started %v after a pause; state %v", f.started, states(t, e))
	}
}
