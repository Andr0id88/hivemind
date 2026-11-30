package services

import (
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/issues"
	"strings"
)

func (s *IssueService) SessionLinks(scope string) ([]issues.SessionLink, error) {
	if s.links == nil {
		return []issues.SessionLink{}, nil
	}
	all, err := s.links.List()
	if err != nil {
		return nil, err
	}
	out := []issues.SessionLink{}
	for _, l := range all {
		if projectMatch(l.Project, scope) {
			out = append(out, l)
		}
	}
	return out, nil
}

// LinkSession validates a current session but never launches, resumes or modifies it.
func (s *IssueService) LinkSession(dir, repo string, number int, agentID, session string) (issues.SessionLink, error) {
	if s.links == nil || s.liveSessions == nil {
		return issues.SessionLink{}, errors.New("session linking unavailable")
	}
	if number < 1 {
		return issues.SessionLink{}, errors.New("invalid issue number")
	}
	r, err := s.checked(dir, repo)
	if err != nil {
		return issues.SessionLink{}, err
	}
	for _, i := range s.liveSessions() {
		if i.Agent != agentID || i.Session != session {
			continue
		}
		candidate, err := s.client.Resolve(i.Project)
		if err != nil {
			return issues.SessionLink{}, err
		}
		if !strings.EqualFold(candidate.Name, r.Name) {
			return issues.SessionLink{}, errors.New("session belongs to a different repository")
		}
		return s.links.Save(issues.SessionLink{IssueURL: fmt.Sprintf("https://github.com/%s/issues/%d", r.Name, number), Project: r.Dir, Agent: agentID, Session: session})
	}
	return issues.SessionLink{}, errors.New("session is no longer running; refresh and choose an existing session")
}
func (s *IssueService) UnlinkSession(id string) error {
	if s.links == nil {
		return errors.New("session linking unavailable")
	}
	return s.links.Remove(id)
}
