package tasks

// Worktree checkpoints are deliberately separate from conversation rewind.
// Automatic capture requires an explicit provider callback and session grant;
// terminal bytes and transcript observations never imply a turn boundary.
import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/changes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

const checkpointBytes = 32 << 20
const checkpointFiles = 2000
const checkpointCount = 12

type Checkpoint struct {
	ID        string    `json:"id"`
	SessionID string    `json:"sessionId,omitempty"`
	PromptID  string    `json:"promptId,omitempty"`
	Created   time.Time `json:"created"`
	Kind      string    `json:"kind"`
	Head      string    `json:"head"`
	Files     int       `json:"files"`
	Bytes     int       `json:"bytes"`
	Excluded  []string  `json:"excluded"`
}
type checkpointFile struct {
	Data    []byte
	Mode    uint32
	Missing bool
	Tracked bool
}
type checkpointState struct {
	Repo         string
	Worktree     string
	GitDir       string
	Branch       string
	Head         string
	Index        []byte
	IndexEntries string
	Blobs        map[string][]byte
	Files        map[string]checkpointFile
	Excluded     []string
}
type checkpointRecord struct {
	Checkpoint
	State  checkpointState
	Digest string
}
type CheckpointChange struct {
	Path       string `json:"path"`
	Action     string `json:"action"`
	Before     string `json:"before"`
	After      string `json:"after"`
	Patch      string `json:"patch"`
	Limited    bool   `json:"limited"`
	BeforeMode string `json:"beforeMode"`
	AfterMode  string `json:"afterMode"`
}
type CheckpointReview struct {
	Checkpoint   Checkpoint         `json:"checkpoint"`
	Revision     string             `json:"revision"`
	Changes      []CheckpointChange `json:"changes"`
	Preserved    []string           `json:"preserved"`
	IndexChanged bool               `json:"indexChanged"`
	IndexPatch   string             `json:"indexPatch"`
}
type CheckpointRestore struct {
	Backup  string `json:"backup"`
	Journal string `json:"journal"`
	Message string `json:"message"`
}

