package claudehook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const retention = 7 * 24 * time.Hour
const maxSessions = 512

type Notification struct {
	Session string    `json:"session"`
	Kind    string    `json:"type"`
	At      time.Time `json:"time"`
}

func recordName(session string) string {
	h := sha256.Sum256([]byte(session))
	return hex.EncodeToString(h[:]) + ".json"
}
func writeAtomic(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".hook-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Record ignores unrelated events and stores neither paths nor notification text.
// Each session has one bounded record; writes are serialized across hook processes.
func Record(data string, r io.Reader, now time.Time) error {
	b, err := io.ReadAll(io.LimitReader(r, (1<<20)+1))
	if err != nil {
		return err
	}
	if len(b) > 1<<20 {
		return errors.New("hook payload exceeds 1 MiB")
	}
	var in struct {
		Session string `json:"session_id"`
		Event   string `json:"hook_event_name"`
		Kind    string `json:"notification_type"`
	}
	if err = json.Unmarshal(b, &in); err != nil {
		return err
	}
	if in.Session == "" || len(in.Session) > 512 {
		return errors.New("missing or invalid hook session")
	}
	kind := "clear"
	switch in.Event {
	case "Notification":
		kind = in.Kind
		if kind != "permission_prompt" && kind != "idle_prompt" {
			return nil
		}
	case "PostToolUse", "PostToolUseFailure", "UserPromptSubmit", "Stop", "SessionEnd":
	default:
		return nil
	}
	dir := filepath.Join(data, "claude-notifications")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("notification directory must be an ordinary directory")
	}
	if err = os.Chmod(dir, 0700); err != nil {
		return err
	}
	fd, err := unix.Open(filepath.Join(dir, ".lock"), unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err = unix.Flock(fd, unix.LOCK_EX); err != nil {
		return err
	}
	defer unix.Flock(fd, unix.LOCK_UN)
	// A hook can wait behind another process's disk write. Its earlier
	// observation must not replace progress recorded while it was waiting.
	if prior, readErr := Read(data, in.Session); readErr == nil && prior.At.After(now) {
		return nil
	}
	rows, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	type old struct {
		name string
		at   time.Time
	}
	var records []old
	for _, row := range rows {
		name := row.Name()
		if strings.HasPrefix(name, ".hook-") {
			if err = os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
			continue
		}
		if len(name) != 69 || !strings.HasSuffix(name, ".json") {
			continue
		}
		if _, err = hex.DecodeString(name[:64]); err != nil {
			continue
		}
		st, e := row.Info()
		if e != nil {
			return e
		}
		if now.Sub(st.ModTime()) > retention {
			if err = os.Remove(filepath.Join(dir, name)); err != nil {
				return err
			}
		} else if name != recordName(in.Session) {
			records = append(records, old{name, st.ModTime()})
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].at.Before(records[j].at) })
	for len(records) >= maxSessions {
		if err = os.Remove(filepath.Join(dir, records[0].name)); err != nil {
			return err
		}
		records = records[1:]
	}
	b, err = json.Marshal(Notification{Session: in.Session, Kind: kind, At: now.UTC()})
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, recordName(in.Session)), b)
}
func Read(data, session string) (Notification, error) {
	var n Notification
	fd, err := unix.Open(filepath.Join(data, "claude-notifications", recordName(session)), unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return n, err
	}
	f := os.NewFile(uintptr(fd), "notification")
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return n, err
	}
	if !st.Mode().IsRegular() || st.Size() > 2048 {
		return n, errors.New("invalid hook record")
	}
	b, err := io.ReadAll(io.LimitReader(f, 2049))
	if err != nil {
		return n, err
	}
	if err = json.Unmarshal(b, &n); err != nil {
		return n, err
	}
	if n.Session != session || n.At.IsZero() || (n.Kind != "clear" && n.Kind != "permission_prompt" && n.Kind != "idle_prompt") {
		return n, errors.New("invalid hook record")
	}
	return n, nil
}
