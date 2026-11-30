// Package board is the task board: work queued for the agents, dispatched
// to them a few at a time, reviewed by another vendor when done, and left
// ready for the user to merge.
//
// Each task runs as one started by hand would: in a worktree of its
// own, the agent interactive in a workspace window, asking before it acts.
// The board does the bookkeeping around that, and only while started.
package board

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type State string

const (
	Queued      State = "queued"
	Running     State = "running"
	InReview    State = "review"
	Ready       State = "ready"
	AwaitChecks State = "checks"
	Done        State = "done"
	Failed      State = "failed"
	// starting is an item claimed for a start: saved before the start, so a
	// crash in between is seen, never repeated.
	starting State = "starting"
)

type Item struct {
	CodexReasoning     string   `json:"codexReasoning,omitempty"`
	ID                 string   `json:"id"`
	Model              string   `json:"model,omitempty"`
	CodexPermission    string   `json:"codexPermission,omitempty"`
	PermissionRevision string   `json:"permissionRevision,omitempty"`
	BaseBranch         string   `json:"baseBranch,omitempty"`
	IssueURL           string   `json:"issueUrl,omitempty"`
	Title              string   `json:"title,omitempty"`
	Dependencies       []string `json:"dependencies,omitempty"`
	Held               bool     `json:"held,omitempty"`
	LaunchFailed       bool     `json:"launchFailed,omitempty"`
	Prompt             string   `json:"prompt"`
	Repo               string   `json:"repo"`
	Agent              string   `json:"agent"` // the agent it runs as: pinned when queued, else the router's pick
	Pinned             bool     `json:"pinned"`
	State              State    `json:"state"`
	TaskID             string   `json:"taskId,omitempty"`
	ReviewRun          string   `json:"reviewRun,omitempty"`
	// ReviewStarting is set, and saved, before a review is started.
	ReviewStarting bool      `json:"reviewStarting,omitempty"`
	ReviewAttempt  string    `json:"reviewAttempt,omitempty"`
	Note           string    `json:"note,omitempty"`
	CheckReason    string    `json:"checkReason,omitempty"`
	Created        time.Time `json:"created"`
	Updated        time.Time `json:"updated"`
}

type Settings struct {
	Started     bool   `json:"started"`
	Concurrency int    `json:"concurrency"`
	Stopped     string `json:"stopped,omitempty"` // why the board stopped itself
}

type Board struct {
	Settings
	Items []Item `json:"items"`
}

// TaskState is what the board needs to know of a running task.
type TaskState struct {
	Live        string // the agent: working, idle, permission, stopped
	Author      string
	Commits     int
	Dirty       bool
	Closed      string // "merged" or "discarded" once the user has done that
	Gone        bool   // the task no longer exists
	CheckReady  bool
	CheckReason string
	ReadErr     error // for fakes: a read that fails
}

// Deps is everything the engine does to the world, so tests give it fakes.
type Deps struct {
	// Route is the agent to run a task as: the pinned one, else the router's
	// pick. ok false when no agent has room, with why.
	// Route picks the agent for an item: pinned, or the router's pick for
	// its work (repo and prompt, for the agents' track record).
	Route func(pinned, repo, prompt string) (agent string, ok bool, why string)
	// StartTask makes the task and opens its agent. A task id with an error
	// is a task that exists although its agent could not be opened.
	StartTask          func(repo, agent, prompt string) (taskID string, err error)
	StartItem          func(Item) (taskID string, err error)
	RecoverStart       func(Item) (taskID string, known bool, err error)
	TaskState          func(taskID string) (TaskState, error)
	StartReview        func(taskID string) (runID string, err error)
	StartReviewAttempt func(taskID, attempt string) (runID string, err error)
	ReviewState        func(runID string) string // running, done, failed, cancelled
	Now                func() time.Time
}

type Engine struct {
	path string
	deps Deps
	mu   sync.Mutex
}

func New(path string, d Deps) *Engine {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Engine{path: path, deps: d}
}

func (e *Engine) load() (Board, error) {
	b := Board{Settings: Settings{Concurrency: 2}}
	data, err := os.ReadFile(e.path)
	if os.IsNotExist(err) {
		return b, nil
	}
	if err != nil {
		return b, err
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return b, fmt.Errorf("%s is damaged (%v); fix or move it", e.path, err)
	}
	if b.Concurrency < 1 {
		b.Concurrency = 2
	}
	return b, nil
}