func checkpointHash(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func safeCheckpointPath(name string) bool {
	if !utf8.ValidString(name) || name == "" || !filepath.IsLocal(name) || filepath.Clean(name) != name {
		return false
	}
	for _, p := range strings.Split(name, string(os.PathSeparator)) {
		if strings.EqualFold(p, ".git") {
			return false
		}
	}
	return true
}

var errCheckpointExcluded = errors.New("excluded checkpoint path")

func checkpointRegularPath(root *os.Root, name string) error {
	if !safeCheckpointPath(name) {
		return errors.New("unsafe checkpoint path")
	}
	parts := strings.Split(name, string(os.PathSeparator))
	for i := range parts {
		st, e := root.Lstat(filepath.Join(parts[:i+1]...))
		if os.IsNotExist(e) {
			return nil
		}
		if e != nil {
			return e
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlink %s", errCheckpointExcluded, name)
		}
		if i < len(parts)-1 && !st.IsDir() {
			return fmt.Errorf("%w: non-directory parent %s", errCheckpointExcluded, name)
		}
	}
	return nil
}
func checkpointGit(dir string, input []byte, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false", "--no-pager", "-C", dir}, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	if input != nil {
		c.Stdin = bytes.NewReader(input)
	}
	out, e := c.StdoutPipe()
	if e != nil {
		return nil, e
	}
	var stderr limitedCheckOutput
	c.Stderr = &stderr
	if e = c.Start(); e != nil {
		return nil, e
	}
	b, e := io.ReadAll(io.LimitReader(out, checkpointBytes+1))
	if len(b) > checkpointBytes {
		c.Process.Kill()
	}
	wait := c.Wait()
	if e != nil {
		return nil, e
	}
	if len(b) > checkpointBytes {
		return nil, errors.New("checkpoint Git data exceeds 32 MiB")
	}
	if wait != nil {
		return nil, fmt.Errorf("checkpoint Git: %s: %w", stderr.String(), wait)
	}
	return b, nil
}
func captureCheckpoint(t Task) (checkpointState, error) {
	for _, value := range []string{t.Repo, t.Worktree, t.Branch} {
		if !utf8.ValidString(value) {
			return checkpointState{}, errors.New("checkpoint paths must be valid UTF-8")
		}
	}
	v := checkpointState{Repo: t.Repo, Worktree: t.Worktree, Branch: t.Branch, Files: map[string]checkpointFile{}, Blobs: map[string][]byte{}, Excluded: []string{}}
	get := func(args ...string) (string, error) {
		b, e := checkGit(t.Worktree, args...)
		return strings.TrimSpace(string(b)), e
	}
	var e error
	if v.GitDir, e = get("rev-parse", "--absolute-git-dir"); e != nil {
		return v, e
	}
	if !utf8.ValidString(v.GitDir) {
		return v, errors.New("checkpoint Git directory must be valid UTF-8")
	}
	common, e := get("rev-parse", "--path-format=absolute", "--git-common-dir")
	if e != nil {
		return v, e
	}
	expected, e := checkGit(t.Repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if e != nil || common != strings.TrimSpace(string(expected)) {
		return v, errors.New("checkpoint repository identity changed")
	}
	branch, e := get("symbolic-ref", "-q", "HEAD")
	if e != nil || branch != "refs/heads/"+t.Branch {
		return v, errors.New("checkpoint task branch changed")
	}
	if v.Head, e = get("rev-parse", "HEAD"); e != nil {
		return v, e
	}
	for _, name := range []string{"MERGE_HEAD", "rebase-merge", "rebase-apply", "BISECT_LOG", "CHERRY_PICK_HEAD", "REVERT_HEAD", "index.lock"} {
		if _, e := os.Lstat(filepath.Join(v.GitDir, name)); e == nil {
			return v, fmt.Errorf("Git operation in progress: %s", name)
		} else if !os.IsNotExist(e) {
			return v, e
		}
	}
	split, e := get("rev-parse", "--shared-index-path")
	if e != nil {
		return v, e
	}
	if split != "" {
		return v, errors.New("split indexes are not supported by checkpoints")
	}
	v.Index, e = readCheckpointBytes(filepath.Join(v.GitDir, "index"))
	if e != nil {
		return v, e
	}
	stages, e := checkGit(t.Worktree, "ls-files", "--stage", "-z")
	if e != nil {
		return v, e
	}
	v.IndexEntries = strings.ReplaceAll(string(stages), "\x00", "\n")
	tracked := map[string]bool{}
	total := len(v.Index)
	if total > checkpointBytes {
		return v, errors.New("checkpoint index exceeds 32 MiB")
	}
	for _, entry := range strings.Split(string(stages), "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 || fields[2] != "0" {
			return v, errors.New("conflicted or invalid index cannot be checkpointed")
		}
		if !safeCheckpointPath(name) {
			return v, errors.New("unsafe index path")
		}
		tracked[name] = true
		if fields[0] == "160000" {
			return v, errors.New("submodule indexes are not supported by checkpoints")
		}
		if _, ok := v.Blobs[fields[1]]; !ok {
			b, e := checkpointGit(t.Worktree, nil, "cat-file", "blob", fields[1])
			if e != nil {
				return v, e
			}
			total += len(b)
			if total > checkpointBytes {
				return v, errors.New("checkpoint exceeds 32 MiB")
			}
			v.Blobs[fields[1]] = b
		}
	}
	names, e := checkGit(t.Worktree, "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	if e != nil {
		return v, e
	}
	ignored, e := checkGit(t.Worktree, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "--no-empty-directory", "-z")
	if e != nil {
		return v, e
	}
	for _, n := range strings.Split(string(ignored), "\x00") {
		if n != "" {
			if !utf8.ValidString(n) {
				return v, errors.New("excluded checkpoint paths must be valid UTF-8")
			}
			v.Excluded = append(v.Excluded, n+" (ignored)")
		}
	}
	if len(v.Excluded) > checkpointFiles {
		return v, errors.New("checkpoint exceeds 2000 excluded entries")
	}
	root, e := os.OpenRoot(t.Worktree)
	if e != nil {
		return v, e
	}
	defer root.Close()
	for _, n := range strings.Split(string(names), "\x00") {
		if n == "" {
			continue
		}
		if _, ok := v.Files[n]; ok {
			continue
		}
		if len(v.Files)+len(v.Excluded) >= checkpointFiles {
			return v, errors.New("checkpoint exceeds 2000 file entries")
		}
		if !safeCheckpointPath(n) {
			return v, errors.New("unsafe index path")
		}
		if e := checkpointRegularPath(root, n); e != nil {
			if !errors.Is(e, errCheckpointExcluded) {
				return v, e
			}
			v.Excluded = append(v.Excluded, n+" (symlink or unsupported path)")
			continue
		}
		st, e := root.Lstat(n)
		if os.IsNotExist(e) {
			v.Files[n] = checkpointFile{Missing: true, Tracked: tracked[n]}
			continue
		}
		if e != nil {
			return v, e
		}
		if !st.Mode().IsRegular() {
			v.Excluded = append(v.Excluded, n+" (not an ordinary file)")
			continue
		}
		if st.Size() > checkpointBytes {
			return v, errors.New("checkpoint file exceeds 32 MiB")
		}
		f, e := root.OpenFile(n, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if e != nil {
			return v, e
		}
		b, e := io.ReadAll(io.LimitReader(f, checkpointBytes+1))
		f.Close()
		if e != nil {
			return v, e
		}
		total += len(b)
		if total > checkpointBytes {
			return v, errors.New("checkpoint exceeds 32 MiB")
		}
		v.Files[n] = checkpointFile{Data: b, Mode: uint32(st.Mode().Perm()), Tracked: tracked[n]}
	}
	sort.Strings(v.Excluded)
	return v, nil
}
func readCheckpointBytes(path string) ([]byte, error) {
	f, e := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() || st.Size() > checkpointBytes*2 {
		return nil, errors.New("invalid checkpoint file size or type")
	}
	b, e := io.ReadAll(io.LimitReader(f, checkpointBytes*2+1))
	if len(b) > checkpointBytes*2 {
		return nil, errors.New("checkpoint record exceeds size limit")
	}
	return b, e
}
func (s *Store) checkpointDir(t Task) string { return filepath.Join(s.dir, "checkpoints", t.ID) }
func durableCheckpointJSON(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, "pending-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	d, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func (s *Store) checkpointTask(id string) (Task, *os.File, error) {
	t, e := s.Get(id)
	if e != nil {
		return t, nil, e
	}
	if !s.owns(t.Worktree) {
		return t, nil, errors.New("checkpoint requires an owned worktree")
	}
	lock, e := s.checkLock(t)
	if e != nil {
		return t, nil, e
	}
	t, e = s.refreshOperationTask(t)
	if e == nil && t.State != Active {
		e = errors.New("checkpoints require an open task")
	}
	if e != nil {
		unlockCheck(lock)
		return t, nil, e
	}
	return t, lock, nil
}
func (s *Store) saveCheckpoint(t Task, state checkpointState, kind string) (Checkpoint, error) {
	return s.saveCheckpointForTurn(t, state, kind, "", "")
}
func (s *Store) saveCheckpointForTurn(t Task, state checkpointState, kind, sessionID, promptID string) (Checkpoint, error) {
	entries, e := os.ReadDir(s.checkpointDir(t))
	if e != nil && !os.IsNotExist(e) {
		return Checkpoint{}, e
	}
	count := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			count++
		}
	}
	// Reserve one slot for recovery. Never silently prune a recovery copy.
	limit := checkpointCount
	if kind != "recovery" {
		limit--
	}
	if count >= limit {
		return Checkpoint{}, errors.New("checkpoint storage full (12 records); remove reviewed old checkpoints before continuing")
	}
	c := Checkpoint{SessionID: sessionID, PromptID: promptID, ID: fmt.Sprintf("%d", time.Now().UnixNano()), Created: time.Now(), Kind: kind, Head: state.Head, Files: len(state.Files), Excluded: state.Excluded}
	for _, f := range state.Files {
		c.Bytes += len(f.Data)
	}
	return c, durableCheckpointJSON(filepath.Join(s.checkpointDir(t), c.ID+".json"), checkpointRecord{Checkpoint: c, State: state, Digest: checkpointHash(state)})
}
func (s *Store) SaveCheckpoint(id string) (Checkpoint, error) {
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return Checkpoint{}, e
	}
	defer unlockCheck(lock)
	a, e := captureCheckpoint(t)
	if e != nil {
		return Checkpoint{}, e
	}
	b, e := captureCheckpoint(t)
	if e != nil {
		return Checkpoint{}, e
	}
	if checkpointHash(a) != checkpointHash(b) {
		return Checkpoint{}, errors.New("files changed while capturing; stop writers and retry")
	}
	return s.saveCheckpoint(t, a, "manual")
}
func (s *Store) loadCheckpoint(t Task, id string) (checkpointRecord, error) {
	var r checkpointRecord
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return r, errors.New("invalid checkpoint ID")
	}
	b, e := readCheckpointBytes(filepath.Join(s.checkpointDir(t), id+".json"))
	if e != nil {
		return r, e
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return r, e
	}
	if r.Digest == "" || r.Digest != checkpointHash(r.State) {
		return r, errors.New("checkpoint integrity check failed")
	}
	if r.ID != id || r.State.Repo != t.Repo || r.State.Worktree != t.Worktree || r.State.Branch != t.Branch {
		return r, errors.New("checkpoint does not match task")
	}
	for n := range r.State.Files {
		if !safeCheckpointPath(n) {
			return r, errors.New("unsafe checkpoint path")
		}
	}
	return r, nil
}
func (s *Store) Checkpoints(id string) ([]Checkpoint, error) {
	t, e := s.Get(id)
	if e != nil {
		return nil, e
	}
	entries, e := os.ReadDir(s.checkpointDir(t))
	if os.IsNotExist(e) {
		return []Checkpoint{}, nil
	}
	if e != nil {
		return nil, e
	}
	out := []Checkpoint{}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		r, e := s.loadCheckpoint(t, strings.TrimSuffix(entry.Name(), ".json"))
		if e != nil {
			return nil, e
		}
		out = append(out, r.Checkpoint)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
	return out, nil
}
func checkpointReview(r checkpointRecord, current checkpointState) (CheckpointReview, error) {
	v := CheckpointReview{Checkpoint: r.Checkpoint, Revision: checkpointHash(current), Changes: []CheckpointChange{}, Preserved: []string{}, IndexChanged: !bytes.Equal(r.State.Index, current.Index)}
	if r.State.Head != current.Head || r.State.GitDir != current.GitDir {
		return v, errors.New("HEAD or repository identity changed since checkpoint; commit history is never reset")
	}
	budget := 256 << 10
	if v.IndexChanged {
		v.IndexPatch, _ = changes.Compare("Git index entries", []byte(current.IndexEntries), []byte(r.State.IndexEntries))
	}
	for n, old := range r.State.Files {
		now, ok := current.Files[n]
		if !ok {
			now = checkpointFile{Missing: true}
			for _, excluded := range current.Excluded {
				excludedName := strings.TrimSuffix(excluded, " (ignored)")
				if strings.HasPrefix(excluded, n+" (") || (strings.HasSuffix(excludedName, "/") && strings.HasPrefix(n, excludedName)) {
					return v, fmt.Errorf("restore target is now excluded: %s", n)
				}
			}
		}
		if old.Missing == now.Missing && old.Mode == now.Mode && bytes.Equal(old.Data, now.Data) {
			continue
		}
		action := "restore"
		if old.Missing {
			action = "remove"
		}
		change := CheckpointChange{Path: n, Action: action, Before: checkpointHash(now), After: checkpointHash(old), BeforeMode: fmt.Sprintf("%04o", now.Mode), AfterMode: fmt.Sprintf("%04o", old.Mode)}
		if len(now.Data)+len(old.Data) <= budget {
			var e error
			change.Patch, e = changes.Compare(n, now.Data, old.Data)
			if e != nil {
				return v, e
			}
			budget -= len(now.Data) + len(old.Data)
		} else {
			change.Limited = true
		}
		if len(change.Patch) > 64<<10 {
			change.Patch = change.Patch[:64<<10]
			change.Limited = true
		}
		v.Changes = append(v.Changes, change)
	}
	for n := range current.Files {
		if _, ok := r.State.Files[n]; !ok {
			v.Preserved = append(v.Preserved, n)
		}
	}
	sort.Slice(v.Changes, func(i, j int) bool { return v.Changes[i].Path < v.Changes[j].Path })
	sort.Strings(v.Preserved)
	return v, nil
}
func (s *Store) ReviewCheckpoint(id, checkpoint string) (CheckpointReview, error) {
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return CheckpointReview{}, e
	}
	defer unlockCheck(lock)
	r, e := s.loadCheckpoint(t, checkpoint)
	if e != nil {
		return CheckpointReview{}, e
	}
	current, e := captureCheckpoint(t)
	if e != nil {
		return CheckpointReview{}, e
	}
	return checkpointReview(r, current)
}

