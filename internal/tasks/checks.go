package tasks

// Checks execute only after an explicit request. Browsing reads the durable
// record and fingerprints files without running repository-defined programs.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type CheckSnapshot struct {
	Head        string `json:"head"`
	Base        string `json:"base"`
	Fingerprint string `json:"fingerprint"`
}
type CheckRun struct {
	ID        string        `json:"id"`
	Command   string        `json:"command"`
	Directory string        `json:"directory"`
	Snapshot  CheckSnapshot `json:"snapshot"`
	Started   time.Time     `json:"started"`
	Ended     time.Time     `json:"ended,omitzero"`
	Status    string        `json:"status"`
	Exit      int           `json:"exit"`
	Output    string        `json:"output"`
	Truncated bool          `json:"truncated"`
	Error     string        `json:"error,omitempty"`
}
type CheckView struct {
	Command string     `json:"command"`
	Ready   bool       `json:"ready"`
	Reason  string     `json:"reason"`
	Latest  *CheckRun  `json:"latest,omitempty"`
	History []CheckRun `json:"history"`
}

// Like internal/changes, never use working-tree git diff/status here: those
// can invoke clean filters. ls-files reads the index and filenames only; file
// contents are hashed directly, including symlink targets without following.
func checkGit(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	flags := []string{"-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "-c", "diff.submodule=short", "--no-pager", "-C", dir}
	c := exec.CommandContext(ctx, "git", append(flags, args...)...)
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "GIT_") {
			c.Env = append(c.Env, value)
		}
	}
	c.Env = append(c.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	var out, stderr limitedCheckOutput
	c.Stdout = &out
	c.Stderr = &stderr
	err := c.Run()
	if err != nil {
		return nil, fmt.Errorf("read repository: %s: %w", strings.TrimSpace(stderr.String()), err)
	}
	if out.truncated {
		return nil, errors.New("repository index is too large to fingerprint")
	}
	return []byte(out.String()), nil
}
func checkSnapshot(t Task) (CheckSnapshot, error) {
	var result CheckSnapshot
	branch, err := checkGit(t.Worktree, "symbolic-ref", "-q", "HEAD")
	if err != nil && t.Branch != "" {
		return result, err
	}
	if t.Branch != "" && strings.TrimSpace(string(branch)) != "refs/heads/"+t.Branch {
		return result, errors.New("task worktree changed branch; restore its recorded branch before checks")
	}
	head, err := checkGit(t.Worktree, "rev-parse", "HEAD")
	if err != nil {
		return result, err
	}
	base, err := checkGit(t.Repo, "rev-parse", "refs/heads/"+t.Base)
	if err != nil {
		return result, err
	}
	result.Head = strings.TrimSpace(string(head))
	result.Base = strings.TrimSpace(string(base))
	index, err := checkGit(t.Worktree, "ls-files", "--stage", "-z")
	if err != nil {
		return result, err
	}
	names, err := checkGit(t.Worktree, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if err != nil {
		return result, err
	}
	files := strings.Split(strings.TrimSuffix(string(names), "\x00"), "\x00")
	sort.Strings(files)
	h := sha256.New()
	h.Write(index)
	root, err := os.OpenRoot(t.Worktree)
	if err != nil {
		return result, err
	}
	defer root.Close()
	var total int64
	last := ""
	for _, name := range files {
		if name == "" || name == last {
			continue
		}
		last = name
		if filepath.IsAbs(name) || filepath.Clean(name) == ".." || strings.HasPrefix(filepath.Clean(name), ".."+string(os.PathSeparator)) {
			return result, errors.New("unsafe path in task index")
		}
		st, err := root.Lstat(name)
		fmt.Fprintf(h, "\x00%s\x00", name)
		if os.IsNotExist(err) {
			h.Write([]byte("missing"))
			continue
		}
		if err != nil {
			return result, err
		}
		fmt.Fprintf(h, "%s:%d\x00", st.Mode().String(), st.Size())
		if st.Mode()&os.ModeSymlink != 0 {
			target, e := root.Readlink(name)
			if e != nil {
				return result, e
			}
			after, e := root.Lstat(name)
			if e != nil || !stableCheckFile(st, after) {
				return result, fmt.Errorf("%s changed while fingerprinting", name)
			}
			h.Write([]byte(target))
			continue
		}
		n, e := hashCheckFile(root, name, st, h, (256<<20)-total)
		if e != nil {
			return result, e
		}
		total += n
	}
	result.Fingerprint = hex.EncodeToString(h.Sum(nil))
	return result, nil
}

const checkOutputLimit = 256 << 10

type limitedCheckOutput struct {
	mu        sync.Mutex
	b         bytes.Buffer
	truncated bool
}

func (w *limitedCheckOutput) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	left := checkOutputLimit - w.b.Len()
	if len(p) > left {
		w.truncated = true
		p = p[:left]
	}
	w.b.Write(p)
	return n, nil
}
func (w *limitedCheckOutput) String() string { w.mu.Lock(); defer w.mu.Unlock(); return w.b.String() }
func (s *Store) checkDir(t Task) string      { return filepath.Join(s.dir, "checks", t.ID) }
func (s *Store) checkLock(t Task) (*os.File, error) {
	if err := os.MkdirAll(s.checkDir(t), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(s.checkDir(t), "operation.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("a check or merge is already running for this task")
	}
	return f, nil
}

// Two tasks may integrate into the same base. Serialize app/CLI merges by
// repository as well as by task so a second preflight sees the updated base.
func (s *Store) repoMergeLock(t Task) (*os.File, error) {
	key := sha256.Sum256([]byte(filepath.Clean(t.Repo)))
	dir := filepath.Join(s.dir, "checks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, hex.EncodeToString(key[:])+".merge.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another task is being merged into this repository; retry after it finishes")
	}
	return f, nil
}
func unlockCheck(f *os.File) { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
func (s *Store) saveCheck(t Task, r CheckRun) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.checkDir(t), "pending-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.Rename(tmp.Name(), filepath.Join(s.checkDir(t), r.ID+".json")); err != nil {
		return err
	}
	return s.pruneChecks(t)
}

