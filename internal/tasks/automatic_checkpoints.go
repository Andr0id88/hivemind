package tasks

// Automatic capture grants belong to one explicitly launched task session.
// They prevent accidental cross-session association, not a malicious process
// running as the same OS user. Neither grants nor receipts store prompt text.
import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const automaticReceiptLimit = 256

type AutomaticCheckpointSession struct {
	Token     string    `json:"-"`
	TaskID    string    `json:"taskId"`
	SessionID string    `json:"sessionId"`
	Worktree  string    `json:"worktree"`
	Created   time.Time `json:"created"`
}
type AutomaticCheckpointStatus struct {
	TaskID       string    `json:"taskId"`
	SessionID    string    `json:"sessionId,omitempty"`
	Phase        string    `json:"phase"` // off, waiting, captured, error, revoked
	CheckpointID string    `json:"checkpointId,omitempty"`
	CapturedAt   time.Time `json:"capturedAt,omitzero"`
	Error        string    `json:"error,omitempty"`
	Created      time.Time `json:"created,omitzero"`
}
type automaticCheckpointReceipt struct {
	Phase        string
	CheckpointID string
	Fingerprint  string
	CapturedAt   time.Time
	Error        string
}
type automaticCheckpointGrant struct {
	TaskID, SessionID, TokenHash                                     string
	Repo, Worktree, ResolvedWorktree, Branch, GitDir, LaunchRevision string
	Created                                                          time.Time
	Revoked                                                          bool
	LastPromptID                                                     string
	LastError                                                        string
	Receipts                                                         map[string]automaticCheckpointReceipt
}
type automaticCheckpointDocument struct {
	Grant  automaticCheckpointGrant
	Digest string
}