// RestoreCheckpoint takes a durable recovery copy before its first write. A
// failed restore never discards that copy; the journal identifies what landed.
// guard is checked after acquiring the same operation lock as checks/merges.
func (s *Store) RestoreCheckpoint(id, checkpoint, revision string, guard func(string) error) (CheckpointRestore, error) {
	result := CheckpointRestore{}
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return result, e
	}
	defer unlockCheck(lock)
	if guard == nil {
		return result, errors.New("restore requires a stopped-session guard")
	}
	if e = guard(t.Worktree); e != nil {
		return result, e
	}
	saved, e := s.loadCheckpoint(t, checkpoint)
	if e != nil {
		return result, e
	}
	current, e := captureCheckpoint(t)
	if e != nil {
		return result, e
	}
	review, e := checkpointReview(saved, current)
	if e != nil {
		return result, e
	}
	if revision == "" || review.Revision != revision {
		return result, errors.New("worktree changed since review; review restore again")
	}
	backup, e := s.saveCheckpoint(t, current, "recovery")
	if e != nil {
		return result, e
	}
	result.Backup = backup.ID
	result.Journal = filepath.Join(s.checkpointDir(t), "restore-"+backup.ID+".journal")
	journal := checkpointRestoreJournal{Checkpoint: checkpoint, Backup: backup.ID, Phase: "prepared", Applied: []string{}}
	saveJournal := func() error { return durableCheckpointJSON(result.Journal, journal) }
	if e = saveJournal(); e != nil {
		return result, e
	}
	fail := func(err error) (CheckpointRestore, error) {
		journal.Phase = "interrupted"
		journal.Error = err.Error()
		je := saveJournal()
		return result, fmt.Errorf("restore interrupted: %w; recovery checkpoint %s, journal %s (journal write: %v)", err, result.Backup, result.Journal, je)
	}
	if e = guard(t.Worktree); e != nil {
		return fail(e)
	}
	fresh, e := captureCheckpoint(t)
	if e != nil {
		return fail(e)
	}
	if checkpointHash(fresh) != revision {
		return fail(errors.New("worktree changed before restore"))
	}
	// Git's conventional lock prevents an index writer from racing the install.
	indexLock := filepath.Join(current.GitDir, "index.lock")
	indexFile, e := newCheckpointIndexWriter(indexLock)
	if e != nil {
		return fail(e)
	}
	defer indexFile.cleanup()
	idx, e := readCheckpointBytes(filepath.Join(current.GitDir, "index"))
	if e != nil {
		return fail(e)
	}
	if !bytes.Equal(idx, current.Index) {
		return fail(errors.New("index changed before restore"))
	}
	root, e := os.OpenRoot(t.Worktree)
	if e != nil {
		return fail(e)
	}
	defer root.Close()
	// Recreate indexed blobs from the durable journal even after Git garbage
	// collection. hash-object does not run filters without --path/--filters.
	for want, data := range saved.State.Blobs {
		got, e := checkpointGit(t.Worktree, data, "hash-object", "-w", "--stdin")
		if e != nil {
			return fail(e)
		}
		if strings.TrimSpace(string(got)) != want {
			return fail(errors.New("checkpoint blob checksum mismatch"))
		}
	}
	journal.Phase = "restoring"
	if e = saveJournal(); e != nil {
		return fail(e)
	}
	for _, change := range review.Changes {
		if e = checkpointIdentity(t, current); e != nil {
			return fail(e)
		}
		name := change.Path
		target := saved.State.Files[name]
		if e = checkpointRegularPath(root, name); e != nil {
			return fail(e)
		}
		expected, exists := current.Files[name]
		st, statErr := root.Lstat(name)
		if statErr != nil && !os.IsNotExist(statErr) {
			return fail(statErr)
		}
		if (!exists || expected.Missing) && statErr == nil {
			return fail(fmt.Errorf("file appeared during restore: %s", name))
		}
		if exists && !expected.Missing {
			if statErr != nil || !st.Mode().IsRegular() {
				return fail(fmt.Errorf("file changed during restore: %s", name))
			}
			b, e := root.ReadFile(name)
			if e != nil {
				return fail(e)
			}
			if !bytes.Equal(b, expected.Data) || uint32(st.Mode().Perm()) != expected.Mode {
				return fail(fmt.Errorf("file changed during restore: %s", name))
			}
		}
		if target.Missing {
			if statErr == nil {
				if e = root.Remove(name); e != nil {
					return fail(e)
				}
			}
		} else {
			if e = root.MkdirAll(filepath.Dir(name), 0755); e != nil {
				return fail(e)
			}
			temp := filepath.Join(filepath.Dir(name), ".hivemind-restore-"+backup.ID)
			f, e := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(target.Mode))
			if e != nil {
				return fail(e)
			}
			_, e = f.Write(target.Data)
			if e == nil {
				e = f.Chmod(os.FileMode(target.Mode))
			}
			if e == nil {
				e = f.Sync()
			}
			ce := f.Close()
			if e == nil {
				e = ce
			}
			if e != nil {
				root.Remove(temp)
				return fail(e)
			}
			if e = root.Rename(temp, name); e != nil {
				root.Remove(temp)
				return fail(e)
			}
		}
		parent, e := root.Open(filepath.Dir(name))
		if e != nil {
			return fail(e)
		}
		e = parent.Sync()
		parent.Close()
		if e != nil {
			return fail(e)
		}
		journal.Applied = append(journal.Applied, name)
		if e = saveJournal(); e != nil {
			return fail(e)
		}
	}
	if e = checkpointIdentity(t, current); e != nil {
		return fail(e)
	}
	if _, e = indexFile.Write(saved.State.Index); e != nil {
		return fail(e)
	}
	if e = indexFile.Sync(); e != nil {
		return fail(e)
	}
	if e = indexFile.commit(filepath.Join(current.GitDir, "index")); e != nil {
		return fail(e)
	}
	gd, e := os.Open(current.GitDir)
	if e != nil {
		return fail(e)
	}
	e = gd.Sync()
	gd.Close()
	if e != nil {
		return fail(e)
	}
	journal.Phase = "complete"
	if e = saveJournal(); e != nil {
		return fail(e)
	}
	// A successful recovery resolves only journals for the exact backup restored.
	journals, e := s.checkpointJournals(t)
	if e != nil {
		return fail(e)
	}
	for path, old := range journals {
		if old.Backup == checkpoint && old.Phase != "complete" && old.Phase != "recovered" {
			old.Phase = "recovered"
			if e = durableCheckpointJSON(path, old); e != nil {
				return fail(e)
			}
		}
	}
	result.Message = "Worktree files and index restored. New paths were preserved. Conversation and external actions were not rewound. Tell the agent its files changed before resuming."
	return result, nil
}
func (s *Store) DeleteCheckpoint(id, checkpoint string) error {
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return e
	}
	defer unlockCheck(lock)
	if _, e = s.loadCheckpoint(t, checkpoint); e != nil {
		return e
	}

	journals, e := s.checkpointJournals(t)
	if e != nil {
		return e
	}
	for _, j := range journals {
		if j.Backup == checkpoint && j.Phase != "complete" && j.Phase != "recovered" {
			return errors.New("cannot delete the recovery checkpoint for an interrupted restore")
		}
	}
	if e = os.Remove(filepath.Join(s.checkpointDir(t), checkpoint+".json")); e != nil {
		return e
	}
	for path, j := range journals {
		if j.Backup == checkpoint {
			if e = os.Remove(path); e != nil {
				return e
			}
		}
	}
	return nil
}

