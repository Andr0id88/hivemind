package tasks

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// WorkflowEntry is a local user record. It is never passing check evidence or
// proof that an interactive provider received or acted upon a request.
type WorkflowEntry struct {
	Kind          string          `json:"kind"`
	Text          string          `json:"text"`
	Created       time.Time       `json:"created"`
	Agent         string          `json:"agent"`
	Launch        *WorkflowLaunch `json:"launch,omitempty"`
	PreviousAgent string          `json:"previousAgent,omitempty"`
}

type WorkflowLaunch struct {
	CodexReasoning     string `json:"codexReasoning,omitempty"`
	Prompt             string `json:"prompt"`
	Model              string `json:"model"`
	Permission         string `json:"permission"`
	PermissionRevision string `json:"permissionRevision"`
	Revision           string `json:"revision"`
}

func LaunchRevision(t Task) string {
	b, _ := json.Marshal(struct {
		ID, Agent, Model, Prompt, Permission, Revision, Repo, Worktree, Base, Branch, BaseCommit, CodexReasoning string
		State                                                                                                    State
	}{t.ID, t.Agent, t.Model, t.Prompt, t.CodexPermission, t.PermissionRevision, t.Repo, t.Worktree, t.Base, t.Branch, t.BaseCommit, t.CodexReasoning, t.State})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Store) RecordWorkflow(id, kind, text string) (Task, error) {
	if kind != "guidance" && kind != "cancellation-request" && kind != "completion" {
		return Task{}, errors.New("unknown workflow record kind")
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 32000 {
		return Task{}, errors.New("enter a record of 1 to 32000 bytes")
	}
	var result Task
	err := s.withLock(true, func() error {
		all, err := s.load()
		if err != nil {
			return err
		}
		for i := range all {
			if all[i].ID == id {
				if len(all[i].Workflow) >= 1000 {
					return errors.New("task history has reached its 1000 record limit")
				}
				if all[i].State != Active && kind != "completion" {
					return errors.New("task is no longer open")
				}
				all[i].Workflow = append(all[i].Workflow, WorkflowEntry{Kind: kind, Text: text, Created: time.Now(), Agent: all[i].Agent})
				result = all[i]
				return s.save(all)
			}
		}
		return fmt.Errorf("no task %s", id)
	})
	return result, err
}

// UpdateLaunch compares the exact reviewed launch under the cross-process task
// lock. History remains append-only, including the previous provider identity.
func (s *Store) UpdateLaunch(id, revision string, next Task) (Task, error) {
	var result Task
	err := s.withLock(true, func() error {
		all, err := s.load()
		if err != nil {
			return err
		}
		for i := range all {
			if all[i].ID == id {
				t := &all[i]
				if t.State != Active || LaunchRevision(*t) != revision {
					return errors.New("task launch changed; review again")
				}
				if len(t.Workflow) >= 1000 {
					return errors.New("task history has reached its 1000 record limit")
				}
				kind := "launch-review"
				if t.Agent != next.Agent {
					kind = "reassignment"
				}
				t.Workflow = append(t.Workflow, WorkflowEntry{Kind: kind, Text: "Reviewed launch saved. Agent: " + next.Agent + "; model: " + next.Model + "; permission mode: " + next.CodexPermission + ". No agent started.", Created: time.Now(), Agent: next.Agent, PreviousAgent: t.Agent, Launch: &WorkflowLaunch{CodexReasoning: next.CodexReasoning, Prompt: next.Prompt, Model: next.Model, Permission: next.CodexPermission, PermissionRevision: next.PermissionRevision, Revision: LaunchRevision(next)}})
				t.Agent, t.Model, t.Prompt, t.CodexPermission, t.PermissionRevision, t.CodexReasoning = next.Agent, next.Model, next.Prompt, next.CodexPermission, next.PermissionRevision, next.CodexReasoning
				result = *t
				return s.save(all)
			}
		}
		return fmt.Errorf("no task %s", id)
	})
	return result, err
}

// LaunchGitRevision binds a metadata review to the retained worktree's actual
// repository identity, branch, tip and integration base. checkGit isolates Git
// environment overrides in the same way as required task checks.
func LaunchGitRevision(t Task) (string, string, error) {
	read := func(dir string, args ...string) (string, error) {
		out, err := checkGit(dir, args...)
		return strings.TrimSpace(string(out)), err
	}
	branch, err := read(t.Worktree, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return "", "", err
	}
	if branch != "refs/heads/"+t.Branch {
		return "", "", errors.New("worktree is no longer on its recorded task branch")
	}
	head, err := read(t.Worktree, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	base, err := read(t.Repo, "rev-parse", "refs/heads/"+t.Base)
	if err != nil {
		return "", "", err
	}
	common, err := read(t.Worktree, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	expected, err := read(t.Repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", "", err
	}
	if common != expected {
		return "", "", errors.New("task repository identity changed")
	}
	gitdir, err := read(t.Worktree, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", "", err
	}
	return strings.Join([]string{common, gitdir, branch, head, base}, "\n"), head, nil
}