func automaticCheckpointID(value string) bool {
	if len(value) == 0 || len(value) > 128 {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
func automaticTokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func (s *Store) automaticCheckpointPath(t Task) string {
	return filepath.Join(s.checkpointDir(t), "automatic.state")
}
func (s *Store) saveAutomaticCheckpointGrant(t Task, g automaticCheckpointGrant) error {
	return durableCheckpointJSON(s.automaticCheckpointPath(t), automaticCheckpointDocument{Grant: g, Digest: checkpointHash(g)})
}
func (s *Store) loadAutomaticCheckpointGrant(t Task) (automaticCheckpointGrant, error) {
	var d automaticCheckpointDocument
	b, e := readCheckpointBytes(s.automaticCheckpointPath(t))
	if e != nil {
		return d.Grant, e
	}
	if len(b) > 1<<20 {
		return d.Grant, errors.New("automatic checkpoint journal exceeds 1 MiB")
	}
	if e = json.Unmarshal(b, &d); e != nil {
		return d.Grant, fmt.Errorf("read automatic checkpoint journal: %w", e)
	}
	g := d.Grant
	if d.Digest == "" || d.Digest != checkpointHash(g) {
		return g, errors.New("automatic checkpoint journal integrity check failed")
	}
	if !filepath.IsAbs(g.ResolvedWorktree) || filepath.Clean(g.ResolvedWorktree) != g.ResolvedWorktree || g.TaskID != t.ID || !automaticCheckpointID(g.SessionID) || g.Created.IsZero() || g.Receipts == nil || len(g.Receipts) > automaticReceiptLimit {
		return g, errors.New("invalid automatic checkpoint session")
	}
	if !g.Revoked {
		if raw, e := hex.DecodeString(g.TokenHash); e != nil || len(raw) != sha256.Size {
			return g, errors.New("invalid automatic checkpoint grant")
		}
	}
	if len(g.Receipts) > 0 && g.LastPromptID == "" {
		return g, errors.New("automatic checkpoint latest receipt is missing")
	}
	if g.LastPromptID != "" {
		if _, ok := g.Receipts[g.LastPromptID]; !ok {
			return g, errors.New("automatic checkpoint receipt is missing")
		}
	}
	for id, r := range g.Receipts {
		if !automaticCheckpointID(id) {
			return g, errors.New("invalid automatic checkpoint prompt identity")
		}
		switch r.Phase {
		case "pending", "error":
		case "complete":
			if r.CheckpointID == "" || strings.Trim(r.CheckpointID, "0123456789") != "" || len(r.Fingerprint) != 64 || r.CapturedAt.IsZero() {
				return g, errors.New("invalid automatic checkpoint receipt")
			}
		default:
			return g, errors.New("invalid automatic checkpoint receipt phase")
		}
	}
	return g, nil
}
func automaticGrantMatchesTask(g automaticCheckpointGrant, t Task) error {
	if g.TaskID != t.ID || g.Repo != t.Repo || g.Worktree != t.Worktree || g.Branch != t.Branch || g.LaunchRevision != LaunchRevision(t) {
		return errors.New("task launch or worktree changed; start a new protected session")
	}
	return nil
}

// PrepareAutomaticCheckpoint must be called only after the service has verified
// that this task is stopped. Replacing a grant revokes its previous token while
// preserving all snapshots. A distinct session ID preserves receipt identity.
func (s *Store) PrepareAutomaticCheckpoint(id, sessionID string) (AutomaticCheckpointSession, error) {
	var result AutomaticCheckpointSession
	if !automaticCheckpointID(sessionID) {
		return result, errors.New("invalid automatic checkpoint session ID")
	}
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return result, e
	}
	defer unlockCheck(lock)
	previous, e := s.loadAutomaticCheckpointGrant(t)
	if e != nil && !os.IsNotExist(e) {
		return result, e
	}
	if e == nil && previous.SessionID == sessionID {
		return result, errors.New("start a protected session with a new session ID")
	}
	resolved, e := filepath.EvalSymlinks(t.Worktree)
	if e != nil {
		return result, e
	}
	state, e := captureCheckpoint(t)
	if e != nil {
		return result, e
	}
	after, e := filepath.EvalSymlinks(t.Worktree)
	if e != nil {
		return result, e
	}
	if after != resolved {
		return result, errors.New("worktree path changed while preparing automatic checkpoints")
	}
	var token [32]byte
	if _, e = rand.Read(token[:]); e != nil {
		return result, e
	}
	result = AutomaticCheckpointSession{Token: hex.EncodeToString(token[:]), TaskID: t.ID, SessionID: sessionID, Worktree: t.Worktree, Created: time.Now()}
	grant := automaticCheckpointGrant{TaskID: t.ID, SessionID: sessionID, TokenHash: automaticTokenHash(result.Token), Repo: t.Repo, Worktree: t.Worktree, ResolvedWorktree: resolved, Branch: t.Branch, GitDir: state.GitDir, LaunchRevision: LaunchRevision(t), Created: result.Created, Receipts: map[string]automaticCheckpointReceipt{}}
	if e = s.saveAutomaticCheckpointGrant(t, grant); e != nil {
		return AutomaticCheckpointSession{}, e
	}
	return result, nil
}

// CaptureAutomaticCheckpoint is called synchronously by a provider's verified
// before-turn hook. Returning an error must block the prompt in that provider.
// A receipt is made pending before capture so crashes cannot bless a retry from
// an ambiguous boundary. Completed duplicates return the original snapshot only
// while the exact captured state and latest prompt identity still match.
func (s *Store) CaptureAutomaticCheckpoint(id, token, sessionID, promptID, cwd string) (Checkpoint, error) {
	if !automaticCheckpointID(sessionID) || !automaticCheckpointID(promptID) {
		return Checkpoint{}, errors.New("invalid automatic checkpoint event identity")
	}
	if len(token) != 64 || !filepath.IsAbs(cwd) || filepath.Clean(cwd) != cwd {
		return Checkpoint{}, errors.New("invalid automatic checkpoint callback")
	}
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return Checkpoint{}, e
	}
	defer unlockCheck(lock)
	g, e := s.loadAutomaticCheckpointGrant(t)
	if e != nil {
		return Checkpoint{}, fmt.Errorf("automatic checkpoint grant unavailable: %w", e)
	}
	if g.Revoked || g.SessionID != sessionID || subtle.ConstantTimeCompare([]byte(g.TokenHash), []byte(automaticTokenHash(token))) != 1 {
		return Checkpoint{}, errors.New("automatic checkpoint callback does not match the protected session")
	}
	if e = automaticGrantMatchesTask(g, t); e != nil {
		return Checkpoint{}, e
	}
	if e = automaticWorktreeIdentity(g, t, cwd); e != nil {
		return Checkpoint{}, e
	}
	fail := func(cause error) (Checkpoint, error) {
		g.LastError = cause.Error()
		if r, ok := g.Receipts[promptID]; ok && r.Phase != "complete" {
			r.Phase = "error"
			r.Error = cause.Error()
			g.Receipts[promptID] = r
		}
		if saveErr := s.saveAutomaticCheckpointGrant(t, g); saveErr != nil {
			return Checkpoint{}, fmt.Errorf("%w; recording checkpoint failure: %v", cause, saveErr)
		}
		return Checkpoint{}, cause
	}
	if receipt, exists := g.Receipts[promptID]; exists {
		if receipt.Phase != "complete" {
			return fail(errors.New("checkpoint receipt is incomplete; resubmit as a new prompt or start a new protected session"))
		}
		if g.LastPromptID != promptID {
			return fail(errors.New("an earlier prompt ID cannot be replayed after a later prompt"))
		}
		saved, e := s.loadCheckpoint(t, receipt.CheckpointID)
		if e != nil {
			return fail(fmt.Errorf("original automatic checkpoint unavailable: %w", e))
		}
		if saved.Kind != "automatic" || saved.SessionID != sessionID || saved.PromptID != promptID || saved.Digest != receipt.Fingerprint {
			return fail(errors.New("automatic checkpoint receipt does not match its snapshot"))
		}
		current, e := captureCheckpoint(t)
		if e != nil {
			return fail(e)
		}
		if current.GitDir != g.GitDir || checkpointHash(current) != receipt.Fingerprint {
			return fail(errors.New("worktree changed after this prompt was captured; refusing to recapture or replay it"))
		}
		if e = automaticWorktreeIdentity(g, t, cwd); e != nil {
			return fail(e)
		}
		g.LastError = ""
		if e = s.saveAutomaticCheckpointGrant(t, g); e != nil {
			return Checkpoint{}, e
		}
		return saved.Checkpoint, nil
	}
	if len(g.Receipts) >= automaticReceiptLimit {
		return fail(errors.New("automatic checkpoint session reached 256 prompt receipts; start a new protected session"))
	}
	g.LastPromptID = promptID
	g.LastError = ""
	g.Receipts[promptID] = automaticCheckpointReceipt{Phase: "pending"}
	if e = s.saveAutomaticCheckpointGrant(t, g); e != nil {
		return Checkpoint{}, e
	}
	first, e := captureCheckpoint(t)
	if e != nil {
		return fail(e)
	}
	if first.GitDir != g.GitDir {
		return fail(errors.New("protected worktree Git identity changed"))
	}
	second, e := captureCheckpoint(t)
	if e != nil {
		return fail(e)
	}
	fingerprint := checkpointHash(first)
	if fingerprint != checkpointHash(second) {
		return fail(errors.New("files changed during automatic capture; stop other writers and resubmit"))
	}
	if e = automaticWorktreeIdentity(g, t, cwd); e != nil {
		return fail(e)
	}
	cp, e := s.saveCheckpointForTurn(t, first, "automatic", sessionID, promptID)
	if e != nil {
		return fail(e)
	}
	g.Receipts[promptID] = automaticCheckpointReceipt{Phase: "complete", CheckpointID: cp.ID, Fingerprint: fingerprint, CapturedAt: cp.Created}
	g.LastError = ""
	if e = s.saveAutomaticCheckpointGrant(t, g); e != nil {
		return Checkpoint{}, fmt.Errorf("automatic checkpoint saved but receipt was not confirmed; prompt must stay blocked: %w", e)
	}
	return cp, nil
}
func (s *Store) AutomaticCheckpointStatus(id string) (AutomaticCheckpointStatus, error) {
	result := AutomaticCheckpointStatus{TaskID: id, Phase: "off"}
	t, e := s.Get(id)
	if e != nil {
		return result, e
	}
	g, e := s.loadAutomaticCheckpointGrant(t)
	if os.IsNotExist(e) {
		return result, nil
	}
	if e != nil {
		result.Phase = "error"
		result.Error = e.Error()
		return result, e
	}
	result.SessionID = g.SessionID
	result.Created = g.Created
	// Keep the last successful receipt visible when a later prompt is blocked.
	for _, receipt := range g.Receipts {
		if receipt.Phase == "complete" && receipt.CapturedAt.After(result.CapturedAt) {
			result.CheckpointID = receipt.CheckpointID
			result.CapturedAt = receipt.CapturedAt
		}
	}
	if g.Revoked {
		result.Phase = "revoked"
		return result, nil
	}
	if e = automaticGrantMatchesTask(g, t); e != nil {
		result.Phase = "error"
		result.Error = e.Error()
		return result, nil
	}
	if e = automaticWorktreeIdentity(g, t, t.Worktree); e != nil {
		result.Phase = "error"
		result.Error = e.Error()
		return result, nil
	}
	// A last receipt is historical evidence, but a moved/replaced worktree
	// cannot continue receiving protected turns under this grant.
	if _, _, e = LaunchGitRevision(t); e != nil {
		result.Phase = "error"
		result.Error = e.Error()
		return result, nil
	}
	gitdir, identityErr := checkGit(t.Worktree, "rev-parse", "--absolute-git-dir")
	if identityErr != nil || strings.TrimSpace(string(gitdir)) != g.GitDir {
		result.Phase = "error"
		result.Error = "Protected worktree Git identity changed"
		return result, nil
	}
	result.Phase = "waiting"
	if g.LastPromptID != "" {
		r := g.Receipts[g.LastPromptID]
		if r.Phase == "complete" {
			saved, e := s.loadCheckpoint(t, r.CheckpointID)
			if e != nil || saved.Kind != "automatic" || saved.Digest != r.Fingerprint || saved.SessionID != g.SessionID || saved.PromptID != g.LastPromptID {
				result.Phase = "error"
				result.Error = "The captured checkpoint is unavailable or its receipt does not match"
				return result, nil
			}
			result.Phase = "captured"
			result.CheckpointID = r.CheckpointID
			result.CapturedAt = r.CapturedAt
		} else {
			result.Phase = "error"
			result.Error = "Checkpoint capture is incomplete; this prompt must remain blocked"
		}
	}
	if g.LastError != "" {
		result.Phase = "error"
		result.Error = g.LastError
	}
	return result, nil
}
func (s *Store) RevokeAutomaticCheckpoint(id string) error {
	t, lock, e := s.checkpointTask(id)
	if e != nil {
		return e
	}
	defer unlockCheck(lock)
	g, e := s.loadAutomaticCheckpointGrant(t)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	g.Revoked = true
	g.TokenHash = ""
	return s.saveAutomaticCheckpointGrant(t, g)
}

// Bind both the stored logical path and its physical root. Providers report
// getcwd's physical path even when the app data directory is a symlink. Resolve
// legitimate aliases but refuse retargeting the task's recorded path later.
func automaticWorktreeIdentity(g automaticCheckpointGrant, t Task, cwd string) error {
	recorded, e := filepath.EvalSymlinks(t.Worktree)
	if e != nil {
		return e
	}
	if recorded != g.ResolvedWorktree {
		return errors.New("protected worktree path was retargeted; start a new protected session")
	}
	actual, e := filepath.EvalSymlinks(cwd)
	if e != nil {
		return e
	}
	if actual != g.ResolvedWorktree {
		return errors.New("automatic checkpoint callback is not in the protected worktree")
	}
	return nil
}
