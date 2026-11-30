// Package publication separates reviewed local work from confirmed remote
// actions. Workers never call this API; every mutation consumes an explicit
// immutable preview and records its intent before contacting the remote.
package publication

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type Action string

const (
	Push       Action = "push"
	DraftPR    Action = "draft-pr"
	UpdatePR   Action = "update-pr"
	Comment    Action = "comment"
	CloseIssue Action = "close-issue"
)

type Record struct {
	TaskID           string `json:"taskId"`
	Repo             string `json:"repo"`
	Repository       string `json:"repository"`
	Issue            int    `json:"issue"`
	State            string `json:"state"`
	Branch           string `json:"branch"`
	Base             string `json:"base"`
	Head             string `json:"head"`
	FinalTaskSHA     string `json:"finalTaskSha"`
	IntegrationSHA   string `json:"integrationSha"`
	CheckID          string `json:"checkId"`
	CheckFingerprint string `json:"checkFingerprint"`
	CheckCommand     string `json:"checkCommand"`
	CheckReady       bool   `json:"checkReady"`
	CheckReason      string `json:"checkReason"`
	Dirty            bool   `json:"dirty"`
	Busy             bool   `json:"busy"`
}
type Observation struct {
	Repository      string `json:"repository"`
	PushURL         string `json:"pushUrl"`
	HeadSHA         string `json:"headSha"`
	BaseSHA         string `json:"baseSha"`
	Published       bool   `json:"published"`
	Integrated      bool   `json:"integrated"`
	IssueState      string `json:"issueState"`
	IssueUpdated    string `json:"issueUpdated"`
	PRURL           string `json:"prUrl"`
	PRNumber        int    `json:"prNumber"`
	PRTitle         string `json:"prTitle"`
	PRBody          string `json:"prBody"`
	PRUpdated       string `json:"prUpdated"`
	PRHeadSHA       string `json:"prHeadSha"`
	CommentBodyHash string `json:"commentBodyHash"`
	PRDraft         bool   `json:"prDraft"`
	CommentURL      string `json:"commentUrl"`
}
type Receipt struct {
	URL    string `json:"url"`
	SHA    string `json:"sha"`
	Detail string `json:"detail"`
}
type Plan struct {
	ID      string      `json:"id"`
	Action  Action      `json:"action"`
	Record  Record      `json:"record"`
	Remote  Observation `json:"remote"`
	Title   string      `json:"title"`
	Body    string      `json:"body"`
	Created time.Time   `json:"created"`
}
type Operation struct {
	Plan    Plan      `json:"plan"`
	State   string    `json:"state"`
	Receipt Receipt   `json:"receipt"`
	Error   string    `json:"error,omitempty"`
	Updated time.Time `json:"updated"`
}
type Remote interface {
	Observe(Record, Action, string) (Observation, error)
	Execute(Plan) (Receipt, error)
}
type Engine struct {
	Dir    string
	Local  func(string) (Record, error)
	Remote Remote
	Now    func() time.Time
}

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var shaPattern = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}
func bodyHash(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}
func Marker(id string) string { return "<!-- hivemind-publication:" + id + " -->" }
func (e *Engine) lock() (func(), error) {
	if err := os.MkdirAll(e.Dir, 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(e.Dir, "operations.lock"), os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another publication action is in progress; retry its status check")
	}
	return func() { f.Close() }, nil
}
func (e *Engine) path(id string) (string, error) {
	if !idPattern.MatchString(id) {
		return "", errors.New("invalid publication preview")
	}
	return filepath.Join(e.Dir, id+".json"), nil
}
func (e *Engine) read(id string) (Operation, error) {
	var op Operation
	p, err := e.path(id)
	if err != nil {
		return op, err
	}
	f, err := os.OpenFile(p, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return op, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return op, err
	}
	if !st.Mode().IsRegular() || st.Size() > 128<<10 {
		return op, errors.New("publication record is not a bounded regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, (128<<10)+1))
	if err != nil {
		return op, err
	}
	if len(data) > 128<<10 {
		return op, errors.New("publication record exceeds its limit")
	}
	if err = json.Unmarshal(data, &op); err != nil {
		return op, fmt.Errorf("publication record cannot be read: %w", err)
	}
	if op.Plan.ID != id {
		return op, errors.New("publication identity mismatch")
	}
	return op, nil
}
func (e *Engine) save(op Operation) error {
	path, err := e.path(op.Plan.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(op, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > 128<<10 {
		return errors.New("publication record exceeds its limit")
	}
	f, err := os.CreateTemp(e.Dir, ".publication-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(e.Dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
func validRecord(r Record) error {
	if r.TaskID == "" || !filepath.IsAbs(r.Repo) || r.Repository == "" || r.Issue < 1 {
		return errors.New("publication needs a linked task, local repository and concrete GitHub issue")
	}
	if r.State != "open" && r.State != "merged" {
		return errors.New("only active or locally integrated tasks can publish")
	}
	return nil
}
func validateAction(action Action, r Record, remote Observation, title, body string) error {
	if err := validRecord(r); err != nil {
		return err
	}
	if !strings.EqualFold(r.Repository, remote.Repository) {
		return errors.New("remote repository identity changed")
	}
	switch action {
	case Push, DraftPR, UpdatePR:
		if r.State != "open" {
			return errors.New("publish active task branches before local integration; integrated base branches are never pushed implicitly")
		}
		if r.Busy || r.Dirty {
			return errors.New("stop the active worker and commit the reviewed task changes before publishing")
		}
		if !r.CheckReady || r.CheckID == "" || r.CheckFingerprint == "" {
			return errors.New("current independently recorded checks must pass before publishing task code")
		}
		if !shaPattern.MatchString(r.Head) || r.Branch == "" || r.Base == "" || r.Branch == r.Base || remote.PushURL == "" {
			return errors.New("the exact task commit, branch, base and push destination must be available")
		}
		if action == DraftPR || action == UpdatePR {
			if action == UpdatePR && (remote.PRURL == "" || remote.PRNumber < 1 || remote.PRUpdated == "") {
				return errors.New("updating text requires an existing open pull request with a readable revision")
			}
			if remote.PRURL != "" && remote.PRHeadSHA != r.Head {
				return errors.New("existing pull request head does not match the reviewed commit; inspect GitHub")
			}
			if remote.HeadSHA != r.Head {
				return errors.New("push the exact reviewed task commit before creating or updating its pull request")
			}
			if strings.TrimSpace(title) == "" || len([]rune(title)) > 256 || strings.ContainsAny(title, "\r\n\x00") {
				return errors.New("provide a single-line pull-request title of up to 256 characters")
			}
		}
	case Comment:
		if strings.TrimSpace(body) == "" {
			return errors.New("write and review the issue comment before publishing")
		}
	case CloseIssue:
		if r.State != "merged" || !shaPattern.MatchString(r.FinalTaskSHA) || !shaPattern.MatchString(r.IntegrationSHA) {
			return errors.New("closing needs the recorded final task and local integration commits; legacy tasks without them cannot prove integration")
		}
		if !remote.Integrated || !shaPattern.MatchString(remote.BaseSHA) {
			return errors.New("the task and integration commits are not confirmed in the remote integration branch; local completion alone cannot close the issue")
		}
	default:
		return errors.New("unknown publication action")
	}
	if len(body) > 64000 || strings.ContainsRune(body, '\x00') {
		return errors.New("publication text must be at most 64000 bytes and contain no NUL")
	}
	return nil
}

// List is local-only: opening a publishing panel never contacts GitHub or runs
// a git push. A pending operation after a crash has an unknown remote outcome.
func (e *Engine) List(task string) ([]Operation, error) {
	entries, err := os.ReadDir(e.Dir)
	if os.IsNotExist(err) {
		return []Operation{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Operation{}
	count := 0
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		count++
		if count > 1000 {
			return nil, fmt.Errorf("publication history limit reached in %s; close Hivemind and archive only confirmed or expired preview JSON files; retain every pending or unknown record. See docs/issue-publication.md", e.Dir)
		}
		op, err := e.read(strings.TrimSuffix(entry.Name(), ".json"))
		if err != nil {
			return nil, err
		}
		if op.Plan.Record.TaskID != task {
			continue
		}
		if op.State == "pending" {
			op.State = "unknown"
			op.Error = "The application stopped before recording the remote result. Check GitHub status before any further action."
		}
		out = append(out, op)
	}
	return out, nil
}
func (e *Engine) Preview(task string, action Action, title, body string) (Operation, error) {
	if action != DraftPR && action != UpdatePR {
		title = ""
	}
	if action != DraftPR && action != UpdatePR && action != Comment {
		body = ""
	}
	unlock, err := e.lock()
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	entries, err := os.ReadDir(e.Dir)
	if err != nil {
		return Operation{}, err
	}
	records := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			records++
		}
	}
	if records >= 1000 {
		return Operation{}, fmt.Errorf("publication history limit reached in %s; close Hivemind and archive only confirmed or expired preview JSON files; retain every pending or unknown record. See docs/issue-publication.md", e.Dir)
	}
	previous, err := e.List(task)
	if err != nil {
		return Operation{}, err
	}
	for _, op := range previous {
		if op.Plan.Action == action && (op.State == "unknown" || op.State == "pending") {
			return Operation{}, errors.New("an earlier action has an unknown remote outcome; reconcile its status before creating another preview")
		}
	}
	local, err := e.Local(task)
	if err != nil {
		return Operation{}, err
	}
	if err = validRecord(local); err != nil {
		return Operation{}, err
	}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return Operation{}, err
	}
	id := hex.EncodeToString(nonce[:])
	if action == Comment {
		if strings.TrimSpace(body) == "" {
			return Operation{}, errors.New("write a comment before reviewing publication")
		}
		body = strings.TrimSpace(body) + "\n\n" + Marker(id)
	}
	remote, err := e.Remote.Observe(local, action, Marker(id))
	if err != nil {
		return Operation{}, err
	}
	if err = validateAction(action, local, remote, title, body); err != nil {
		return Operation{}, err
	}
	op := Operation{Plan: Plan{ID: id, Action: action, Record: local, Remote: remote, Title: title, Body: body, Created: e.now()}, State: "preview", Updated: e.now()}
	if err = e.save(op); err != nil {
		return Operation{}, err
	}
	return op, nil
}
func confirmed(p Plan, o Observation) (Receipt, bool) {
	switch p.Action {
	case Push:
		if o.HeadSHA == p.Record.Head || o.Published {
			return Receipt{SHA: p.Record.Head, Detail: "Remote task branch contains the reviewed commit"}, true
		}
	case DraftPR:
		if o.PRURL != "" && o.PRHeadSHA == p.Record.Head {
			detail := "Existing pull request contains the reviewed commit; title and body were not changed"
			if o.PRDraft {
				detail = "Existing draft pull request contains the reviewed commit; title and body were not changed"
			}
			return Receipt{URL: o.PRURL, SHA: p.Record.Head, Detail: detail}, true
		}
	case UpdatePR:
		if o.PRURL == p.Remote.PRURL && o.PRURL != "" && o.PRNumber == p.Remote.PRNumber && o.PRHeadSHA == p.Record.Head && o.PRTitle == p.Title && o.PRBody == p.Body {
			return Receipt{URL: o.PRURL, SHA: p.Record.Head, Detail: "Reviewed pull request title and description confirmed on GitHub"}, true
		}
	case Comment:
		if o.CommentURL != "" && o.CommentBodyHash == bodyHash(p.Body) {
			return Receipt{URL: o.CommentURL, Detail: "Reviewed comment confirmed on GitHub"}, true
		}
	case CloseIssue:
		if o.IssueState == "closed" && o.Integrated {
			return Receipt{URL: fmt.Sprintf("https://github.com/%s/issues/%d", p.Record.Repository, p.Record.Issue), SHA: p.Record.IntegrationSHA, Detail: "Issue is closed and integration is confirmed on GitHub"}, true
		}
	}
	return Receipt{}, false
}
func (e *Engine) Apply(id string) (Operation, error) {
	unlock, err := e.lock()
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	op, err := e.read(id)
	if err != nil {
		return op, err
	}
	if op.State != "preview" {
		return op, errors.New("this preview was already attempted; check its remote status instead of repeating it")
	}
	others, err := e.List(op.Plan.Record.TaskID)
	if err != nil {
		return op, err
	}
	for _, other := range others {
		if other.Plan.ID != id && other.Plan.Action == op.Plan.Action && (other.State == "unknown" || other.State == "pending") {
			return op, errors.New("another attempt has an unknown remote outcome; reconcile it first")
		}
	}

	if e.now().Sub(op.Plan.Created) > 15*time.Minute {
		return op, errors.New("publication preview expired; review current state again")
	}
	local, err := e.Local(op.Plan.Record.TaskID)
	if err != nil {
		return op, err
	}
	if local != op.Plan.Record {
		return op, errors.New("task, commit or check evidence changed since the preview; review again")
	}
	remote, err := e.Remote.Observe(local, op.Plan.Action, Marker(id))
	if err != nil {
		return op, err
	}
	if !strings.EqualFold(remote.Repository, op.Plan.Remote.Repository) || remote.PushURL != op.Plan.Remote.PushURL {
		return op, errors.New("publication destination changed; review again")
	}
	if err = validateAction(op.Plan.Action, local, remote, op.Plan.Title, op.Plan.Body); err != nil {
		return op, err
	}
	// An existing receipt makes the operation idempotent; no mutation is needed.
	if receipt, ok := confirmed(op.Plan, remote); ok {
		op.State = "confirmed"
		op.Receipt = receipt
		op.Updated = e.now()
		return op, e.save(op)
	}
	if remote != op.Plan.Remote {
		return op, errors.New("GitHub destination, branch or issue changed since the preview; review again")
	}
	if err = validateAction(op.Plan.Action, local, remote, op.Plan.Title, op.Plan.Body); err != nil {
		return op, err
	}
	op.State = "pending"
	op.Updated = e.now()
	if err = e.save(op); err != nil {
		return op, err
	}
	receipt, executeErr := e.Remote.Execute(op.Plan)
	op.Receipt = receipt
	op.Updated = e.now()
	if executeErr != nil {
		op.State = "unknown"
		op.Error = "The remote result could not be confirmed: " + executeErr.Error() + ". Reconcile status; do not repeat the action."
	} else {
		op.State = "confirmed"
		op.Error = ""
	}
	if err = e.save(op); err != nil {
		op.State = "unknown"
		op.Error = "Remote action attempted, but saving its receipt failed: " + err.Error()
		return op, nil
	}
	return op, nil
}
func (e *Engine) Reconcile(id string) (Operation, error) {
	unlock, err := e.lock()
	if err != nil {
		return Operation{}, err
	}
	defer unlock()
	op, err := e.read(id)
	if err != nil {
		return op, err
	}
	if op.State != "unknown" && op.State != "pending" {
		return op, nil
	}
	observed, err := e.Remote.Observe(op.Plan.Record, op.Plan.Action, Marker(id))
	if err != nil {
		return op, err
	}
	if !strings.EqualFold(observed.Repository, op.Plan.Remote.Repository) || observed.PushURL != op.Plan.Remote.PushURL {
		return op, errors.New("the original publication destination could not be confirmed")
	}
	if receipt, ok := confirmed(op.Plan, observed); ok {
		op.State = "confirmed"
		op.Receipt = receipt
		op.Error = ""
	} else {
		op.State = "unknown"
		op.Error = "No matching remote receipt was found. The outcome remains unknown; inspect GitHub before doing this manually. This action will not be repeated automatically."
	}
	op.Updated = e.now()
	return op, e.save(op)
}