// RunCheck records the exact beginning/end snapshot and bounded combined output.
// Command is chosen in personal configuration, never extracted from agent prose.
func (s *Store) RunCheck(ctx context.Context, id, command string) (CheckRun, error) {
	t, err := s.Get(id)
	if err != nil {
		return CheckRun{}, err
	}
	if t.State != Active {
		return CheckRun{}, errors.New("checks require an open task")
	}
	if !s.owns(t.Worktree) {
		return CheckRun{}, errors.New("task worktree is outside the owned directory")
	}
	if strings.TrimSpace(command) == "" {
		return CheckRun{}, errors.New("configure a required check command first")
	}
	lock, err := s.checkLock(t)
	if err != nil {
		return CheckRun{}, err
	}
	defer unlockCheck(lock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return CheckRun{}, err
	}
	if t.State != Active {
		return CheckRun{}, errors.New("checks require an open task")
	}
	snapshot, err := checkSnapshot(t)
	if err != nil {
		return CheckRun{}, err
	}
	now := time.Now()
	runID, err := s.nextCheckID(t, uint64(now.UnixNano()))
	if err != nil {
		return CheckRun{}, err
	}
	r := CheckRun{ID: runID, Command: command, Directory: t.Worktree, Snapshot: snapshot, Started: now, Status: "running", Exit: -1}
	if err = s.saveCheck(t, r); err != nil {
		return r, err
	}
	executeCheck(ctx, t.Worktree, command, &r)
	after, snapErr := checkSnapshot(t)
	if snapErr != nil {
		r.Status = "stale"
		r.Error = "Could not verify the final repository state: " + snapErr.Error()
	} else if after != snapshot {
		r.Status = "stale"
		r.Error = "Code, index or base changed while checks ran; run checks again"
	}
	if err := s.saveCheck(t, r); err != nil {
		return r, err
	}
	return r, nil
}

func (s *Store) Checks(id, command string) (CheckView, error) {
	v := CheckView{Command: command, Reason: "No required check has been run for this task", History: []CheckRun{}}
	t, err := s.Get(id)
	if err != nil {
		return v, err
	}
	v.History, err = s.checkHistory(t)
	if err != nil {
		return v, err
	}
	if len(v.History) == 0 {
		return v, nil
	}
	v.Latest = &v.History[0]
	r := v.Latest
	if r.Status == "running" {
		if lock, e := s.checkLock(t); e == nil {
			unlockCheck(lock)
			r.Status = "interrupted"
			r.Error = "The previous check stopped before recording a result"
		}
		v.Reason = "Required check " + r.Status
		return v, nil
	}
	if r.Command != command {
		v.Reason = "Required command changed; run the current command"
		return v, nil
	}
	if r.Status != "passed" {
		v.Reason = "Required check " + r.Status
		return v, nil
	}
	if t.State != Active {
		v.Reason = "Task is " + string(t.State) + "; recorded check retained for reference"
		return v, nil
	}
	current, err := checkSnapshot(t)
	if err != nil {
		v.Reason = "Cannot verify current code: " + err.Error()
		return v, nil
	}
	if current != r.Snapshot {
		v.Reason = "Code, index or base changed since the check passed; run checks again"
		return v, nil
	}
	v.Ready = true
	v.Reason = "Required command passed for the current task and base revisions"
	return v, nil
}
func (s *Store) RequireCheck(id, command string) error {
	v, err := s.Checks(id, command)
	if err != nil {
		return err
	}
	if !v.Ready {
		return errors.New(v.Reason)
	}
	return nil
}

func (s *Store) RequiredCommand(id string) (string, error) {
	t, err := s.Get(id)
	if err != nil {
		return "", err
	}
	return userconfig.Load(userconfig.DefaultPath()).CheckCommand(t.Repo)
}

// Read again after operation locks: only these fresh fields may drive mutation.
func (s *Store) refreshOperationTask(before Task) (Task, error) {
	current, err := s.Get(before.ID)
	if err != nil {
		return Task{}, err
	}
	if current.Repo != before.Repo || current.Worktree != before.Worktree || current.Branch != before.Branch || current.Base != before.Base {
		return Task{}, errors.New("task location changed; review it again")
	}
	return current, nil
}

// executeCheck is shared by task and exact integrated-revision checks.
func executeCheck(ctx context.Context, dir, command string, r *CheckRun) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	c.Env = taskCommandEnv()
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 3 * time.Second
	var out limitedCheckOutput
	c.Stdout = &out
	c.Stderr = &out
	err := c.Run()
	// A check owns its process group, including children left after the shell exits.
	if c.Process != nil {
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	r.Ended = time.Now()
	r.Output = out.String()
	r.Truncated = out.truncated
	r.Status = "failed"
	if c.ProcessState != nil {
		r.Exit = c.ProcessState.ExitCode()
	}
	if err != nil {
		r.Error = err.Error()
	} else {
		r.Status = "passed"
	}
	if ctx.Err() != nil {
		r.Status = "cancelled"
		r.Error = ctx.Err().Error()
	}
}
