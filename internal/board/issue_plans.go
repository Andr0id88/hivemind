package board

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

func (e *Engine) dispatchLock() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(e.path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(e.path+".dispatch.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another dispatch is in progress; retry shortly")
	}
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
func itemMap(items []Item) map[string]Item {
	m := map[string]Item{}
	for _, it := range items {
		m[it.ID] = it
	}
	return m
}
func dependencyReason(it Item, items map[string]Item) string {
	for _, id := range it.Dependencies {
		dep, ok := items[id]
		if !ok {
			return "Missing prerequisite " + id
		}
		if dep.State == Failed {
			return "Prerequisite failed: " + id
		}
		if dep.State == Done && dep.Note != "merged" {
			return "Prerequisite was not integrated: " + id
		}
		if dep.State != Done {
			return "Waiting for prerequisite integration: " + id
		}
	}
	return ""
}
func requireDependencies(dependencies []string, items []Item) error {
	m := itemMap(items)
	for _, id := range dependencies {
		if _, ok := m[id]; !ok {
			return fmt.Errorf("missing prerequisite %s", id)
		}
	}
	return nil
}
func validateDependencies(items []Item) error {
	m := itemMap(items)
	visiting, visited := map[string]bool{}, map[string]bool{}
	var walk func(string) error
	walk = func(id string) error {
		if visiting[id] {
			return errors.New("dependency cycle: a task cannot depend on itself or its successors")
		}
		if visited[id] {
			return nil
		}
		visiting[id] = true
		for _, dep := range m[id].Dependencies {
			if _, ok := m[dep]; !ok {
				continue
			}
			if err := walk(dep); err != nil {
				return err
			}
		}
		visiting[id] = false
		visited[id] = true
		return nil
	}
	for _, it := range items {
		if err := walk(it.ID); err != nil {
			return err
		}
	}
	return nil
}

// AddIssue keeps imported work held even when the existing queue is running.
// Releasing or starting it is a separate deliberate action.
func (e *Engine) AddIssue(it Item) (Item, error) {
	if strings.TrimSpace(it.Prompt) == "" || it.Repo == "" || it.IssueURL == "" || it.Agent == "" {
		return Item{}, errors.New("issue work needs a brief, repository, issue and agent")
	}
	var id [6]byte
	rand.Read(id[:])
	it.ID = hex.EncodeToString(id[:])
	it.State = Queued
	it.Pinned = true
	it.Held = true
	it.Created = e.deps.Now()
	it.Updated = it.Created
	err := e.change(func(b *Board) error {
		for _, existing := range b.Items {
			if strings.EqualFold(existing.IssueURL, it.IssueURL) && existing.State != Done && existing.State != Failed {
				return errors.New("issue already has queued or running work")
			}
		}
		if err := requireDependencies(it.Dependencies, b.Items); err != nil {
			return err
		}
		all := append(append([]Item{}, b.Items...), it)
		if err := validateDependencies(all); err != nil {
			return err
		}
		b.Items = all
		return nil
	})
	return it, err
}
func (e *Engine) SetDependencies(id string, dependencies []string) error {
	return e.change(func(b *Board) error {
		if err := requireDependencies(dependencies, b.Items); err != nil {
			return err
		}
		found := false
		for i := range b.Items {
			if b.Items[i].ID == id {
				if b.Items[i].State != Queued {
					return errors.New("only queued dependencies can be edited")
				}
				b.Items[i].Dependencies = append([]string{}, dependencies...)
				b.Items[i].Updated = e.deps.Now()
				found = true
			}
		}
		if !found {
			return errors.New("queued item not found")
		}
		return validateDependencies(b.Items)
	})
}
func (e *Engine) Release(id string) error {
	return e.change(func(b *Board) error {
		for i := range b.Items {
			if b.Items[i].ID == id && b.Items[i].State == Queued {
				b.Items[i].Held = false
				b.Items[i].Note = ""
				b.Items[i].Updated = e.deps.Now()
				return nil
			}
		}
		return errors.New("queued item not found")
	})
}
func (e *Engine) startItem(it Item) (string, error) {
	if e.deps.StartItem != nil {
		return e.deps.StartItem(it)
	}
	return e.deps.StartTask(it.Repo, it.Agent, it.Prompt)
}

