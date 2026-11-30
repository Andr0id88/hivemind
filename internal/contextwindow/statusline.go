package contextwindow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"syscall"
	"time"
)

const MaxSessions = 128
const ContextTTL = 24 * time.Hour
const maxSidecarBytes = 256 << 10

type record struct {
	Key string `json:"key"`
	Snapshot
}

func sessionKey(session string) string {
	sum := sha256.Sum256([]byte(session))
	return hex.EncodeToString(sum[:])
}

// RecordStatusline is called only by the existing opt-in statusline tap. The
// separate cache holds hashed session identities and numeric context readings,
// never prompt text, file paths, the original payload, or cumulative billing.
func RecordStatusline(data []byte, quotaPath string, now time.Time) {
	recordStatusline(data, quotaPath, now, 100*time.Millisecond)
}

// lockBudget bounds waiting for another writer, not the subsequent disk I/O.
// Tests of concurrent retention use a larger budget so they exercise merging
// rather than depending on the host completing every fsync within 100 ms.
func recordStatusline(data []byte, quotaPath string, now time.Time, lockBudget time.Duration) {
	if quotaPath == "" || len(data) > 1<<20 {
		return
	}
	var in struct {
		Session string `json:"session_id"`
		Model   struct{ ID string }
		Context *struct {
			Size  *int64 `json:"context_window_size"`
			Usage *struct {
				Input *int64 `json:"input_tokens"`
				Read  *int64 `json:"cache_read_input_tokens"`
				Write *int64 `json:"cache_creation_input_tokens"`
			} `json:"current_usage"`
		} `json:"context_window"`
	}
	if json.Unmarshal(data, &in) != nil || in.Context == nil || in.Session == "" || len(in.Session) > 256 || len(in.Model.ID) > 128 {
		return
	}
	s := Snapshot{At: now.UTC(), Model: in.Model.ID, Limit: limit(in.Context.Size), Source: "Statusline request input, including cache", Reason: "Waiting for context after startup or compaction"}
	if u := in.Context.Usage; u != nil {
		if !valid(u.Input) || (u.Read != nil && !valid(u.Read)) || (u.Write != nil && !valid(u.Write)) {
			return
		}
		used := *u.Input
		if u.Read != nil {
			used += *u.Read
		}
		if u.Write != nil {
			used += *u.Write
		}
		if used > maxTokens {
			return
		}
		s.Tokens = ptr(used)
		s.Reason = "Latest request input; response output is not included"
	}
	path := quotaPath + ".context.json"
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return
	}
	defer lock.Close()
	// Statusline capture must not hang behind another process. A short bounded
	// retry allows simultaneous sessions to retain their independent readings.
	deadline := time.Now().Add(lockBudget)
	for {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) || time.Now().After(deadline) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if st, err := os.Lstat(path); err == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
		return
	}
	records, err := loadRecords(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
	key := sessionKey(in.Session)
	for _, existing := range records {
		if existing.Key == key && existing.At.After(now) {
			return
		}
	}
	next := []record{{Key: key, Snapshot: s}}
	for _, r := range records {
		if r.Key != key && r.At.After(now.Add(-ContextTTL)) && !r.At.After(now.Add(time.Minute)) {
			next = append(next, r)
		}
	}
	sort.SliceStable(next, func(i, j int) bool { return next[i].At.After(next[j].At) })
	if len(next) > MaxSessions {
		next = next[:MaxSessions]
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".context-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(encoded); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), path)
	}
}

func loadRecords(path string) ([]record, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxSidecarBytes {
		return nil, errors.New("context cache is not a supported regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, maxSidecarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxSidecarBytes {
		return nil, errors.New("context cache exceeds byte limit")
	}
	var records []record
	if err = json.Unmarshal(b, &records); err != nil {
		return nil, err
	}
	if len(records) > MaxSessions {
		return nil, errors.New("context cache exceeds session limit")
	}
	return records, nil
}

func Statusline(quotaPath, session string, started, now time.Time) Snapshot {
	if quotaPath == "" || session == "" {
		return Unknown("No statusline context reading for this session")
	}
	records, err := loadRecords(quotaPath + ".context.json")
	if errors.Is(err, os.ErrNotExist) {
		return Unknown("No statusline context reading for this session")
	}
	if err != nil {
		return Snapshot{Error: "Could not read statusline context cache", Reason: "Context unavailable"}
	}
	key := sessionKey(session)
	for _, r := range records {
		if r.Key == key && r.At.After(now.Add(-ContextTTL)) {
			if (r.Tokens != nil && !valid(r.Tokens)) || (r.Limit != nil && (limit(r.Limit) == nil)) {
				return Unknown("Stored context reading is invalid")
			}
			return r.Snapshot.AtTime(started, now)
		}
	}
	return Unknown("No recent statusline context reading for this session")
}
