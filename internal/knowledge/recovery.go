package knowledge

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/onesource"
	"golang.org/x/sys/unix"
)

const RecoveryDays = 30
const recoveryCount = 32
const recoveryText = 512 << 10
const recoveryRecord = 4 << 20 // JSON escaping can expand two 512 KiB text fields.
const recoveryBytes = 16 << 20

// Each draft is committed independently by fsync + rename + directory fsync.
// One torn record cannot hide other drafts. No target file is written here.
type RecoveryStore struct{ Dir string }
type RecoveryDraft struct {
	ID      string             `json:"id"`
	Scope   string             `json:"scope"`
	Doc     onesource.Document `json:"doc"`
	Text    string             `json:"text"`
	Updated time.Time          `json:"updated"`
	Version int                `json:"version"`
}
type RecoveryList struct {
	Drafts   []RecoveryDraft `json:"drafts"`
	Warnings []string        `json:"warnings"`
}
type RecoveryView struct {
	Draft    RecoveryDraft       `json:"draft"`
	Current  *onesource.Document `json:"current"`
	Conflict bool                `json:"conflict"`
	Error    string              `json:"error"`
}

var recoveryID = regexp.MustCompile(`^[a-f0-9]{64}$`)

func recoveryKey(scope, path string) string {
	h := sha256.Sum256([]byte(scope + "\x00" + path))
	return hex.EncodeToString(h[:])
}