func checkpointIdentity(t Task, state checkpointState) error {
	head, e := checkGit(t.Worktree, "rev-parse", "HEAD")
	if e != nil {
		return e
	}
	branch, e := checkGit(t.Worktree, "symbolic-ref", "-q", "HEAD")
	if e != nil {
		return e
	}
	if strings.TrimSpace(string(head)) != state.Head || strings.TrimSpace(string(branch)) != "refs/heads/"+state.Branch {
		return errors.New("HEAD or branch changed during restore; recovery copy retained")
	}
	return nil
}

// A successful rename consumes our lock. Cleanup must never unlink a later
// Git writer's lock at the same name, including on a failed/replaced-lock path.
type checkpointIndexWriter struct {
	*os.File
	path     string
	identity os.FileInfo
	owned    bool
}

func newCheckpointIndexWriter(path string) (*checkpointIndexWriter, error) {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, e
	}
	st, e := f.Stat()
	if e != nil {
		f.Close()
		return nil, e
	}
	return &checkpointIndexWriter{f, path, st, true}, nil
}
func (w *checkpointIndexWriter) cleanup() {
	defer w.File.Close()
	if !w.owned {
		return
	}
	st, e := os.Lstat(w.path)
	if e == nil && os.SameFile(w.identity, st) {
		os.Remove(w.path)
	}
	w.owned = false
}
func (w *checkpointIndexWriter) commit(destination string) error {
	st, e := os.Lstat(w.path)
	if e != nil {
		return e
	}
	if !os.SameFile(w.identity, st) {
		return errors.New("index lock ownership changed during restore")
	}
	if e = os.Rename(w.path, destination); e != nil {
		return e
	}
	w.owned = false
	return w.File.Close()
}

