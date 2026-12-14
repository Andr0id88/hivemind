package services

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/checkpointhook"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/models"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// This review authorizes one new Claude session, never a background launch or
// provider conversation resume. The client supplies only a single-use token.
type AutomaticCheckpointReview struct {
	Token         string    `json:"token"`
	TaskID        string    `json:"taskId"`
	Expires       time.Time `json:"expires"`
	Worktree      string    `json:"worktree"`
	Model         string    `json:"model"`
	ModelSource   string    `json:"modelSource"`
	Prompt        string    `json:"prompt"`
	Head          string    `json:"head"`
	ClaudeVersion string    `json:"claudeVersion"`
}
type savedAutomaticReview struct {
	Review                                                    AutomaticCheckpointReview
	TaskRevision, GitRevision, Executable, ExecutableRevision string
	ConfigurationRevision                                     string
	ClaudeExecutable, ClaudeRevision                          string
}
type AutomaticCheckpointInfo struct {
	Agent     string                          `json:"agent"`
	Supported bool                            `json:"supported"`
	Status    tasks.AutomaticCheckpointStatus `json:"status"`
}

func (s *CheckpointService) automaticTime() time.Time {
	if s.automaticNow != nil {
		return s.automaticNow()
	}
	return time.Now()
}
func (s *CheckpointService) resolveAutomaticClaude() (string, string, error) {
	if s.automaticClaude != nil {
		return s.automaticClaude()
	}
	return checkpointhook.ResolveClaude()
}
func (s *CheckpointService) automaticHelper() (string, error) {
	if s.automaticExecutable != nil {
		return s.automaticExecutable()
	}
	return checkpointhook.ResolveExecutable()
}
func automaticExecutableRevision(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("checkpoint helper must have an absolute path")
	}
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return "", e
	}
	if !st.Mode().IsRegular() || st.Mode()&0111 == 0 {
		return "", errors.New("checkpoint helper is not an executable file")
	}
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return "", e
	}
	return fmt.Sprintf("%s:%d:%d:%s", path, st.Size(), st.ModTime().UnixNano(), hex.EncodeToString(h.Sum(nil))), nil
}
func (s *CheckpointService) automaticTask(id string) (tasks.Task, error) {
	t, e := s.store.Get(id)
	if e != nil {
		return t, e
	}
	if t.State != tasks.Active {
		return t, errors.New("only open tasks can start automatic checkpoints")
	}
	if t.Agent != "claude" {
		return t, errors.New("automatic checkpoints currently support Claude Code only; use manual checkpoints for Codex and Copilot")
	}
	if e = stoppedTaskWorktree(s.terms, s.inbox, t.Worktree); e != nil {
		return t, e
	}
	if !launch.ValidModel(t.Model) {
		return t, errors.New("invalid saved task model")
	}
	return t, nil
}
func (s *CheckpointService) AutomaticStatus(id string) (AutomaticCheckpointInfo, error) {
	t, e := s.store.Get(id)
	if e != nil {
		return AutomaticCheckpointInfo{}, e
	}
	status, e := s.store.AutomaticCheckpointStatus(id)
	return AutomaticCheckpointInfo{Agent: t.Agent, Supported: t.Agent == "claude", Status: status}, e
}
func (s *CheckpointService) ReviewAutomatic(id string) (AutomaticCheckpointReview, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	t, e := s.automaticTask(id)
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	git, head, e := tasks.LaunchGitRevision(t)
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	executable, e := s.automaticHelper()
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	if e = checkpointhook.Probe(executable); e != nil {
		return AutomaticCheckpointReview{}, e
	}
	helperRevision, e := automaticExecutableRevision(executable)
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	claude, version, e := s.resolveAutomaticClaude()
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	claudeRevision, e := automaticExecutableRevision(claude)
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	configuration, e := checkpointhook.ConfigurationRevision(t.Worktree, t.Repo)
	if e != nil {
		return AutomaticCheckpointReview{}, e
	}
	review := AutomaticCheckpointReview{ClaudeVersion: version, TaskID: id, Expires: s.automaticTime().Add(15 * time.Minute), Worktree: t.Worktree, Model: t.Model, ModelSource: "Saved task model", Prompt: t.Prompt, Head: head}
	if review.Model == "" {
		current := models.Default("claude", t.Worktree, agent.ConfigHomes())
		if current.Model != "" && launch.ValidModel(current.Model) {
			review.Model = current.Model
			review.ModelSource = "Configured model pinned for this launch: " + current.Source
		} else {
			review.ModelSource = "Claude default at launch; no configured model observed. Provider routing and login-shell overrides can affect the actual model."
		}
	}
	var random [24]byte
	if _, e = rand.Read(random[:]); e != nil {
		return AutomaticCheckpointReview{}, e
	}
	review.Token = hex.EncodeToString(random[:])
	s.automaticMu.Lock()
	defer s.automaticMu.Unlock()
	if s.automaticReviews == nil {
		s.automaticReviews = map[string]savedAutomaticReview{}
	}
	for key, saved := range s.automaticReviews {
		if !s.automaticTime().Before(saved.Review.Expires) {
			delete(s.automaticReviews, key)
		}
	}
	if len(s.automaticReviews) >= 128 {
		return AutomaticCheckpointReview{}, errors.New("too many automatic checkpoint reviews; cancel a review or wait for expiry")
	}
	s.automaticReviews[review.Token] = savedAutomaticReview{review, tasks.LaunchRevision(t), git, executable, helperRevision, configuration, claude, claudeRevision}
	return review, nil
}
func (s *CheckpointService) CancelAutomaticReview(token string) {
	s.automaticMu.Lock()
	defer s.automaticMu.Unlock()
	delete(s.automaticReviews, token)
}
func (s *CheckpointService) StartAutomatic(id, token string) (tasks.Task, error) {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	s.automaticMu.Lock()
	saved, ok := s.automaticReviews[token]
	delete(s.automaticReviews, token)
	s.automaticMu.Unlock()
	if !ok || saved.Review.TaskID != id || !s.automaticTime().Before(saved.Review.Expires) {
		return tasks.Task{}, errors.New("automatic checkpoint review expired or already used; review again")
	}
	t, e := s.automaticTask(id)
	if e != nil {
		return t, e
	}
	if tasks.LaunchRevision(t) != saved.TaskRevision {
		return t, errors.New("task launch changed; review automatic checkpoints again")
	}
	git, _, e := tasks.LaunchGitRevision(t)
	if e != nil {
		return t, e
	}
	if git != saved.GitRevision {
		return t, errors.New("task branch, HEAD or base changed; review automatic checkpoints again")
	}
	revision, e := automaticExecutableRevision(saved.Executable)
	if e != nil {
		return t, e
	}
	if revision != saved.ExecutableRevision {
		return t, errors.New("checkpoint helper changed; review again")
	}
	configuration, e := checkpointhook.ConfigurationRevision(t.Worktree, t.Repo)
	if e != nil {
		return t, e
	}
	if configuration != saved.ConfigurationRevision {
		return t, errors.New("the Claude hook configuration changed. Review it again")
	}
	claudeRevision, e := automaticExecutableRevision(saved.ClaudeExecutable)
	if e != nil {
		return t, e
	}
	if claudeRevision != saved.ClaudeRevision {
		return t, errors.New("the Claude executable changed. Review it again")
	}
	if e = checkpointhook.Probe(saved.Executable); e != nil {
		return t, e
	}
	if s.terms == nil || s.terms.ws == nil {
		return t, errors.New("task terminal launcher unavailable")
	}
	request := OpenRequest{ClaudeExecutable: saved.ClaudeExecutable, Kind: "claude", Dir: t.Worktree, Prompt: saved.Review.Prompt, Model: saved.Review.Model}
	request, e = s.terms.spill(request)
	if e != nil {
		return t, e
	}
	if e = s.terms.ws.Ensure(t.Repo); e != nil {
		return t, e
	}
	prepared, e := checkpointhook.Prepare(s.data, id, saved.Executable)
	if e != nil {
		return t, e
	}
	request.ClaudeCheckpointSettings = prepared.SettingsPath
	request.ClaudeSessionID = prepared.SessionID
	if _, e = s.terms.placeIDShellUnlocked(request, "window", "", ""); e != nil {
		revoke := s.store.RevokeAutomaticCheckpoint(id)
		if revoke != nil {
			return t, fmt.Errorf("launch failed: %w; could not revoke checkpoint grant: %v", e, revoke)
		}
		return t, e
	}
	return t, nil
}
func (s *CheckpointService) RevokeAutomatic(id string) error {
	taskWorktreeMu.Lock()
	defer taskWorktreeMu.Unlock()
	if e := s.stopped(id); e != nil {
		return e
	}
	return s.store.RevokeAutomaticCheckpoint(id)
}
