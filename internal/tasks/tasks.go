// Package tasks runs each piece of agent work in a git worktree of its own,
// on a branch of its own, so agents working in one repository in parallel
// never overwrite each other. A task is merged back into the branch it
// started from (fast-forward, or a merge commit, never a force) or
// discarded after the user has seen what that loses.
package tasks

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/diffscan"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type State string

const (
	Active    State = "open"
	Merged    State = "merged"
	Discarded State = "discarded"
	Archived  State = "archived"
)

type Task struct {
	CodexReasoning     string          `json:"codexReasoning,omitempty"`
	Workflow           []WorkflowEntry `json:"workflow,omitempty"`
	ID                 string          `json:"id"`
	Title              string          `json:"title"`
	Prompt             string          `json:"prompt"`
	Agent              string          `json:"agent"`
	Model              string          `json:"model,omitempty"`
	CodexPermission    string          `json:"codexPermission,omitempty"`
	PermissionRevision string          `json:"permissionRevision,omitempty"`
	BoardID            string          `json:"boardId,omitempty"`
	Repo               string          `json:"repo"`       // the repository's main checkout
	Base               string          `json:"base"`       // the branch it started from, and merges into
	BaseCommit         string          `json:"baseCommit"` // where it started
	FinalTaskSHA       string          `json:"finalTaskSha,omitempty"`
	IntegrationSHA     string          `json:"integrationSha,omitempty"`
	Branch             string          `json:"branch"`
	Worktree           string          `json:"worktree"`
	Created            time.Time       `json:"created"`
	State              State           `json:"state"`
	ArchivedAt         time.Time       `json:"archivedAt,omitzero"`
	Note               string          `json:"note,omitempty"`     // how it was merged, or what was left
	IssueURL           string          `json:"issueUrl,omitempty"` // linked GitHub issue; retained after merge/discard
	Leftover           bool            `json:"leftover,omitempty"` // merged, but its worktree or branch is still there
	// Ended is when it was merged or discarded, and Langs the languages its
	// changes were in, most changed files first: the track record the
	// router weighs.
	Ended time.Time `json:"ended,omitzero"`
	Langs []string  `json:"langs,omitempty"`
	// Lang is the repository's main language when it started: the work's
	// language, whether or not the task changed any file.
	Lang string `json:"lang,omitempty"`
}

// languages names files by their extension; the rest is not a language.
var languages = map[string]string{
	".go": "Go", ".ts": "TypeScript", ".tsx": "TypeScript", ".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript",
	".svelte": "Svelte", ".vue": "Vue", ".py": "Python", ".rs": "Rust", ".java": "Java", ".kt": "Kotlin", ".rb": "Ruby",
	".sh": "Shell", ".bash": "Shell", ".zsh": "Shell", ".yaml": "YAML", ".yml": "YAML", ".tf": "Terraform", ".md": "Markdown",
	".css": "CSS", ".scss": "CSS", ".html": "HTML", ".sql": "SQL", ".c": "C", ".h": "C", ".cpp": "C++", ".cc": "C++", ".hpp": "C++",
	".cs": "C#", ".php": "PHP", ".lua": "Lua", ".nix": "Nix", ".swift": "Swift", ".toml": "TOML", ".json": "JSON",
}

// formats are the files that are data and text, not code: a Go operator
// with more YAML than Go is a Go repository.
var formats = map[string]bool{"YAML": true, "JSON": true, "TOML": true, "Markdown": true}

// RepoLang is a repository's main language by its tracked files, code before
// data and text: what a task there is most likely to change. "" when it
// cannot tell.
func RepoLang(dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "ls-files").Output()
	if err != nil {
		return ""
	}
	files := strings.Split(string(out), "\n")
	if len(files) > 50000 {
		files = files[:50000]
	}
	ls := Langs(files)
	for _, l := range ls {
		if !formats[l] {
			return l
		}
	}
	if len(ls) > 0 {
		return ls[0]
	}
	return ""
}

