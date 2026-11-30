package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type SourceRevision struct {
	Branch          string `json:"branch"`
	Head            string `json:"head"`
	Dirty           bool   `json:"dirty"`
	RevisionProblem string `json:"revisionProblem"`
}
type RevisionChoice struct {
	Name   string `json:"name"`
	Commit string `json:"commit"`
	Kind   string `json:"kind"`
}
type SourceWorktree struct {
	Path string `json:"path"`
	SourceRevision
}
type BuildRevisions struct {
	Source string `json:"source"`
	SourceRevision
	Choices   []RevisionChoice `json:"choices"`
	Worktrees []SourceWorktree `json:"worktrees"`
}
type BuildRevisionPlan struct {
	Source         string   `json:"source"`
	Ref            string   `json:"ref"`
	Commit         string   `json:"commit"`
	SourceHead     string   `json:"sourceHead"`
	SourceBranch   string   `json:"sourceBranch"`
	Dirty          bool     `json:"dirty"`
	RequiresChoice bool     `json:"requiresChoice"`
	Exclusions     []string `json:"exclusions"`
}

func revisionGit(ctx context.Context, dir string, args ...string) (string, error) {
	argv := append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 3 * time.Second
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}
func sourceRevision(dir string) SourceRevision {
	result := SourceRevision{}
	if dir == "" {
		return result
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var err error
	result.Head, err = revisionGit(ctx, dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		result.RevisionProblem = "Could not read source revision: " + err.Error()
		return result
	}
	result.Branch, err = revisionGit(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		result.Branch = "Detached HEAD"
	}
	status, err := revisionGit(ctx, dir, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		result.RevisionProblem = "Could not read uncommitted changes: " + err.Error()
		return result
	}
	result.Dirty = status != ""
	return result
}
func (s *DeveloperService) Revisions(dir string) (BuildRevisions, error) {
	if err := validateCheckout(dir); err != nil {
		return BuildRevisions{}, err
	}
	dir = filepath.Clean(dir)
	result := BuildRevisions{Source: dir, SourceRevision: sourceRevision(dir), Choices: []RevisionChoice{}, Worktrees: []SourceWorktree{}}
	if result.RevisionProblem != "" {
		return result, errors.New(result.RevisionProblem)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	refs, err := revisionGit(ctx, dir, "for-each-ref", "--format=%(refname)%09%(objectname)", "refs/heads/", "refs/tags/")
	if err != nil {
		return result, err
	}
	for _, line := range strings.Split(refs, "\n") {
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) != 2 {
			continue
		}
		kind := "Branch"
		name := strings.TrimPrefix(parts[0], "refs/heads/")
		if strings.HasPrefix(parts[0], "refs/tags/") {
			kind = "Tag"
			name = strings.TrimPrefix(parts[0], "refs/tags/")
		}
		result.Choices = append(result.Choices, RevisionChoice{Name: parts[0], Commit: parts[1], Kind: kind + " · " + name})
	}
	trees, err := revisionGit(ctx, dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return result, err
	}
	for _, field := range strings.Split(trees, "\x00") {
		if strings.HasPrefix(field, "worktree ") {
			path := strings.TrimPrefix(field, "worktree ")
			result.Worktrees = append(result.Worktrees, SourceWorktree{Path: path, SourceRevision: sourceRevision(path)})
		}
	}
	return result, nil
}
func (s *DeveloperService) PlanRevision(dir, ref string) (BuildRevisionPlan, error) {
	choices, err := s.Revisions(dir)
	if err != nil {
		return BuildRevisionPlan{}, err
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return BuildRevisionPlan{}, errors.New("choose a local branch, tag or commit")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	commit, err := revisionGit(ctx, dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return BuildRevisionPlan{}, fmt.Errorf("cannot resolve the selected local revision: %w", err)
	}
	p := BuildRevisionPlan{Source: choices.Source, Ref: ref, Commit: commit, SourceHead: choices.Head, SourceBranch: choices.Branch, Dirty: choices.Dirty, Exclusions: []string{}}
	if commit != choices.Head {
		p.Exclusions = append(p.Exclusions, "The selected commit differs from the current checkout. Only the selected history will be included; other commits are not merged automatically.")
	}
	for _, tree := range choices.Worktrees {
		if tree.RevisionProblem != "" {
			p.Exclusions = append(p.Exclusions, "Changes in "+tree.Path+" could not be read. This build includes only the selected committed revision.")
		} else if tree.Dirty {
			p.Exclusions = append(p.Exclusions, "Uncommitted changes in "+tree.Path+" will stay on disk and will not be included in this build.")
		}
	}
	p.RequiresChoice = len(p.Exclusions) > 0
	return p, nil
}
func (s *DeveloperService) BuildRevision(dir, ref, expectedCommit, expectedSourceHead string, acknowledged bool) error {
	plan, err := s.PlanRevision(dir, ref)
	if err != nil {
		return err
	}
	if plan.Commit != expectedCommit || plan.SourceHead != expectedSourceHead {
		return errors.New("the selected revision or source HEAD changed since review; refresh the build selection and review it again")
	}
	if plan.RequiresChoice && !acknowledged {
		return errors.New("review and acknowledge the changes this isolated build will exclude")
	}
	s.mu.Lock()
	source := s.sourceLocked()
	s.mu.Unlock()
	if source.Resolved != plan.Source {
		return errors.New("the saved source changed; review the current source before building")
	}
	return s.build(dir, &plan)
}
func prepareRevision(ctx context.Context, source, checkout, commit string) error {
	if _, err := revisionGit(ctx, source, "clone", "--no-hardlinks", "--no-checkout", "--", source, checkout); err != nil {
		return err
	}
	if _, err := revisionGit(ctx, checkout, "checkout", "--detach", commit, "--"); err != nil {
		return err
	}
	return validateCheckout(checkout)
}