func (e *Engine) save(b Board) error {
	data, _ := json.MarshalIndent(b, "", "  ")
	if err := os.MkdirAll(filepath.Dir(e.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(e.path), ".board-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), e.path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(e.path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// lock holds the board file's lock across processes: the app's engine and
// the hive CLI both change it.
func (e *Engine) lock() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(e.path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(e.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}

func (e *Engine) change(f func(*Board) error) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, err := e.lock()
	if err != nil {
		return err
	}
	defer unlock()
	b, err := e.load()
	if err != nil {
		return err
	}
	if err := f(&b); err != nil {
		return err
	}
	return e.save(b)
}

func (e *Engine) Get() (Board, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	b, err := e.load()
	if err != nil {
		return b, err
	}
	known := itemMap(b.Items)
	for i := range b.Items {
		if b.Items[i].State == Queued {
			if why := dependencyReason(b.Items[i], known); why != "" {
				b.Items[i].Note = why
			} else if b.Items[i].Held {
				b.Items[i].Note = "Held until explicitly started or released"
			}
		}
	}
	return b, nil
}

// Add queues work. An agent named is pinned: the router does not choose.
func (e *Engine) Add(it Item) (Item, error) {
	if strings.TrimSpace(it.Prompt) == "" || strings.TrimSpace(it.Repo) == "" {
		return Item{}, errors.New("a task needs a prompt and a repository")
	}
	var id [6]byte
	rand.Read(id[:])
	it.ID, it.State, it.Pinned = hex.EncodeToString(id[:]), Queued, it.Agent != ""
	it.Created, it.Updated, it.TaskID, it.ReviewRun, it.Note = e.deps.Now(), e.deps.Now(), "", "", ""
	return it, e.change(func(b *Board) error { b.Items = append(b.Items, it); return nil })
}

// Remove takes a queued item off the board; a started one is the task's
// to merge or discard.
func (e *Engine) Remove(id string) error {
	return e.change(func(b *Board) error {
		for i, it := range b.Items {
			if it.ID == id {
				if it.State != Queued && it.State != Failed && it.State != Done {
					return errors.New("only a queued, failed or done item comes off the board; a running one is merged or discarded in Work")
				}
				b.Items = append(b.Items[:i], b.Items[i+1:]...)
				return nil
			}
		}
		return fmt.Errorf("no item %s", id)
	})
}

// SetStarted starts or pauses dispatching. Starting clears a stop reason.
func (e *Engine) SetStarted(on bool) error {
	return e.change(func(b *Board) error {
		b.Started = on
		if on {
			b.Stopped = ""
		}
		return nil
	})
}

func (e *Engine) SetConcurrency(n int) error {
	if n < 1 || n > 8 {
		return errors.New("1 to 8 at a time")
	}
	return e.change(func(b *Board) error { b.Concurrency = n; return nil })
}

// observed is what Tick read of one item's task and review, outside the lock.
type observed struct {
	st     TaskState
	err    error
	review string
}

// Tick moves every item one step on and, while started, dispatches queued
// ones into free slots. Slow work (git, tmux, routing, starting agents) is
// done outside the board's lock; a start or a review is claimed and saved
// before it is begun, so a crash never repeats one. It returns whether
// anything changed.
func (e *Engine) Tick() (bool, error) {
	unlock, err := e.dispatchLock()
	if err != nil {
		return false, err
	}
	defer unlock()
	snap, err := e.Get()
	if err != nil {
		return false, err
	}
	// 1. Observe, unlocked.
	seen := map[string]observed{}
	for _, it := range snap.Items {
		switch {
		case it.State == Running || it.State == InReview || it.State == Ready || it.State == AwaitChecks || (it.State == Done && it.Note == "archived"):
			st, err := e.deps.TaskState(it.TaskID)
			o := observed{st: st, err: err}
			if it.State == InReview && err == nil && !st.Gone {
				o.review = e.deps.ReviewState(it.ReviewRun)
			}
			seen[it.ID] = o
		}
	}
	// 2. Decide on the snapshot what moves, which reviews start, and route
	// queued items into the slots that are free.
	next := map[string]Item{}
	var reviews []string
	running := 0
	for _, it := range snap.Items {
		n, review := e.advance(it, seen[it.ID], snap.Started)
		next[it.ID] = n
		if review {
			reviews = append(reviews, it.ID) // leaving its slot for review
		}
		if n.State == Running || n.State == starting || n.State == InReview {
			running++
		}
	}
	type start struct{ id, agent string }
	var starts []start
	stop := ""
	if snap.Started {
		blocked := false // an unpinned item found no agent with room
		for _, it := range snap.Items {
			if running >= snap.Concurrency {
				break
			}
			if it.State != Queued || it.Held || (blocked && !it.Pinned) {
				continue
			}
			if why := dependencyReason(it, next); why != "" {
				n := next[it.ID]
				n.Note = why
				next[it.ID] = n
				continue
			}
			pinned := ""
			if it.Pinned {
				pinned = it.Agent
			}
			agent, ok, why := e.deps.Route(pinned, it.Repo, it.Prompt)
			switch {
			case !ok && it.Pinned:
				n := next[it.ID]
				n.State, n.Note = Failed, why // a pin that cannot run fails alone
				next[it.ID] = n
			case !ok:
				blocked, stop = true, why
			default:
				starts = append(starts, start{it.ID, agent})
				running++
			}
		}
	}
	// 3. Claim and save under the lock: only items still as they were seen.
	changed := false
	now := e.deps.Now()
	claimedStarts, claimedReviews := []start{}, []string{}
	err = e.change(func(b *Board) error {
		was := map[string]Item{}
		for _, it := range snap.Items {
			was[it.ID] = it
		}
		for i := range b.Items {
			it := &b.Items[i]
			old, ok := was[it.ID]
			if !ok || it.State != old.State || it.Updated != old.Updated {
				continue // changed by someone else since the snapshot
			}
			n := next[it.ID]
			if n.State != it.State || n.Note != it.Note || n.ReviewRun != it.ReviewRun || n.ReviewStarting != it.ReviewStarting || n.CheckReason != it.CheckReason {
				n.Updated, changed = now, true
				*it = n
			}
			for _, r := range reviews {
				if r == it.ID && it.State == Running && b.Started {
					var attempt [16]byte
					if _, err := rand.Read(attempt[:]); err != nil {
						return err
					}
					it.ReviewAttempt = hex.EncodeToString(attempt[:])
					it.ReviewStarting, it.Updated, changed = true, now, true
					claimedReviews = append(claimedReviews, r)
				}
			}
		}
		// Starts are held to the board as it is now, not as routing saw it:
		// a pause or a lower limit set meanwhile wins.
		busy := 0
		for _, it := range b.Items {
			if it.State == Running || it.State == starting || it.State == InReview {
				busy++
			}
		}
		for _, s := range starts {
			if !b.Started || busy >= b.Concurrency {
				break
			}
			for i := range b.Items {
				it := &b.Items[i]
				old, ok := was[it.ID]
				if it.ID != s.id || !ok || it.State != Queued || it.Held || dependencyReason(*it, itemMap(b.Items)) != "" || old.State != Queued || it.Updated != old.Updated {
					continue
				}
				it.State, it.Agent, it.Updated, it.Note, changed = starting, s.agent, now, "", true
				claimedStarts = append(claimedStarts, s)
				busy++
			}
		}
		if stop != "" && b.Started {
			b.Started, b.Stopped, changed = false, stop, true
		}
		return nil
	})
	if err != nil {
		return changed, err
	}
	// 4. Act on the claims, unlocked, and record each result.
	for _, s := range claimedStarts {
		var planned Item
		for _, it := range snap.Items {
			if it.ID == s.id {
				planned = it
				planned.Agent = s.agent
			}
		}
		id, err := e.startItem(planned)
		persistErr := e.change(func(b *Board) error {
			for i := range b.Items {
				it := &b.Items[i]
				if it.ID != s.id || it.State != starting {
					continue
				}
				switch {
				case err == nil:
					it.State, it.TaskID = Running, id
				case id != "":
					it.State, it.TaskID, it.Note = Running, id, "the task exists but its agent could not be opened ("+err.Error()+"); open it from Work"
				default:
					it.State, it.Note = Failed, err.Error()
				}
				it.LaunchFailed = err != nil && id != ""
				it.Updated = e.deps.Now()
			}
			return nil
		})
		if persistErr != nil {
			return true, fmt.Errorf("task start returned task %s but its queue state could not be saved: %w", id, persistErr)
		}
		changed = true
	}
	for _, r := range claimedReviews {
		var taskID string
		for _, it := range snap.Items {
			if it.ID == r {
				taskID = it.TaskID
			}
		}
		var run string
		var err error
		if e.deps.StartReviewAttempt != nil {
			current, readErr := e.Get()
			if readErr != nil {
				return true, readErr
			}
			var attempt string
			for _, item := range current.Items {
				if item.ID == r {
					attempt = item.ReviewAttempt
				}
			}
			run, err = e.deps.StartReviewAttempt(taskID, attempt)
		} else {
			run, err = e.deps.StartReview(taskID)
		}
		persistErr := e.change(func(b *Board) error {
			for i := range b.Items {
				it := &b.Items[i]
				if it.ID != r || !it.ReviewStarting {
					continue
				}
				it.ReviewStarting = false
				if err != nil && run == "" {
					it.State, it.Note = AwaitChecks, "not reviewed: "+err.Error()
				} else {
					it.State, it.ReviewRun, it.Note = InReview, run, ""
					if err != nil {
						it.Note = "Review started, but saving its metadata failed: " + err.Error()
					}
				}
				it.Updated = e.deps.Now()
			}
			return nil
		})
		if persistErr != nil {
			return true, fmt.Errorf("review start returned run %s but its queue state could not be saved: %w", run, persistErr)
		}
		changed = true
	}
	return changed, nil
}

// advance is one item's next state from what was observed; review says a
// review should start (only while the board is started).
func (e *Engine) advance(it Item, o observed, started bool) (Item, bool) {
	switch {
	case it.State == starting:
		if it.IssueURL != "" {
			if e.deps.RecoverStart != nil {
				id, known, err := e.deps.RecoverStart(it)
				if err != nil {
					it.Note = "Cannot reconcile interrupted launch: " + err.Error()
					return it, false
				}
				if id != "" {
					it.TaskID = id
					it.State = Running
					it.Note = "Recovered existing task after interrupted launch; inspect its agent"
					return it, false
				}
				if known {
					it.State = Failed
					it.Note = "Preparation was interrupted before a task was recorded; retry preparation"
					return it, false
				}
			}
			it.Note = "Launch outcome unknown; reservation retained until its task can be reconciled"
			return it, false
		}
		it.State, it.Note = Failed, "interrupted while starting; see Work for a worktree it may have made"
		return it, false
	case it.ReviewStarting:
		it.Note = "Review start outcome unknown; its concurrency reservation is retained. Inspect saved reviews before continuing"
		return it, false
	}
	// Archived records remain linked to retained tasks. Re-show a restored task
	// without launching an agent or review; later genuine merge evidence must
	// still release dependencies. Other terminal outcomes stay terminal.
	if it.State == Done && it.Note == "archived" {
		if o.err != nil {
			it.CheckReason = "Cannot reconcile archived task: " + o.err.Error()
			return it, false
		}
		it.CheckReason = ""
		if !o.st.Gone && o.st.Closed == "archived" {
			return it, false
		}
		it.State, it.Note = AwaitChecks, "Restored task; no agent or review started"
	}
	switch it.State {
	case Running, InReview, Ready, AwaitChecks:
	default:
		return it, false
	}
	switch {
	case o.st.Gone:
		it.State, it.Note = Failed, "the task is gone"
		return it, false
	case o.err != nil:
		if it.State == Ready {
			it.State = AwaitChecks
			it.CheckReason = "Cannot revalidate required checks: " + o.err.Error()
		}
		it.Note = "cannot read the task now: " + o.err.Error() // kept, and its slot with it
		return it, false
	case o.st.Closed != "":
		it.State, it.Note = Done, o.st.Closed
		return it, false
	}
	st := o.st
	switch it.State {
	case Running:
		switch {
		case st.Live == "idle" && st.Commits > 0 && !st.Dirty:
			if started {
				return it, true
			}
			it.Note = "finished: the review starts when the board is started"
		case st.Live == "idle" && st.Dirty:
			it.Note = "finished its turn with uncommitted work: it needs you to have it commit"
		case st.Live == "idle":
			it.Note = "finished its turn without committing anything: it needs you"
		case st.Live == "permission":
			it.Note = "asking permission: it needs you"
		case st.Live == "stopped":
			it.Note = "no agent running in its worktree"
		default:
			it.Note = ""
		}
	case InReview:
		switch o.review {
		case "done":
			it.State, it.Note = AwaitChecks, ""
		case "failed", "cancelled":
			it.State, it.Note = AwaitChecks, "the review did not finish"
		case "running":
		default:
			it.Note = "Review runtime is unknown; its concurrency reservation is retained. Inspect the saved run in Tools"
		}
	}
	if it.State == Ready || it.State == AwaitChecks {
		if st.CheckReady {
			it.State = Ready
			it.CheckReason = ""
		} else {
			it.State = AwaitChecks
			it.CheckReason = st.CheckReason
			if it.CheckReason == "" {
				it.CheckReason = "Required checks have not passed"
			}
		}
	}
	return it, false
}
