package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/review"
	"github.com/Andr0id88/hivemind/internal/route"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// ReviewService has a task's change reviewed by another vendor. It never
// starts a review by itself: the window asks, naming the reviewer it showed.
type ReviewService struct {
	hub     *overview.Hub
	runner  *hive.Runner
	tasks   *tasks.Store
	reviews *review.Reviews
}

func NewReviewService(hub *overview.Hub, runner *hive.Runner) *ReviewService {
	return &ReviewService{hub: hub, runner: runner, tasks: tasks.Open(hub.Paths.Data), reviews: review.New(runner, hub.Paths.Data)}
}

// Choice is who would review, and why.
type Choice struct {
	Agent string `json:"agent"`
	Why   string `json:"why"`
	// HasRoom is false when even the best reviewer is known to be low or
	// exhausted: the board does not spend that quota unseen.
	HasRoom bool `json:"hasRoom"`
}

// ReviewerFor is the agent with the most room that is not author.
func (s *ReviewService) ReviewerFor(author string) (Choice, error) {
	ov, err := s.hub.Build(context.Background(), time.Now(), nil, nil)
	if err != nil {
		return Choice{}, err
	}
	a, why := review.Reviewer(ov.Agents, author, s.runner.Runnable)
	room := false
	var others []overview.Agent
	for _, x := range ov.Agents {
		if x.ID != author {
			others = append(others, x)
		}
	}
	if d := route.Pick(others, s.runner.Runnable); len(d.Candidates) > 0 && d.Candidates[0].Tier < route.Low {
		room = true
	}
	return Choice{Agent: a, Why: why, HasRoom: room}, nil
}

// TaskDiffText is a task's change as one text: its diff, and the names of
// files not yet added.
func TaskDiffText(d tasks.Diff) string {
	text := d.Patch
	if len(d.Untracked) > 0 {
		text += "\n# New files not yet added to git:\n" + strings.Join(d.Untracked, "\n") + "\n"
	}
	return text
}

// ReviewTask starts a review of a task's change by reviewer.
func (s *ReviewService) ReviewTask(id, reviewer string) (review.Review, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	t, err := s.tasks.Get(id)
	if err != nil {
		return review.Review{}, err
	}
	if t.State != tasks.Active {
		return review.Review{}, errors.New("only open tasks can start a review")
	}
	d, err := s.tasks.Diff(id)
	if err != nil {
		return review.Review{}, err
	}
	rv, err := s.reviews.Start(review.Request{Subject: "task:" + id, Author: t.Agent, Reviewer: reviewer,
		Dir: t.Worktree, Purpose: t.Prompt, Diff: TaskDiffText(d)})
	if err == nil {
		go s.reviews.Wait(rv) // writes the findings' handoff when the run is over
	}
	return rv, err
}

// ForTask is a task's reviews, newest first.
func (s *ReviewService) ForTask(id string) []review.View { return s.reviews.For("task:" + id) }
