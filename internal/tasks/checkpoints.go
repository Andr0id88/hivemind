package tasks

// Worktree checkpoints are deliberately separate from conversation rewind.
// Automatic capture requires an explicit provider callback and session grant;
// terminal bytes and transcript observations never imply a turn boundary.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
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
