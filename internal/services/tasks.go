package services

import (
	"fmt"
	"os"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// TaskService is the Work view's tasks: work in worktrees of its own, and how
// each one's agent is doing.
type TaskService struct {
	store      *tasks.Store
	inbox      *InboxService
	terms      *TerminalService
	reviewIdle func(string) error
}

func NewTaskService(hub *overview.Hub, inbox *InboxService, terms *TerminalService, reviews *ReviewService) *TaskService {
	return &TaskService{store: tasks.Open(hub.Paths.Data), inbox: inbox, terms: terms, reviewIdle: func(id string) error {
		if reviews == nil || reviews.reviews == nil {
			return fmt.Errorf("cannot verify task reviews")
		}
		rows, err := reviews.reviews.ForChecked("task:" + id)
		if err != nil {
			return fmt.Errorf("cannot verify task reviews: %w", err)
		}
		for _, row := range rows {
			if row.Status == "running" || row.Status == "unknown" {
				return fmt.Errorf("task review %s is %s; archiving requires a finished saved run. Inspect its run in Tools and resolve its status before retrying", row.RunID, row.Status)
			}
		}
		return nil
	}}
}

// TaskView is a task with its agent's state: the running session whose
// directory is the task's worktree.
type TaskView struct {
	tasks.Task
	Live        string `json:"live"` // working, idle, permission, or stopped
	Why         string `json:"why"`
	Activity    string `json:"activity"`
	CheckReady  bool   `json:"checkReady"`
	CheckReason string `json:"checkReason"`
}

func (s *TaskService) List() ([]TaskView, error) {
	ts, err := s.store.List()
	if err != nil {
		return nil, err
	}
	running := s.inbox.Get()
	var out []TaskView
	for _, t := range ts {
		v := TaskView{Task: t, Live: "stopped"}
		for _, it := range running {
			if it.Project == t.Worktree {
				v.Live, v.Why, v.Activity = string(it.State), it.Why, it.Activity
				break
			}
		}
		if t.State == tasks.Active {
			command, e := s.store.RequiredCommand(t.ID)
			if e != nil {
				v.CheckReason = e.Error()
			} else if checks, e := s.store.Checks(t.ID, command); e != nil {
				v.CheckReason = e.Error()
			} else {
				v.CheckReady = checks.Ready
				v.CheckReason = checks.Reason
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// Start makes a task in the repository dir is in. The window opens its
// agent in the worktree (the Terminals service), with the prompt.
func (s *TaskService) Start(dir, agentID, prompt string) (tasks.Task, error) {
	home, _ := os.UserHomeDir()
	d, err := launch.ResolveDir(dir, home)
	if err != nil {
		return tasks.Task{}, err
	}
	return s.store.Start(d, agentID, prompt, "")
}

func (s *TaskService) Diff(id string) (tasks.Diff, error)   { return s.store.Diff(id) }
func (s *TaskService) Losses(id string) (tasks.Loss, error) { return s.store.Losses(id) }

// Merge merges the task as the user saw it: seen is the diff's tip.
func (s *TaskService) Merge(id, seen string) (tasks.Result, error) {
	t, err := s.store.Get(id)
	if err != nil {
		return tasks.Result{}, err
	}
	if s.inbox != nil {
		if err := workingIn(s.inbox.Get(), t.Worktree); err != nil {
			return tasks.Result{}, err
		}
	}
	return s.store.Merge(id, seen)
}

// Discard discards it as the user saw it: fingerprint is Losses'. Not while
// its agent works: it could write between the check and the removal.
func (s *TaskService) Discard(id, fingerprint string) error {
	t, err := s.store.Get(id)
	if err != nil {
		return err
	}
	if s.inbox != nil {
		if err := workingIn(s.inbox.Get(), t.Worktree); err != nil {
			return err
		}
	}
	return s.store.Discard(id, fingerprint)
}

// workingIn refuses when an agent in dir is working or asking permission.
func workingIn(items []attention.Item, dir string) error {
	for _, it := range items {
		if it.Project == dir && (it.State == attention.Working || it.State == attention.Permission) {
			return fmt.Errorf("its %s agent is still %s; stop it or let it finish, then look again", it.Agent, it.State)
		}
	}
	return nil
}

func (s *TaskService) RecordWorkflow(id, kind, text string) (tasks.Task, error) {
	return s.store.RecordWorkflow(id, kind, text)
}

func (s *TaskService) Get(id string) (tasks.Task, error) { return s.store.Get(id) }

// SetArchived is an explicit reversible local-record action, never a cleanup.
func (s *TaskService) SetArchived(id string, archived bool) (tasks.Task, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	return s.store.SetArchived(id, archived, func(t tasks.Task) error {
		if err := stoppedTaskWorktree(s.terms, s.inbox, t.Worktree); err != nil {
			return err
		}
		if s.reviewIdle == nil {
			return fmt.Errorf("cannot verify task reviews")
		}
		return s.reviewIdle(t.ID)
	})
}
