package services

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/record"
	"github.com/Andr0id88/hivemind/internal/route"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

// BoardEvent tells the window the board moved.
const BoardEvent = "board:changed"

func init() { application.RegisterEvent[struct{}](BoardEvent) }

// BoardService is the task board: it dispatches queued work into task
// worktrees, has finished work reviewed, and leaves it ready to merge.
type BoardService struct {
	terminals  *TerminalService
	engine     *board.Engine
	reviews    *ReviewService
	attemptDir string
}

func NewBoardService(hub *overview.Hub, runner *hive.Runner, inbox *InboxService, reviews *ReviewService, ws *workspace.Workspace, launchers ...*TerminalService) *BoardService {
	terminals := NewTerminalService(ws)
	if len(launchers) > 0 && launchers[0] != nil {
		terminals = launchers[0]
	}
	ts := tasks.Open(hub.Paths.Data)
	d := board.Deps{
		RecoverStart: func(item board.Item) (string, bool, error) {
			all, err := ts.List()
			if err != nil {
				return "", false, err
			}
			for _, t := range all {
				if t.BoardID == item.ID {
					return t.ID, true, nil
				}
			}
			return "", true, nil
		},
		Route: func(pinned, repo, prompt string) (string, bool, string) {
			if pinned != "" {
				if !runner.Available(pinned) {
					return "", false, pinned + " is not installed"
				}
				return pinned, true, "pinned"
			}
			ov, err := hub.Build(context.Background(), time.Now(), nil, nil)
			if err != nil {
				return "", false, err.Error()
			}
			// Quota first, the agents' track record for this kind of work
			// next to it once there is enough of it.
			all, lerr := ts.List()
			rec := record.FromTasks(all, recordSince(hub))
			d := route.PickFor(ov.Agents, boardAvailable(runner), rec, route.Work{Kind: record.Kind(prompt), Lang: record.RepoLang(repo)})
			if lerr != nil {
				d.Why += " (the track record could not be read: " + lerr.Error() + ")"
			}
			// Unknown is not empty: only a board where every agent is known to
			// be low, exhausted or missing stops.
			if d.Agent == "" || len(d.Candidates) == 0 || d.Candidates[0].Tier >= route.Low {
				return "", false, "stopped: " + d.Why
			}
			return d.Agent, true, d.Why
		},
		StartItem: func(item board.Item) (string, error) {
			taskWorktreeMu.Lock()
			defer taskWorktreeMu.Unlock()
			request := launch.Request{Kind: item.Agent, Model: item.Model, CodexReasoning: item.CodexReasoning, Dir: item.Repo, Prompt: item.Prompt, CodexPermission: item.CodexPermission, PermissionRevision: item.PermissionRevision, PermissionReviewDir: item.Repo}
			if item.PermissionRevision != "" {
				if _, err := terminals.preparePermissions(request); err != nil {
					return "", err
				}
			}
			t, err := ts.StartQueuedIssue(item.Repo, item.Agent, item.Prompt, item.Title, item.IssueURL, item.Model, item.ID, item.BaseBranch, tasks.IssueLaunch{CodexPermission: item.CodexPermission, PermissionRevision: item.PermissionRevision, CodexReasoning: item.CodexReasoning})
			if err != nil {
				return "", err
			}
			// The agent in its worktree, interactive, as a task started by hand.
			home, _ := os.UserHomeDir()
			request.Dir = t.Worktree
			request.Prompt = t.Prompt
			// Legacy board entries keep native defaults. Reviewed entries have a frozen choice.
			if item.PermissionRevision != "" {
				request, err = terminals.preparePermissions(request)
				if err != nil {
					return t.ID, err
				}
			}
			req, err := launch.Spill(request, filepath.Join(hub.Paths.Data, "prompts"))
			if err != nil {
				return t.ID, err
			}
			spec, err := launch.WithTerm(req, os.Getenv("SHELL"), home, ws.DefaultTerminal())
			if err != nil {
				return t.ID, err
			}
			// A new session starts in the home directory: a task's worktree
			// disappears when it is merged.
			if err := ws.Ensure(home); err != nil {
				return t.ID, err
			}
			return t.ID, ws.Run(workspace.Place{Where: workspace.Window, Dir: t.Worktree, Name: item.Agent, Command: shell.Join(spec.Argv)})
		},
		TaskState: func(id string) (board.TaskState, error) {
			t, err := ts.Get(id)
			if err != nil {
				return board.TaskState{Gone: strings.HasPrefix(err.Error(), "no task")}, err
			}
			st := board.TaskState{Author: t.Agent, Live: "stopped"}
			if t.State != tasks.Active {
				st.Closed = string(t.State)
				return st, nil
			}
			for _, it := range inbox.Get() {
				if it.Project == t.Worktree {
					st.Live = string(it.State)
				}
			}
			d, err := ts.Diff(id)
			if err != nil {
				return board.TaskState{}, err
			}
			st.Commits, st.Dirty = len(d.Commits), d.Dirty
			command, err := ts.RequiredCommand(id)
			if err != nil {
				st.CheckReason = err.Error()
			} else if check, err := ts.Checks(id, command); err != nil {
				st.CheckReason = err.Error()
			} else {
				st.CheckReady = check.Ready
				st.CheckReason = check.Reason
			}
			return st, nil
		},
		StartReview: func(id string) (string, error) {
			t, err := ts.Get(id)
			if err != nil {
				return "", err
			}
			c, err := reviews.ReviewerFor(t.Agent)
			if err != nil {
				return "", err
			}
			if c.Agent == "" || !c.HasRoom {
				return "", errNoReviewer(c.Why)
			}
			rv, err := reviews.ReviewTask(id, c.Agent)
			return rv.RunID, err
		},
		ReviewState: func(run string) string {
			if r, ok := runner.Get(run); ok {
				return string(r.Status)
			}
			return "unknown"
		},
	}
	attemptDir := filepath.Join(hub.Paths.Data, "board-review-attempts")
	d.StartReviewAttempt = func(taskID, attempt string) (string, error) {
		return attemptReview(attemptDir, taskID, attempt, func() (string, error) { return d.StartReview(taskID) })
	}
	return &BoardService{terminals: terminals, engine: board.New(filepath.Join(hub.Paths.Data, "board.json"), d), reviews: reviews, attemptDir: attemptDir}
}

