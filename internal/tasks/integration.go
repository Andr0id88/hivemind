package tasks

// Integration journals retain exact commits before deleting task worktrees.
// Reads never execute checks or repair Git state. Recovery is an explicit action.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type IntegrationRecord struct {
	Phase      string    `json:"phase"`
	Branch     string    `json:"branch"`
	BeforeSHA  string    `json:"beforeSha"`
	TaskSHA    string    `json:"taskSha"`
	ResultSHA  string    `json:"resultSha,omitempty"`
	Checkpoint string    `json:"checkpoint"`
	Started    time.Time `json:"started"`
	Completed  time.Time `json:"completed,omitzero"`
	Check      *CheckRun `json:"check,omitempty"`
}
type IntegrationView struct {
	Record     *IntegrationRecord `json:"record,omitempty"`
	Command    string             `json:"command"`
	Verified   bool               `json:"verified"`
	CanRecover bool               `json:"canRecover"`
	Reason     string             `json:"reason"`
}

func (s *Store) integrationPath(t Task) string {
	return filepath.Join(s.checkDir(t), "integration", "journal.json")
}

var integrationSHA = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func (s *Store) loadIntegration(t Task) (*IntegrationRecord, error) {
	f, err := os.OpenFile(s.integrationPath(t), os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxCheckRecord {
		return nil, errors.New("invalid integration record")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxCheckRecord+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxCheckRecord {
		return nil, errors.New("integration record exceeds size limit")
	}
	var r IntegrationRecord
	if err = json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("read integration record: %w", err)
	}
	if r.Branch != t.Base || !integrationSHA.MatchString(r.TaskSHA) || !integrationSHA.MatchString(r.BeforeSHA) || (r.ResultSHA != "" && !integrationSHA.MatchString(r.ResultSHA)) || !strings.HasPrefix(r.Checkpoint, "refs/hivemind/checkpoints/"+t.ID+"/") {
		return nil, errors.New("integration record does not match this task")
	}
	return &r, nil
}
func (s *Store) saveIntegration(t Task, r *IntegrationRecord) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.integrationPath(t))
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "integration-pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err != nil {
		return err
	}
	if ce != nil {
		return ce
	}
	if err = os.Rename(f.Name(), s.integrationPath(t)); err != nil {
		return err
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
func destinationSHA(t Task) (string, error) {
	b, e := checkGit(t.Repo, "rev-parse", "--verify", "refs/heads/"+t.Base)
	return strings.TrimSpace(string(b)), e
}
func (s *Store) beginIntegration(t Task, tip string) (*IntegrationRecord, error) {
	old, err := s.loadIntegration(t)
	if err != nil {
		return nil, err
	}
	before, err := destinationSHA(t)
	if err != nil {
		return nil, err
	}
	if old != nil {
		if old.ResultSHA != "" || before != old.BeforeSHA {
			return nil, errors.New("an integration journal already exists; review or recover it before merging again")
		}
	}
	now := time.Now()
	r := &IntegrationRecord{Phase: "prepared", Branch: t.Base, BeforeSHA: before, TaskSHA: tip, Started: now, Checkpoint: fmt.Sprintf("refs/hivemind/checkpoints/%s/%d", t.ID, now.UnixNano())}
	// Create-only refs retain the old destination and task even after cleanup or GC.
	for suffix, sha := range map[string]string{"before": before, "task": tip} {
		if _, err := git(t.Repo, "update-ref", r.Checkpoint+"/"+suffix, sha, ""); err != nil {
			return nil, err
		}
	}
	if err = s.saveIntegration(t, r); err != nil {
		return nil, err
	}
	return r, nil
}
func exactIntegration(t Task, r *IntegrationRecord, head string) bool {
	if r.ResultSHA != "" {
		return head == r.ResultSHA
	}
	if head == r.TaskSHA {
		_, err := checkGit(t.Repo, "merge-base", "--is-ancestor", r.BeforeSHA, r.TaskSHA)
		return err == nil
	}
	b, e := checkGit(t.Repo, "rev-list", "--parents", "-n", "1", head)
	if e != nil {
		return false
	}
	p := strings.Fields(string(b))
	return len(p) == 3 && p[1] == r.BeforeSHA && p[2] == r.TaskSHA
}
func (s *Store) finishIntegration(t Task, r *IntegrationRecord) error {
	head, err := destinationSHA(t)
	if err != nil {
		return err
	}
	if !exactIntegration(t, r, head) {
		return errors.New("destination changed unexpectedly; checkpoint retained, review integration before cleanup")
	}
	if _, err = git(t.Repo, "update-ref", r.Checkpoint+"/result", head, ""); err != nil {
		existing, e := checkGit(t.Repo, "rev-parse", "--verify", r.Checkpoint+"/result")
		if e != nil || strings.TrimSpace(string(existing)) != head {
			return err
		}
	}
	r.ResultSHA = head
	r.Phase = "integrated"
	r.Completed = time.Now()
	return s.saveIntegration(t, r)
}
func (s *Store) Integration(id, command string) (IntegrationView, error) {
	v := IntegrationView{Command: command, Reason: "No retained integration record"}
	t, err := s.Get(id)
	if err != nil {
		return v, err
	}
	r, err := s.loadIntegration(t)
	if err != nil {
		return v, err
	}
	v.Record = r
	if r == nil {
		return v, nil
	}
	head, err := destinationSHA(t)
	if err != nil {
		return v, err
	}
	if r.Phase != "integrated" || t.State != Merged {
		v.CanRecover = exactIntegration(t, r, head)
		v.Reason = "Integration was interrupted; review the retained checkpoint before continuing"
		if head == r.BeforeSHA && r.ResultSHA == "" {
			v.Reason = "No integration recorded; destination still matches its checkpoint"
		}
		return v, nil
	}
	if head != r.ResultSHA {
		v.Reason = "Destination branch changed since integration; this result does not verify its current revision"
		return v, nil
	}
	v.Reason = "Integrated locally; committed result has not been retested"
	if r.Check == nil {
		return v, nil
	}
	c := r.Check
	if c.Status == "running" {
		if lock, e := s.checkLock(t); e == nil {
			unlockCheck(lock)
			c.Status = "interrupted"
			c.Error = "The previous retest stopped before recording a result"
		}
	}
	if c.Command != command {
		v.Reason = "Required command changed; retest with the current command"
		return v, nil
	}
	if c.Status != "passed" {
		v.Reason = "Integrated result check " + c.Status
		return v, nil
	}
	if c.Snapshot.Head != r.ResultSHA || c.Snapshot.Base != r.ResultSHA {
		v.Reason = "Check evidence does not match the integrated revision"
		return v, nil
	}
	v.Verified = true
	v.Reason = "Committed integration result verified in an isolated checkout; later working-directory edits are not verified"
	return v, nil
}
func (s *Store) RecoverIntegration(id string) error {
	t, err := s.Get(id)
	if err != nil {
		return err
	}
	lock, err := s.checkLock(t)
	if err != nil {
		return err
	}
	defer unlockCheck(lock)
	repoLock, err := s.repoMergeLock(t)
	if err != nil {
		return err
	}
	defer unlockCheck(repoLock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return err
	}
	r, err := s.loadIntegration(t)
	if err != nil {
		return err
	}
	if r == nil {
		return errors.New("no integration checkpoint exists")
	}
	if t.State == Discarded {
		return errors.New("discarded task cannot recover integration")
	}
	if t.State == Merged {
		return errors.New("integration is already recorded for this task")
	}
	if err = s.finishIntegration(t, r); err != nil {
		return err
	}
	_, statErr := os.Lstat(t.Worktree)
	if statErr != nil && !os.IsNotExist(statErr) {
		return statErr
	}
	refs, err := checkGit(t.Repo, "for-each-ref", "--format=%(refname)", "refs/heads/"+t.Branch)
	if err != nil {
		return err
	}
	leftover := statErr == nil || strings.TrimSpace(string(refs)) != ""
	// Recovery preserves existing branches/files; their removal is never implicit.
	return s.update(id, func(x *Task) {
		x.State = Merged
		x.FinalTaskSHA = r.TaskSHA
		x.IntegrationSHA = r.ResultSHA
		x.Ended = r.Completed
		x.Leftover = leftover
		x.Note = "Recovered integration record; existing task files were left untouched"
	})
}

func (s *Store) RunIntegrationCheck(ctx context.Context, id, command string) (CheckRun, error) {
	t, err := s.Get(id)
	if err != nil {
		return CheckRun{}, err
	}
	lock, err := s.checkLock(t)
	if err != nil {
		return CheckRun{}, err
	}
	defer unlockCheck(lock)
	repoLock, err := s.repoMergeLock(t)
	if err != nil {
		return CheckRun{}, err
	}
	defer unlockCheck(repoLock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return CheckRun{}, err
	}
	r, err := s.loadIntegration(t)
	if err != nil {
		return CheckRun{}, err
	}
	if t.State != Merged || r == nil || r.Phase != "integrated" {
		return CheckRun{}, errors.New("a recorded integration is required before retesting")
	}
	if strings.TrimSpace(command) == "" {
		return CheckRun{}, errors.New("configure a required check command first")
	}
	head, err := destinationSHA(t)
	if err != nil {
		return CheckRun{}, err
	}
	if head != r.ResultSHA {
		return CheckRun{}, errors.New("destination branch changed; recorded result cannot verify the current destination")
	}
	dir, err := os.MkdirTemp(s.checkDir(t), "integration-check-")
	if err != nil {
		return CheckRun{}, err
	}
	// A private local clone avoids touching the destination's files, index or HEAD.
	defer os.RemoveAll(dir)
	if err = integrationGit(ctx, t.Repo, "clone", "--shared", "--no-checkout", "--no-hardlinks", "--no-recurse-submodules", "--local", "--", t.Repo, dir); err != nil {
		return CheckRun{}, err
	}
	if err = integrationGit(ctx, dir, "checkout", "--detach", r.ResultSHA); err != nil {
		return CheckRun{}, err
	}
	fixture := t
	fixture.Worktree = dir
	fixture.Branch = ""
	snapshot, err := checkSnapshot(fixture)
	if err != nil {
		return CheckRun{}, err
	}
	if snapshot.Head != r.ResultSHA || snapshot.Base != r.ResultSHA {
		return CheckRun{}, errors.New("destination changed before retest started")
	}
	now := time.Now()
	c := CheckRun{ID: fmt.Sprint(now.UnixNano()), Command: command, Directory: dir, Snapshot: snapshot, Started: now, Status: "running", Exit: -1}
	r.Check = &c
	if err = s.saveIntegration(t, r); err != nil {
		return c, err
	}
	executeCheck(ctx, dir, command, &c)
	after, e := checkSnapshot(fixture)
	if e != nil || after != snapshot {
		c.Status = "stale"
		c.Error = "Checked files or destination revision changed while retesting; recorded result is not verified"
	}
	if err = s.saveIntegration(t, r); err != nil {
		return c, err
	}
	return c, nil
}

// Preparing a retest is bounded and cancellable, and cannot run inherited
// templates, hooks, fsmonitor or global filter commands before the explicit check.
func integrationGit(ctx context.Context, dir string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	flags := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "init.templateDir=", "-C", dir}
	c := exec.CommandContext(ctx, "git", append(flags, args...)...)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			c.Env = append(c.Env, e)
		}
	}
	c.Env = append(c.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0")
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 3 * time.Second
	var out limitedCheckOutput
	c.Stdout = &out
	c.Stderr = &out
	err := c.Run()
	if c.Process != nil {
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	if err != nil {
		return fmt.Errorf("prepare integration retest: %s: %w", out.String(), err)
	}
	return nil
}