func (s *RecoveryStore) locked(fn func() error) error {
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(s.Dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("recovery directory must be an ordinary directory")
	}
	if err = os.Chmod(s.Dir, 0700); err != nil {
		return err
	}
	fd, err := unix.Open(filepath.Join(s.Dir, ".lock"), unix.O_RDWR|unix.O_CREAT|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), "recovery lock")
	defer f.Close()
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if err = unix.Flock(fd, unix.LOCK_EX); err != nil {
		return err
	}
	defer unix.Flock(fd, unix.LOCK_UN)
	return fn()
}
func (s *RecoveryStore) sync() error {
	f, err := os.Open(s.Dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func (s *RecoveryStore) get(id string) (RecoveryDraft, error) {
	var d RecoveryDraft
	if !recoveryID.MatchString(id) {
		return d, errors.New("invalid recovery ID")
	}
	fd, err := unix.Open(filepath.Join(s.Dir, id+".json"), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return d, err
	}
	f := os.NewFile(uintptr(fd), "recovery draft")
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return d, err
	}
	if !st.Mode().IsRegular() || st.Size() > recoveryRecord {
		return d, errors.New("invalid recovery record size or type")
	}
	if err = f.Chmod(0600); err != nil {
		return d, err
	}
	data, err := io.ReadAll(io.LimitReader(f, recoveryRecord+1))
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal(data, &d); err != nil {
		return d, errors.New("incomplete or corrupt recovery record")
	}
	if d.Version != 1 || d.ID != id || recoveryKey(d.Scope, d.Doc.Path) != id || d.Updated.IsZero() || len(d.Text) > recoveryText || len(d.Doc.Text) > recoveryText || !filepath.IsAbs(d.Doc.Path) || !filepath.IsAbs(d.Doc.Resolved) {
		return d, errors.New("invalid recovery record")
	}
	return d, nil
}
func (s *RecoveryStore) list() (RecoveryList, error) {
	out := RecoveryList{Drafts: []RecoveryDraft{}, Warnings: []string{}}
	files, err := os.ReadDir(s.Dir)
	if err != nil {
		return out, err
	}
	changed := false
	for _, f := range files {
		name := f.Name()
		if name == ".lock" {
			continue
		}
		// Pending files never replace the previous committed revision. Clean them
		// under the process lock; no writer can currently own one.
		if strings.HasPrefix(name, ".pending-") {
			if err = os.Remove(filepath.Join(s.Dir, name)); err != nil {
				return out, err
			}
			changed = true
			continue
		}
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !recoveryID.MatchString(id) {
			continue
		}
		d, readErr := s.get(id)
		if readErr != nil {
			out.Warnings = append(out.Warnings, "Recovery entry "+id[:8]+" could not be read: "+readErr.Error()+". Other drafts are available; clear all recovery data to remove damaged entries.")
			continue
		}
		if time.Since(d.Updated) > RecoveryDays*24*time.Hour {
			if err = os.Remove(filepath.Join(s.Dir, name)); err != nil {
				return out, err
			}
			changed = true
			continue
		}
		out.Drafts = append(out.Drafts, d)
	}
	if changed {
		if err = s.sync(); err != nil {
			return out, err
		}
	}
	sort.Slice(out.Drafts, func(i, j int) bool { return out.Drafts[i].Updated.After(out.Drafts[j].Updated) })
	return out, nil
}
func (s *RecoveryStore) List() (out RecoveryList, err error) {
	err = s.locked(func() error { var e error; out, e = s.list(); return e })
	return
}
func (s *RecoveryStore) Get(id string) (out RecoveryDraft, err error) {
	err = s.locked(func() error { var e error; out, e = s.get(id); return e })
	return
}
func (s *RecoveryStore) Put(scope string, doc onesource.Document, text string) error {
	if (scope != "global" && !filepath.IsAbs(scope)) || !filepath.IsAbs(doc.Path) || !filepath.IsAbs(doc.Resolved) {
		return errors.New("recovery needs original absolute paths and scope")
	}
	if len(text) > recoveryText || len(doc.Text) > recoveryText {
		return errors.New("draft recovery supports at most 512 KiB each for original and edited text; keep the window open and save the file")
	}
	return s.locked(func() error {
		if _, err := s.list(); err != nil {
			return err
		}
		id := recoveryKey(scope, doc.Path)
		if text == doc.Text {
			return s.remove(id)
		}
		d := RecoveryDraft{ID: id, Scope: scope, Doc: doc, Text: text, Updated: time.Now().UTC(), Version: 1}
		data, err := json.Marshal(d)
		if err != nil {
			return err
		}
		if len(data) > recoveryRecord {
			return errors.New("encoded recovery draft is too large")
		}
		files, err := os.ReadDir(s.Dir)
		if err != nil {
			return err
		}
		count, total := 0, int64(len(data))
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".json") && f.Name() != id+".json" {
				st, e := f.Info()
				if e != nil {
					return e
				}
				count++
				total += st.Size()
			}
		}
		if count >= recoveryCount || total > recoveryBytes {
			return errors.New("draft recovery is full (32 drafts or 16 MiB); save or discard older drafts first")
		}
		f, err := os.CreateTemp(s.Dir, ".pending-")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		if _, err = f.Write(data); err == nil {
			err = f.Sync()
		}
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
		if err = os.Rename(f.Name(), filepath.Join(s.Dir, id+".json")); err != nil {
			return err
		}
		return s.sync()
	})
}
func (s *RecoveryStore) remove(id string) error {
	if !recoveryID.MatchString(id) {
		return errors.New("invalid recovery ID")
	}
	err := os.Remove(filepath.Join(s.Dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.sync()
}
func (s *RecoveryStore) Remove(id string) error {
	return s.locked(func() error { return s.remove(id) })
}

// Saved only removes the matching text, preserving a newer draft from another window.
func (s *RecoveryStore) Saved(scope, path, text string) error {
	return s.locked(func() error {
		id := recoveryKey(scope, path)
		d, err := s.get(id)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if d.Text != text {
			return nil
		}
		return s.remove(id)
	})
}
func (s *RecoveryStore) Clear() error {
	return s.locked(func() error {
		files, err := os.ReadDir(s.Dir)
		if err != nil {
			return err
		}
		for _, f := range files {
			if strings.HasPrefix(f.Name(), ".pending-") || strings.HasSuffix(f.Name(), ".json") && recoveryID.MatchString(strings.TrimSuffix(f.Name(), ".json")) {
				if err = os.Remove(filepath.Join(s.Dir, f.Name())); err != nil {
					return err
				}
			}
		}
		return s.sync()
	})
}
func (l *Library) InspectRecovery(d RecoveryDraft) RecoveryView {
	out := RecoveryView{Draft: d}
	entry, err := l.entry(d.Scope, d.Doc.Path)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	if entry.ReadOnly {
		out.Error = "This target is now read-only. Copy the recovered text to an editable file."
		return out
	}
	current, err := l.Open(d.Scope, d.Doc.Path)
	if err != nil {
		out.Error = err.Error()
		return out
	}
	if current.Resolved != d.Doc.Resolved {
		out.Error = "The target path now resolves to a different file. The original draft remains available for comparison and copying."
		return out
	}
	out.Current = &current
	out.Conflict = current.Revision != d.Doc.Revision
	return out
}
func (l *Library) RememberRecovery(scope string, d onesource.Document, text string) error {
	entry, err := l.entry(scope, d.Path)
	if err != nil {
		return err
	}
	if entry.ReadOnly {
		return errors.New("cannot journal a read-only library file")
	}
	return (&RecoveryStore{Dir: filepath.Join(l.Data, "knowledge-recovery")}).Put(scope, d, text)
}