type errNoReviewer string

func (e errNoReviewer) Error() string { return "no other agent to review it: " + string(e) }

func (s *BoardService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		t := time.NewTicker(4 * time.Second)
		defer t.Stop()
		for {
			if changed, _ := s.engine.Tick(); changed {
				if app := application.Get(); app != nil {
					app.Event.Emit(BoardEvent, struct{}{})
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

func (s *BoardService) Get() (board.Board, error) { return s.engine.Get() }

// Add queues work; agent "" lets the router choose when it runs.
func (s *BoardService) Add(prompt, repo, agentID string) (board.Item, error) {
	if agentID != "" && !slices.Contains(agent.IDs, agentID) {
		return board.Item{}, fmt.Errorf("no agent %q", agentID)
	}
	home, _ := os.UserHomeDir()
	dir, err := launch.ResolveDir(repo, home)
	if err != nil {
		return board.Item{}, err
	}
	return s.engine.Add(board.Item{Prompt: prompt, Repo: dir, Agent: agentID})
}

func (s *BoardService) Remove(id string) error     { return s.engine.Remove(id) }
func (s *BoardService) SetStarted(on bool) error   { return s.engine.SetStarted(on) }
func (s *BoardService) SetConcurrency(n int) error { return s.engine.SetConcurrency(n) }

func (s *BoardService) StartQueued(id string) (board.Item, error) { return s.engine.StartQueued(id) }
func (s *BoardService) Release(id string) error                   { return s.engine.Release(id) }
func (s *BoardService) SetDependencies(id string, dependencies []string) error {
	return s.engine.SetDependencies(id, dependencies)
}
func (s *BoardService) RetryPreparation(id string) error { return s.engine.RetryPreparation(id) }

// RelinkReview is an explicit recovery action, restricted to a saved review
// for this exact task whose current run state is known.
func (s *BoardService) RelinkReview(id, run string) error {
	if s.reviews == nil {
		return fmt.Errorf("saved review lookup unavailable")
	}
	snapshot, err := s.engine.Get()
	if err != nil {
		return err
	}
	for _, item := range snapshot.Items {
		if item.ID != id {
			continue
		}
		for _, saved := range s.reviews.ForTask(item.TaskID) {
			if saved.RunID == run {
				switch saved.Status {
				case "running", "done", "failed", "cancelled":
					return s.engine.RelinkReview(id, run)
				default:
					return fmt.Errorf("review state is unknown; keep its reservation and inspect the run")
				}
			}
		}
		return fmt.Errorf("choose a saved review belonging to this task")
	}
	return fmt.Errorf("queue item not found")
}

// boardAvailable is whether the board may route work to an agent: it is
// started in a terminal, so it must have a launch here and be installed.
func boardAvailable(runner *hive.Runner) func(string) bool {
	return func(id string) bool { return launch.Supports(id) && runner.Available(id) }
}