// StartQueued runs just this item, respecting the same reservations as Tick,
// without changing the board's paused setting or releasing any other item.
func (e *Engine) StartQueued(id string) (Item, error) {
	unlock, err := e.dispatchLock()
	if err != nil {
		return Item{}, err
	}
	defer unlock()
	var selected Item
	err = e.change(func(b *Board) error {
		busy := 0
		for _, it := range b.Items {
			if it.State == Running || it.State == starting || it.State == InReview {
				busy++
			}
		}
		if busy >= b.Concurrency {
			return errors.New("concurrency limit reached; leave this item queued until a slot is free")
		}
		for i := range b.Items {
			it := &b.Items[i]
			if it.ID != id {
				continue
			}
			if it.State != Queued {
				return errors.New("item is no longer queued")
			}
			if why := dependencyReason(*it, itemMap(b.Items)); why != "" {
				return errors.New(why)
			}
			selected = *it
			it.State = starting
			it.Held = false
			it.Updated = e.deps.Now()
			return nil
		}
		return errors.New("queued item not found")
	})
	if err != nil {
		return Item{}, err
	}
	taskID, startErr := e.startItem(selected)
	selected.TaskID = taskID
	selected.LaunchFailed = startErr != nil && taskID != ""
	selected.State = Running
	selected.Held = false
	if startErr != nil {
		selected.Note = startErr.Error()
		if taskID == "" {
			selected.State = Failed
		}
	}
	err = e.change(func(b *Board) error {
		for i := range b.Items {
			it := &b.Items[i]
			if it.ID != id {
				continue
			}
			it.TaskID = taskID
			it.LaunchFailed = selected.LaunchFailed
			it.Updated = e.deps.Now()
			if startErr == nil {
				it.State = Running
				it.Note = ""
			} else if taskID != "" {
				it.State = Running
				it.Note = "Task exists but its agent did not start: " + startErr.Error()
			} else {
				it.State = Failed
				it.Note = startErr.Error()
			}
			selected = *it
			return nil
		}
		return errors.New("started item disappeared")
	})
	if err != nil {
		return selected, fmt.Errorf("start returned task %s but queue state could not be saved: %w", taskID, err)
	}
	return selected, nil
}

// RetryPreparation only requeues a failed item that has no task. A partial
// launch keeps its task and must resume that task instead of making another.
func (e *Engine) RetryPreparation(id string) error {
	return e.change(func(b *Board) error {
		for i := range b.Items {
			it := &b.Items[i]
			if it.ID == id {
				if it.State != Failed || it.TaskID != "" {
					return errors.New("resume the existing task instead of preparing it again")
				}
				it.State = Queued
				it.Held = true
				it.Note = ""
				it.Updated = e.deps.Now()
				return nil
			}
		}
		return errors.New("failed item not found")
	})
}
func (e *Engine) RelinkReview(id, run string) error {
	return e.change(func(b *Board) error {
		for i := range b.Items {
			it := &b.Items[i]
			if it.ID == id {
				if !it.ReviewStarting {
					return errors.New("review reservation is no longer unresolved")
				}
				it.ReviewStarting = false
				it.ReviewRun = run
				it.State = InReview
				it.Note = "Linked to the saved review selected by you"
				it.Updated = e.deps.Now()
				return nil
			}
		}
		return errors.New("queue item not found")
	})
}

// ResolveUnstartedReview requires authoritative inspection while dispatch is
// excluded. It never schedules another review or treats legacy absence as proof.
func (e *Engine) ResolveUnstartedReview(id string, inspect func(Item) error) error {
	unlock, err := e.dispatchLock()
	if err != nil {
		return err
	}
	defer unlock()
	return e.change(func(b *Board) error {
		for i := range b.Items {
			it := &b.Items[i]
			if it.ID != id {
				continue
			}
			if !it.ReviewStarting || it.ReviewAttempt == "" {
				return errors.New("review attempt is unknown; keep its reservation and inspect the run")
			}
			if err := inspect(*it); err != nil {
				return err
			}
			it.ReviewStarting = false
			it.State = AwaitChecks
			it.Note = "Inspected recovery: no review was started; no review evidence recorded"
			it.Updated = e.deps.Now()
			return nil
		}
		return errors.New("queue item not found")
	})
}
