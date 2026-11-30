package services

import (
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/Andr0id88/hivemind/internal/changes"
)

// Writer is a session that wrote a file.
type Writer struct {
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	Title   string    `json:"title"`
	Project string    `json:"project"`
	Tools   []string  `json:"tools"`
	Writes  int       `json:"writes"`
	Last    time.Time `json:"last"`
}

// Files are the files a session wrote, by repository. "Wrote": a write
// that was refused is dropped for Claude and Codex, not yet for Copilot.
func (s *SessionsService) Files(agent, id string) ([]changes.Repo, error) {
	ws, err := s.hub.Store.SessionWrites(agent, id)
	if err != nil {
		return nil, err
	}
	return changes.Group(ws), nil
}

// FileDiff is what is left of a session's change to one of its files. Only
// a file the session wrote is diffed: the window cannot use this to read
// any other file.
func (s *SessionsService) FileDiff(agent, id, abs string) (changes.FileDiff, error) {
	ws, err := s.hub.Store.SessionWrites(agent, id)
	if err != nil {
		return changes.FileDiff{}, err
	}
	var from, to time.Time
	found := false
	for _, w := range ws {
		if w.Path != abs {
			continue
		}
		found = true
		if from.IsZero() || w.At.Before(from) {
			from = w.At
		}
		if w.At.After(to) {
			to = w.At
		}
	}
	if !found {
		return changes.FileDiff{}, errors.New("this session wrote no such file")
	}
	for _, r := range changes.Group(ws) {
		for _, f := range r.Files {
			if f.Abs == abs {
				if r.Root == "" {
					return changes.FileDiff{Kind: changes.None, Note: "Not in a git repository, so there is no diff to show."}, nil
				}
				return changes.Diff(r.Root, f.Path, from, to), nil
			}
		}
	}
	return changes.FileDiff{Kind: changes.None}, nil
}

// Writers are the sessions that wrote a file, the latest first.
func (s *SessionsService) Writers(abs string) ([]Writer, error) {
	if !filepath.IsAbs(abs) {
		return nil, errors.New("not a file path")
	}
	ws, err := s.hub.Store.WritesTo(abs)
	if err != nil {
		return nil, err
	}
	titles, _ := s.hub.Store.Titles()
	projects := map[string]string{}
	if ss, err := s.hub.Store.Sessions("", 5000); err == nil {
		for _, r := range ss {
			projects[r.Agent+"/"+r.ID] = r.Project
		}
	}
	idx := map[string]int{}
	var out []Writer
	for _, w := range ws {
		k := w.Agent + "/" + w.Session
		i, ok := idx[k]
		if !ok {
			i = len(out)
			idx[k] = i
			out = append(out, Writer{Agent: w.Agent, Session: w.Session, Title: titles[k], Project: projects[k], Last: w.At})
		}
		out[i].Writes++
		if w.Tool != "" && !slices.Contains(out[i].Tools, w.Tool) {
			out[i].Tools = append(out[i].Tools, w.Tool)
		}
	}
	return out, nil
}