// Langs are the languages of files, most files first, at most three.
func Langs(files []string) []string {
	n := map[string]int{}
	for _, f := range files {
		base := filepath.Base(f)
		l := languages[strings.ToLower(filepath.Ext(base))]
		switch {
		case base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile."):
			l = "Docker"
		case base == "Makefile":
			l = "Make"
		}
		if l != "" {
			n[l]++
		}
	}
	var out []string
	for l := range n {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool {
		if n[out[i]] != n[out[j]] {
			return n[out[i]] > n[out[j]]
		}
		return out[i] < out[j]
	})
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// changedFiles are the files a task changed: committed on its branch since
// it left its base (the merge base, so a rebase onto a newer base counts
// none of the base's own), and in its worktree when it is still there.
func changedFiles(t Task) []string {
	var files []string
	add := func(out string, err error) {
		if err == nil {
			for _, l := range strings.Split(out, "\n") {
				if l = strings.TrimSpace(l); l != "" {
					files = append(files, l)
				}
			}
		}
	}
	from := t.BaseCommit
	if mb, err := git(t.Repo, "merge-base", "refs/heads/"+t.Base, "refs/heads/"+t.Branch); err == nil && mb != "" {
		from = mb
	}
	add(git(t.Repo, "diff", "--name-only", from, "refs/heads/"+t.Branch))
	if _, err := os.Stat(t.Worktree); err == nil {
		add(git(t.Worktree, "diff", "--name-only", "HEAD"))
		add(git(t.Worktree, "ls-files", "--others", "--exclude-standard"))
	}
	return files
}

// Store keeps tasks in tasks.json and their worktrees under worktrees/, both
// in Hivemind's data directory. The app and the hive CLI both write it, so
// every change holds a file lock across processes.
type Store struct {
	dir string
	mu  sync.Mutex
}

func Open(dataDir string) *Store { return &Store{dir: dataDir} }

func (s *Store) file() string { return filepath.Join(s.dir, "tasks.json") }

// withLock runs f holding the store's lock, exclusive or shared, in this
// process and across processes.
func (s *Store) withLock(exclusive bool, f func() error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	lf, err := os.OpenFile(filepath.Join(s.dir, "tasks.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lf.Close()
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	if err := syscall.Flock(int(lf.Fd()), how); err != nil {
		return err
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
	return f()
}

// load reads the tasks. A file that does not parse is an error: read as
// empty, the next save would write every task away.
func (s *Store) load() ([]Task, error) {
	b, err := os.ReadFile(s.file())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ts []Task
	if err := json.Unmarshal(b, &ts); err != nil {
		return nil, fmt.Errorf("%s is damaged (%v); fix or move it, Hivemind will not overwrite it", s.file(), err)
	}
	return ts, nil
}

func (s *Store) save(ts []Task) error {
	b, err := json.MarshalIndent(ts, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "tasks-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), s.file()); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	dir, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// List is every task, newest first.
func (s *Store) List() ([]Task, error) {
	var ts []Task
	err := s.withLock(false, func() (err error) { ts, err = s.load(); return })
	sort.SliceStable(ts, func(i, j int) bool { return ts[i].Created.After(ts[j].Created) })
	return ts, err
}

func (s *Store) Get(id string) (Task, error) {
	ts, err := s.List()
	if err != nil {
		return Task{}, err
	}
	for _, t := range ts {
		if t.ID == id {
			return t, nil
		}
	}
	return Task{}, fmt.Errorf("no task %s", id)
}

func (s *Store) update(id string, f func(*Task)) error {
	return s.withLock(true, func() error {
		ts, err := s.load()
		if err != nil {
			return err
		}
		for i := range ts {
			if ts[i].ID == id {
				f(&ts[i])
				return s.save(ts)
			}
		}
		return fmt.Errorf("no task %s", id)
	})
}

func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	c.Env = taskCommandEnv()
	out, err := c.CombinedOutput()
	if err != nil {
		return strings.TrimSpace(string(out)), fmt.Errorf("git %s: %s", args[0], firstLine(string(out), err))
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func firstLine(out string, err error) string {
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			return l
		}
	}
	return err.Error()
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slug is a branch-safe name from the title: "Fix the flaky login test"
// becomes "fix-the-flaky-login-test".
func slug(title string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
		if i := strings.LastIndexByte(s, '-'); i > 20 {
			s = s[:i]
		}
	}
	if s == "" {
		s = "task"
	}
	return s
}

// Start makes the task's branch and worktree from the repository's current
// branch. The worktree starts from that branch's last commit: changes not
// yet committed in the main checkout are not in it.
func (s *Store) Start(dir, agentID, prompt, title string) (Task, error) {
	return s.StartIssue(dir, agentID, prompt, title, "")
}

// StartIssue records the source with the task, under the same lock as creation.
// An already open assignment is refused, including after an app restart.
func (s *Store) StartIssue(dir, agentID, prompt, title, issueURL string) (Task, error) {
	return s.StartIssueModel(dir, agentID, prompt, title, issueURL, "")
}

func (s *Store) StartIssueModel(dir, agentID, prompt, title, issueURL, model string) (Task, error) {
	return s.StartQueuedIssue(dir, agentID, prompt, title, issueURL, model, "", "")
}

type IssueLaunch struct{ CodexPermission, PermissionRevision, CodexReasoning string }

func (s *Store) StartQueuedIssue(dir, agentID, prompt, title, issueURL, model, boardID, expectedBranch string, choices ...IssueLaunch) (Task, error) {
	var choice IssueLaunch
	if len(choices) > 0 {
		choice = choices[0]
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return Task{}, errors.New("a task needs a prompt")
	}
	if title == "" {
		title = strings.SplitN(prompt, "\n", 2)[0]
		if r := []rune(title); len(r) > 72 {
			title = string(r[:71]) + "…"
		}
	}
	repo, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Task{}, fmt.Errorf("%s is not in a git repository", dir)
	}
	base, err := git(repo, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return Task{}, fmt.Errorf("%s is not on a branch; check one out to start a task from it", repo)
	}
	if expectedBranch != "" && base != expectedBranch {
		return Task{}, errors.New("checkout branch changed since issue review; return to the issue and review its new base")
	}
	commit, err := git(repo, "rev-parse", "HEAD")
	if err != nil {
		return Task{}, err
	}
	var t Task
	err = s.withLock(true, func() error {
		ts, err := s.load()
		if err != nil {
			return err
		}
		if issueURL != "" {
			for _, existing := range ts {
				if strings.EqualFold(existing.IssueURL, issueURL) && existing.State == Active {
					return fmt.Errorf("issue already has task %s; open it in Work instead", existing.ID)
				}
			}
		}
		name := slug(title)
		branch, wt := "", ""
		for i := 1; ; i++ {
			n := name
			if i > 1 {
				n = fmt.Sprintf("%s-%d", name, i)
			}
			branch = "hive/" + n
			wt = filepath.Join(s.dir, "worktrees", filepath.Base(repo)+"-"+n)
			_, refErr := git(repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
			if _, statErr := os.Stat(wt); refErr != nil && os.IsNotExist(statErr) {
				break
			}
		}
		if err := os.MkdirAll(filepath.Dir(wt), 0o700); err != nil {
			return err
		}
		if _, err := git(repo, "worktree", "add", "-q", "-b", branch, wt, commit); err != nil {
			return err
		}
		var id [6]byte
		rand.Read(id[:])
		t = Task{ID: hex.EncodeToString(id[:]), Title: title, Prompt: prompt, Agent: agentID, Model: model, BoardID: boardID, Repo: repo, Base: base,
			CodexPermission: choice.CodexPermission, PermissionRevision: choice.PermissionRevision, CodexReasoning: choice.CodexReasoning,
			BaseCommit: commit, Branch: branch, Worktree: wt, Created: time.Now(), State: Active, Lang: RepoLang(repo), IssueURL: issueURL}
		return s.save(append(ts, t))
	})
	return t, err
}

// onBranch checks the worktree is there and still on the task's branch: an
// agent that switched or detached would have its work reviewed under one
// name and merged, or lost, under another.
func onBranch(t Task) error {
	if _, err := os.Stat(t.Worktree); err != nil {
		return fmt.Errorf("the worktree %s is gone", t.Worktree)
	}
	head, err := git(t.Worktree, "symbolic-ref", "-q", "HEAD")
	if err != nil {
		return fmt.Errorf("the worktree is not on a branch (HEAD detached); switch it back to %s", t.Branch)
	}
	if head != "refs/heads/"+t.Branch {
		return fmt.Errorf("the worktree is on %s now, not %s; switch it back", strings.TrimPrefix(head, "refs/heads/"), t.Branch)
	}
	return nil
}

// Diff is the task's work against where it started.
type Diff struct {
	Tip       string   `json:"tip"`       // the branch's commit: what a merge of this diff merges
	Commits   []string `json:"commits"`   // one line each, newest first
	Files     []string `json:"files"`     // changed tracked files, committed or not
	Untracked []string `json:"untracked"` // new files not yet added
	Dirty     bool     `json:"dirty"`     // something not committed
	Patch     string   `json:"patch"`
	Truncated bool     `json:"truncated"`
}

const maxPatch = 400 << 10

func lines(out string) []string {
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func (s *Store) Diff(id string) (Diff, error) {
	t, err := s.Get(id)
	if err != nil {
		return Diff{}, err
	}
	if t.State != Active {
		return Diff{}, fmt.Errorf("task is %s", t.State)
	}
	if err := onBranch(t); err != nil {
		return Diff{}, err
	}
	var d Diff
	if d.Tip, err = git(t.Worktree, "rev-parse", "HEAD"); err != nil {
		return Diff{}, err
	}
	out, err := git(t.Worktree, "log", "--format=%h %s", t.BaseCommit+"..HEAD")
	if err != nil {
		return Diff{}, err
	}
	d.Commits = lines(out)
	if out, err = git(t.Worktree, "diff", "--name-only", t.BaseCommit); err != nil {
		return Diff{}, err
	}
	d.Files = lines(out)
	if out, err = git(t.Worktree, "ls-files", "--others", "--exclude-standard"); err != nil {
		return Diff{}, err
	}
	d.Untracked = lines(out)
	st, err := git(t.Worktree, "status", "--porcelain")
	if err != nil {
		return Diff{}, err
	}
	d.Dirty = st != ""
	patch, err := git(t.Worktree, "diff", t.BaseCommit)
	if err != nil {
		return Diff{}, err
	}
	if len(patch) > maxPatch {
		patch, d.Truncated = patch[:maxPatch], true
	}
	d.Patch = patch
	return d, nil
}

// Result says how a merge went.
type Result struct {
	How  string `json:"how"`  // "fast-forward" or "merge commit"
	Into string `json:"into"` // the checkout or ref merged into
}

type wtInfo struct{ path, branch string }

func worktrees(repo string) ([]wtInfo, error) {
	out, err := git(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var ws []wtInfo
	for _, l := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			ws = append(ws, wtInfo{path: p})
		} else if b, ok := strings.CutPrefix(l, "branch "); ok && len(ws) > 0 {
			ws[len(ws)-1].branch = strings.TrimPrefix(b, "refs/heads/")
		}
	}
	return ws, nil
}

// busy says what is in progress in a checkout: a merge, a rebase, a bisect,
// a cherry-pick or a revert. Hivemind merges into none of those.
func busy(path string) string {
	gd, err := git(path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return ""
	}
	for f, what := range map[string]string{"MERGE_HEAD": "a merge", "rebase-merge": "a rebase", "rebase-apply": "a rebase",
		"BISECT_LOG": "a bisect", "CHERRY_PICK_HEAD": "a cherry-pick", "REVERT_HEAD": "a revert"} {
		if _, err := os.Stat(filepath.Join(gd, f)); err == nil {
			return what
		}
	}
	return ""
}

// Merge brings the task's committed work into its base branch, then removes
// its worktree and branch. seen is the commit the user reviewed: commits
// added since are not merged unseen. It never forces: uncommitted work in
// the task, changes or an operation in progress in the checkout it merges
// into, or a conflict stop it, and a conflicted merge is aborted so nothing
// is left half done.
func (s *Store) Merge(id, seen string) (Result, error) {
	t, err := s.Get(id)
	if err != nil {
		return Result{}, err
	}
	checkLock, err := s.checkLock(t)
	if err != nil {
		return Result{}, err
	}
	defer unlockCheck(checkLock)
	repoLock, err := s.repoMergeLock(t)
	if err != nil {
		return Result{}, err
	}
	defer unlockCheck(repoLock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return Result{}, err
	}
	if t.State != Active {
		return Result{}, fmt.Errorf("task is %s", t.State)
	}
	if err := onBranch(t); err != nil {
		return Result{}, err
	}
	st, err := git(t.Worktree, "status", "--porcelain")
	if err != nil {
		return Result{}, err
	}
	if st != "" {
		return Result{}, errors.New("the task has uncommitted changes; have the agent commit them, or discard the task")
	}
	tip, err := git(t.Repo, "rev-parse", "refs/heads/"+t.Branch)
	if err != nil {
		return Result{}, err
	}
	if seen != "" && tip != seen {
		return Result{}, errors.New("the task has changed since you looked at it; look at the diff again")
	}
	ws, err := worktrees(t.Repo)
	if err != nil {
		return Result{}, err
	}
	co := ""
	for _, w := range ws {
		if b := busy(w.path); b != "" {
			return Result{}, fmt.Errorf("%s is in progress in %s; finish it first", b, w.path)
		}
		if w.branch == t.Base {
			co = w.path
		}
	}
	command, err := s.RequiredCommand(id)
	if err != nil {
		return Result{}, err
	}
	if err := s.RequireCheck(id, command); err != nil {
		return Result{}, fmt.Errorf("cannot merge: %w", err)
	}
	scanConfig, err := diffscan.Load(userconfig.DefaultPath())
	if err != nil {
		return Result{}, err
	}
	mergeBase, err := checkGit(t.Repo, "merge-base", "refs/heads/"+t.Base, tip)
	if err != nil {
		return Result{}, err
	}
	scan, err := diffscan.Scan(t.Repo, strings.TrimSpace(string(mergeBase)), tip, scanConfig)
	if err != nil {
		return Result{}, fmt.Errorf("merge scan unavailable: %w", err)
	}
	if len(scan.Findings) > 0 {
		return Result{}, errors.New(scan.Message())
	}
	// Scanning and checks refer to the same exact commit and base. A concurrent
	// external edit invalidates the result; the app's per-task lock also keeps
	// its own check/discard/merge operations from overlapping.
	if err := s.RequireCheck(id, command); err != nil {
		return Result{}, err
	}
	langs := Langs(changedFiles(t)) // before the worktree goes
	res := Result{}
	var integration *IntegrationRecord
	if co != "" {
		st, err := git(co, "status", "--porcelain", "--untracked-files=no")
		if err != nil {
			return Result{}, err
		}
		if st != "" {
			return Result{}, fmt.Errorf("%s has changes of its own on %s; commit or stash them first", co, t.Base)
		}
		branch, err := checkGit(co, "symbolic-ref", "-q", "HEAD")
		if err != nil || strings.TrimSpace(string(branch)) != "refs/heads/"+t.Base {
			return Result{}, errors.New("destination branch changed; review integration again")
		}
		if err := s.RequireCheck(id, command); err != nil {
			return Result{}, err
		}
		res.Into = co
		integration, err = s.beginIntegration(t, tip)
		if err != nil {
			return Result{}, err
		}
		if _, err := git(co, "merge", "--ff-only", "-q", tip); err == nil {
			res.How = "fast-forward"
		} else if _, err := git(co, "merge", "--no-ff", "--no-edit", "-q", "-m", "Merge task: "+t.Title, tip); err == nil {
			res.How = "merge commit"
		} else {
			// Only this merge is aborted: nothing was in progress before it.
			conflicts, _ := git(co, "diff", "--name-only", "--diff-filter=U")
			if busy(co) == "a merge" {
				git(co, "merge", "--abort")
			}
			if conflicts != "" {
				return Result{}, fmt.Errorf("the task conflicts with %s in %s; nothing was merged", t.Base, strings.ReplaceAll(conflicts, "\n", ", "))
			}
			return Result{}, err
		}
	} else {
		// The base is checked out nowhere: move it only if that is a
		// fast-forward, from the value just checked.
		old, err := git(t.Repo, "rev-parse", "refs/heads/"+t.Base)
		if err != nil {
			return Result{}, err
		}
		if _, err := git(t.Repo, "merge-base", "--is-ancestor", old, tip); err != nil {
			return Result{}, fmt.Errorf("%s has moved on and is not checked out anywhere; check it out to merge with a commit", t.Base)
		}
		integration, err = s.beginIntegration(t, tip)
		if err != nil {
			return Result{}, err
		}
		if _, err := git(t.Repo, "update-ref", "refs/heads/"+t.Base, tip, old); err != nil {
			return Result{}, err
		}
		res.How, res.Into = "fast-forward", "refs/heads/"+t.Base
	}
	if err := s.finishIntegration(t, integration); err != nil {
		return res, err
	}
	note, leftover := res.How+" into "+t.Base, false
	if _, err := git(t.Repo, "worktree", "remove", t.Worktree); err != nil {
		note, leftover = note+"; the worktree was left in place: "+err.Error(), true
	} else if _, err := git(t.Repo, "branch", "-d", t.Branch); err != nil {
		note, leftover = note+"; the branch was kept: "+err.Error(), true
	}
	return res, s.update(id, func(x *Task) {
		x.FinalTaskSHA, x.IntegrationSHA = integration.TaskSHA, integration.ResultSHA
		x.State, x.Note, x.Leftover, x.Ended, x.Langs = Merged, note, leftover, time.Now(), langs
	})
}

// Loss is what discarding a task throws away, and a fingerprint of it: a
// discard of anything else (an agent committed since) is refused.
type Loss struct {
	Commits     []string `json:"commits"`     // on the task's branch only
	Uncommitted []string `json:"uncommitted"` // changed or new files in its worktree
	Ignored     []string `json:"ignored"`     // files git ignores (.env, build output), removed with the worktree
	Fingerprint string   `json:"fingerprint"`
}

// Losses fails rather than say "nothing" when git cannot tell.
func (s *Store) Losses(id string) (Loss, error) {
	t, err := s.Get(id)
	if err != nil {
		return Loss{}, err
	}
	var l Loss
	tip, err := git(t.Repo, "rev-parse", "refs/heads/"+t.Branch)
	if err != nil {
		return Loss{}, err
	}
	out, err := git(t.Repo, "log", "--format=%h %s", "refs/heads/"+t.Branch, "--not", "refs/heads/"+t.Base)
	if err != nil {
		return Loss{}, fmt.Errorf("cannot tell what is on %s and nowhere else: %v", t.Branch, err)
	}
	l.Commits = lines(out)
	status := ""
	if _, err := os.Stat(t.Worktree); err == nil {
		if status, err = git(t.Worktree, "status", "--porcelain", "--ignored"); err != nil {
			return Loss{}, err
		}
		for _, line := range lines(status) {
			switch {
			case len(line) <= 3:
			case strings.HasPrefix(line, "!! "):
				l.Ignored = append(l.Ignored, line[3:])
			default:
				l.Uncommitted = append(l.Uncommitted, line[3:])
			}
		}
	}
	h := sha256.New()
	// Review authority belongs to this retained task, not just identical Git
	// contents in another branch. JSON keeps path/branch boundaries unambiguous.
	identity, _ := json.Marshal([]string{t.ID, t.Repo, t.Worktree, t.Branch, t.Base, t.BaseCommit})
	h.Write(identity)
	io.WriteString(h, "\n"+tip+"\n"+status+"\n")
	if len(l.Uncommitted) > 0 {
		if err := hashDirty(h, t.Worktree); err != nil {
			return Loss{}, err
		}
	}
	for _, p := range l.Ignored {
		if err := hashIgnored(h, t.Worktree, p); err != nil {
			return Loss{}, err
		}
	}
	l.Fingerprint = hex.EncodeToString(h.Sum(nil)[:8])
	return l, nil
}

// ignoredWalk bounds how many entries of ignored directories are looked at:
// a dependency tree can hold hundreds of thousands. Past it, only a change
// in the first ones is noticed.
const ignoredWalk = 100_000

// hashIgnored adds the name, size and modification time of everything
// under an ignored path, not its content: ignored trees are often large,
// and a write changes the time.
func hashIgnored(h io.Writer, worktree, path string) error {
	root := filepath.Join(worktree, strings.TrimSuffix(path, "/"))
	n := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Fprintf(h, "%s unreadable\x00", p)
			return nil
		}
		if n++; n > ignoredWalk {
			return filepath.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(worktree, p)
		fmt.Fprintf(h, "%s %o %d %d\x00", rel, info.Mode(), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	return err
}

// hashDirty adds what each changed or new file in a worktree holds, file by
// file (an untracked directory listed as one), so a further edit to a file
// already dirty changes the fingerprint though its status line does not.
func hashDirty(h io.Writer, worktree string) error {
	out, err := git(worktree, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return err
	}
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		if e[0] == 'R' || e[0] == 'C' {
			i++ // -z puts a rename's source in the next entry
		}
		path := e[3:]
		fmt.Fprintf(h, "%s\x00", path)
		full := filepath.Join(worktree, path)
		st, err := os.Lstat(full)
		switch {
		case err != nil:
			io.WriteString(h, "gone\x00")
		case st.Mode()&os.ModeSymlink != 0:
			target, _ := os.Readlink(full)
			fmt.Fprintf(h, "link %s\x00", target)
		case st.Mode().IsRegular():
			f, err := os.Open(full)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "file %o %d\x00", st.Mode().Perm(), st.Size())
			_, err = io.Copy(h, f)
			f.Close()
			if err != nil {
				return err
			}
		default:
			fmt.Fprintf(h, "other %s\x00", st.Mode().Type())
		}
	}
	return nil
}

// Discard removes the worktree, uncommitted work included, and deletes the
// branch. fingerprint is what the user saw in Losses; it must still hold.
// Only a hive/ branch and a worktree Hivemind made, registered to that
// branch, are ever removed.
func (s *Store) Discard(id, fingerprint string) error {
	t, err := s.Get(id)
	if err != nil {
		return err
	}
	checkLock, err := s.checkLock(t)
	if err != nil {
		return err
	}
	defer unlockCheck(checkLock)
	t, err = s.refreshOperationTask(t)
	if err != nil {
		return err
	}
	if t.State != Active && !t.Leftover {
		return fmt.Errorf("task is %s", t.State)
	}
	if !s.owns(t.Worktree) {
		return fmt.Errorf("%s is not one of Hivemind's worktrees; refusing to remove it", t.Worktree)
	}
	if !strings.HasPrefix(t.Branch, "hive/") {
		return fmt.Errorf("%s is not a task branch; refusing to delete it", t.Branch)
	}
	l, err := s.Losses(id)
	if err != nil {
		return err
	}
	if l.Fingerprint != fingerprint {
		return errors.New("the task has changed since you looked at what discarding loses; look again")
	}
	var langs []string
	if t.State == Active {
		langs = Langs(changedFiles(t)) // before the worktree goes
	}
	if _, err := os.Stat(t.Worktree); err == nil {
		ws, err := worktrees(t.Repo)
		if err != nil {
			return err
		}
		registered := false
		for _, w := range ws {
			registered = registered || (w.path == t.Worktree && w.branch == t.Branch)
		}
		if !registered {
			return fmt.Errorf("%s is not the worktree of %s; refusing to remove it", t.Worktree, t.Branch)
		}
		if _, err := git(t.Repo, "worktree", "remove", "--force", t.Worktree); err != nil {
			return err
		}
	} else {
		git(t.Repo, "worktree", "prune")
	}
	if _, err := git(t.Repo, "branch", "-D", t.Branch); err != nil && !strings.Contains(err.Error(), "not found") {
		return err
	}
	return s.update(id, func(x *Task) {
		if x.State == Active {
			x.State, x.Ended, x.Langs = Discarded, time.Now(), langs
		}
		x.Leftover = false
	})
}

// owns reports whether path is a worktree Hivemind made: directly in its
// worktrees directory. A record pointing anywhere else is not acted on.
func (s *Store) owns(path string) bool {
	root, err := filepath.Abs(filepath.Join(s.dir, "worktrees"))
	if err != nil {
		return false
	}
	p, err := filepath.Abs(path)
	return err == nil && filepath.Dir(p) == root && filepath.Base(p) != "." && filepath.Base(p) != ".."
}
