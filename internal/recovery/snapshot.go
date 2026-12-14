// Package recovery stores launch-free workspace descriptions. It deliberately
// has no fields for argv, prompts, terminal input or shell history.
package recovery

import (
	"crypto/sha256"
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

const Version = 1
const MaxBytes = 2 << 20

type Entry struct {
	AgentPID     int    `json:"agentPID,omitempty"`
	SourceLayout string `json:"sourceLayout,omitempty"`
	SourcePane   string `json:"sourcePane,omitempty"`
	Group        string `json:"group,omitempty"`
	ID           string `json:"id"`
	Kind         string `json:"kind"` // shell, agent, or interrupted
	Title        string `json:"title"`
	Dir          string `json:"dir"`
	Conversation string `json:"conversation"`
	Pane         string `json:"pane,omitempty"`
	Server       string `json:"server,omitempty"`
	Window       int    `json:"window"`
	Index        int    `json:"index"`
	Layout       string `json:"layout,omitempty"`
	Active       bool   `json:"active"`
	WindowActive bool   `json:"windowActive"`
	Tab          string `json:"tab,omitempty"`
	Pending      bool   `json:"pending"`
	Problem      string `json:"problem,omitempty"`
	// ContinuedLatest: this item was continued on its agent's latest
	// conversation in its folder (an explicit choice, without an id). While
	// it runs, no other item there may continue that conversation again.
	ContinuedLatest bool `json:"continuedLatest,omitempty"`
}

type UI struct {
	Project string   `json:"project"`
	Active  string   `json:"active"`
	Tabs    []string `json:"tabs"`
}

type Snapshot struct {
	Version int       `json:"version"`
	Saved   time.Time `json:"saved"`
	UI      UI        `json:"ui"`
	Entries []Entry   `json:"entries"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,159}$`)
var panePattern = regexp.MustCompile(`^%[0-9]+$`)
var layoutPattern = regexp.MustCompile(`^[0-9a-fA-F]{4},[0-9x,{}\[\]]+$`)

func ValidConversation(id string) bool { return idPattern.MatchString(id) }

// validLayout accepts tmux's classic "csum,WxH,X,Y..." layouts and the JSON
// object layouts tmux 3.8 reports. Layouts reach tmux as one argv element,
// never through a shell.
func validLayout(l string) bool {
	if len(l) > 20000 {
		return false
	}
	if strings.HasPrefix(l, "{") {
		return json.Valid([]byte(l))
	}
	return layoutPattern.MatchString(l)
}

func Validate(s Snapshot) error {
	if s.Version != Version {
		return errors.New("unsupported workspace snapshot version")
	}
	if len(s.Entries) > 512 || len(s.UI.Tabs) > 512 {
		return errors.New("workspace snapshot is too large")
	}
	seen := map[string]bool{}
	for _, e := range s.Entries {
		if !idPattern.MatchString(e.ID) || seen[e.ID] {
			return errors.New("invalid or duplicate recovery ID")
		}
		seen[e.ID] = true
		if !filepath.IsAbs(e.Dir) || len(e.Dir) > 4096 || len(e.Title) > 4096 {
			return errors.New("invalid workspace directory or title")
		}
		if (e.Pane != "" && !panePattern.MatchString(e.Pane)) || (e.SourcePane != "" && !panePattern.MatchString(e.SourcePane)) {
			return errors.New("invalid saved pane")
		}
		if (e.Layout != "" && !validLayout(e.Layout)) || (e.SourceLayout != "" && !validLayout(e.SourceLayout)) {
			return errors.New("invalid saved layout")
		}
		if e.Conversation != "" && !ValidConversation(e.Conversation) {
			return errors.New("invalid conversation ID")
		}
	}
	return nil
}

func Read(path string) (Snapshot, string, error) {
	s := Snapshot{Version: Version, Entries: []Entry{}}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, "", nil
	}
	if err != nil {
		return s, "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return s, "", err
	}
	rev := fmt.Sprintf("%x", sha256.Sum256(b))
	if len(b) > MaxBytes {
		return s, rev, errors.New("workspace snapshot exceeds size limit")
	}
	// Only a missing file gets a default version. Decoding over that
	// default would accept null and unversioned objects as empty workspaces.
	s = Snapshot{}
	if err := json.Unmarshal(b, &s); err != nil {
		return Snapshot{Version: Version}, rev, fmt.Errorf("invalid workspace snapshot: %w", err)
	}
	return s, rev, Validate(s)
}

// Write compares the revision while holding a cross-process lock, fsyncs the
// complete private temporary file, renames it and fsyncs its directory. A crash
// before rename leaves the previous snapshot intact; abandoned temps are ignored.
func Write(path, revision string, s Snapshot) (string, error) {
	if err := Validate(s); err != nil {
		return revision, err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return revision, err
	}
	if len(b) > MaxBytes {
		return revision, errors.New("workspace snapshot exceeds size limit")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return revision, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return revision, err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		return revision, err
	}
	defer unix.Flock(int(lock.Fd()), unix.LOCK_UN)
	_, current, readErr := Read(path)
	if current != revision {
		return revision, errors.New("workspace changed in another window; reload recovery before retrying")
	}
	if readErr != nil {
		return revision, readErr
	}
	f, err := os.CreateTemp(dir, ".workspace-*.tmp")
	if err != nil {
		return revision, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		return revision, err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return revision, err
	}
	next := fmt.Sprintf("%x", sha256.Sum256(b))
	d, err := os.Open(dir)
	if err != nil {
		return next, err
	}
	defer d.Close()
	return next, d.Sync()
}

// Lease serializes recovery actions across app processes. It is released by
// the kernel after a crash; durable tmux markers cover a crash during a launch.
func Lease(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path+".recovery-lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("workspace recovery is in progress in another window")
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN); _ = f.Close() }, nil
}

// PreserveInvalid opts out of a corrupt/unknown schema without deleting it.
// It shares the writer lock and requires the revision shown to the user.
func PreserveInvalid(path, revision string) error {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return err
	}
	defer unix.Flock(int(f.Fd()), unix.LOCK_UN)
	_, rev, readErr := Read(path)
	if rev != revision {
		return errors.New("workspace snapshot changed; reload before starting fresh")
	}
	if readErr != nil && rev == "" {
		// A failed open or read gives us no content revision to verify.
		return readErr
	}
	if readErr == nil {
		return errors.New("workspace snapshot is valid; reload before starting fresh")
	}
	return os.Rename(path, path+".invalid-"+fmt.Sprint(time.Now().UnixNano()))
}
