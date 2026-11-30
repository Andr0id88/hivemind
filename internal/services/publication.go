package services

import (
	"errors"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/publication"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

type PublicationService struct {
	engine publication.Engine
	store  *tasks.Store
	inbox  *InboxService
}

func NewPublicationService(hub *overview.Hub, inbox *InboxService) *PublicationService {
	s := &PublicationService{store: tasks.Open(hub.Paths.Data), inbox: inbox}
	s.engine = publication.Engine{Dir: filepath.Join(hub.Paths.Data, "publications"), Local: s.snapshot, Remote: publication.GitHub{}}
	return s
}
func (s *PublicationService) History(task string) ([]publication.Operation, error) {
	return s.engine.List(task)
}
func (s *PublicationService) Preview(task, action, title, body string) (publication.Operation, error) {
	return s.engine.Preview(task, publication.Action(action), title, body)
}
func (s *PublicationService) Apply(token string) (publication.Operation, error) {
	return s.engine.Apply(token)
}
func (s *PublicationService) Reconcile(token string) (publication.Operation, error) {
	return s.engine.Reconcile(token)
}
func (s *PublicationService) snapshot(id string) (publication.Record, error) {
	t, err := s.store.Get(id)
	if err != nil {
		return publication.Record{}, err
	}
	u, err := url.Parse(t.IssueURL)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return publication.Record{}, errors.New("task has no supported linked GitHub issue")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "issues" {
		return publication.Record{}, errors.New("task issue link is invalid")
	}
	number, err := strconv.Atoi(parts[3])
	if err != nil || number < 1 {
		return publication.Record{}, errors.New("task issue number is invalid")
	}
	r := publication.Record{TaskID: t.ID, Repo: t.Repo, Repository: parts[0] + "/" + parts[1], Issue: number, State: string(t.State), Branch: t.Branch, Base: t.Base, Head: t.FinalTaskSHA, FinalTaskSHA: t.FinalTaskSHA, IntegrationSHA: t.IntegrationSHA}
	if s.inbox != nil {
		r.Busy = workingIn(s.inbox.Get(), t.Worktree) != nil
	}
	if t.State == tasks.Active {
		snap, dirty, e := s.store.PublicationSnapshot(id)
		if e != nil {
			return r, e
		}
		r.Head = snap.Head
		r.Dirty = dirty
		r.CheckFingerprint = snap.Fingerprint
		command, e := s.store.RequiredCommand(id)
		if e != nil {
			return r, e
		}
		r.CheckCommand = command
		checks, e := s.store.Checks(id, command)
		if e != nil {
			return r, e
		}
		r.CheckReady = checks.Ready && checks.Latest != nil && checks.Latest.Snapshot == snap
		r.CheckReason = checks.Reason
		if checks.Ready && !r.CheckReady {
			r.CheckReason = "Task or base changed between publication and check evidence reads; review again"
		}
		if checks.Latest != nil {
			r.CheckID = checks.Latest.ID
		}
	}
	return r, nil
}