type checkpointRestoreJournal struct {
	Checkpoint string
	Backup     string
	Phase      string
	Applied    []string
	Error      string
}

func (s *Store) checkpointJournals(t Task) (map[string]checkpointRestoreJournal, error) {
	out := map[string]checkpointRestoreJournal{}
	entries, e := os.ReadDir(s.checkpointDir(t))
	if os.IsNotExist(e) {
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "restore-") || !strings.HasSuffix(entry.Name(), ".journal") {
			continue
		}
		path := filepath.Join(s.checkpointDir(t), entry.Name())
		b, e := readCheckpointBytes(path)
		if e != nil {
			return nil, e
		}
		var j checkpointRestoreJournal
		if e = json.Unmarshal(b, &j); e != nil {
			return nil, e
		}
		if j.Backup == "" || strings.Trim(j.Backup, "0123456789") != "" || entry.Name() != "restore-"+j.Backup+".journal" || j.Checkpoint == "" || strings.Trim(j.Checkpoint, "0123456789") != "" {
			return nil, errors.New("invalid checkpoint restore journal identity")
		}
		switch j.Phase {
		case "prepared", "restoring", "interrupted", "complete", "recovered":
		default:
			return nil, errors.New("invalid checkpoint restore journal phase")
		}
		out[path] = j
	}
	return out, nil
}
