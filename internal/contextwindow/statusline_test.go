package contextwindow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func status(session string, used int64) []byte {
	return []byte(fmt.Sprintf(`{"session_id":%q,"cwd":"/private/source","transcript_path":"/private/transcript","model":{"id":"fixture-model"},"context_window":{"context_window_size":200000,"total_input_tokens":99999999,"current_usage":{"input_tokens":%d,"cache_read_input_tokens":10000,"cache_creation_input_tokens":1000,"output_tokens":50000}}}`, session, used))
}
func TestStatuslineOnlyMinimalPrivateContextAndNoBillingTotals(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "quota.jsonl")
	RecordStatusline(status("private-session-id", 100), path, clock)
	got := Statusline(path, "private-session-id", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 11100 || got.Limit == nil || *got.Limit != 200000 {
		t.Fatalf("snapshot=%+v", got)
	}
	b, err := os.ReadFile(path + ".context.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"/private", "private-session-id", "output_tokens", "99999999"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("sidecar retained %s", secret)
		}
	}
	st, _ := os.Stat(path + ".context.json")
	if st.Mode().Perm() != 0600 {
		t.Fatalf("mode=%v", st.Mode())
	}
	st, _ = os.Stat(filepath.Dir(path))
	if st.Mode().Perm() != 0700 {
		t.Fatalf("dir mode=%v", st.Mode())
	}
	if got := Statusline(path, "other", clock, clock); got.Tokens != nil {
		t.Fatalf("cross-session reading: %+v", got)
	}
}
func TestStatuslineCompactionResetWinsOverOlderTranscript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	RecordStatusline(status("s", 100), path, clock.Add(-time.Minute))
	RecordStatusline([]byte(`{"session_id":"s","model":{"id":"fixture-model"},"context_window":{"context_window_size":200000,"current_usage":null}}`), path, clock)
	got := Combine(Snapshot{Tokens: ptr(190000), At: clock.Add(-time.Minute)}, Statusline(path, "s", clock.Add(-time.Hour), clock), clock.Add(-time.Hour), clock)
	if got.Tokens != nil || !strings.Contains(got.Reason, "compaction") {
		t.Fatalf("reset ignored: %+v", got)
	}
	// A later transcript compaction also supersedes a still-cached statusline reading.
	compact := Read("claude", transcript(t, `{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-03T02:00:00Z"}`), "s", clock.Add(-time.Hour), clock)
	if got = Combine(compact, Snapshot{Tokens: ptr(190000), At: clock.Add(-time.Minute)}, clock.Add(-time.Hour), clock); got.Tokens != nil {
		t.Fatalf("old tap survived compaction: %+v", got)
	}
}
func TestStatuslineBoundedRetentionAndConcurrentSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			recordStatusline(status(fmt.Sprint(i), int64(i)), path, clock, 5*time.Second)
		}(i)
	}
	wg.Wait()
	for i := 0; i < 12; i++ {
		if got := Statusline(path, fmt.Sprint(i), clock.Add(-time.Minute), clock); got.Tokens == nil || *got.Tokens != int64(i)+11000 {
			t.Fatalf("lost concurrent session %d: %+v", i, got)
		}
	}
	for i := 0; i < MaxSessions+3; i++ {
		RecordStatusline(status(fmt.Sprint(i), 1), path, clock.Add(time.Duration(i)*time.Second))
	}
	got, err := loadRecords(path + ".context.json")
	if err != nil || len(got) != MaxSessions {
		t.Fatalf("retained %d, err=%v", len(got), err)
	}
	if got := Statusline(path, "1", clock, clock.Add(ContextTTL+time.Hour)); got.Tokens != nil {
		t.Fatalf("expired context retained: %+v", got)
	}
}
func TestStatuslineRejectsMissingIdentityInvalidUsageAndSymlinkWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	RecordStatusline([]byte(`{"context_window":{"current_usage":{"input_tokens":1}}}`), path, clock)
	if _, err := os.Stat(path + ".context.json"); !os.IsNotExist(err) {
		t.Fatalf("record without session created file: %v", err)
	}
	target := filepath.Join(t.TempDir(), "protected")
	os.WriteFile(target, []byte("keep"), 0600)
	os.Symlink(target, path+".context.json")
	RecordStatusline(status("s", 1), path, clock)
	b, _ := os.ReadFile(target)
	if string(b) != "keep" {
		t.Fatal("symlink target modified")
	}
	if got := Statusline(path, "s", clock, clock); got.Error == "" {
		t.Fatalf("corrupt sidecar not reported: %+v", got)
	}
}

func TestStatuslineNeverWaitsIndefinitelyForAnotherWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	lock, err := os.OpenFile(path+".context.json.lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	done := make(chan struct{})
	go func() { RecordStatusline(status("s", 1), path, clock); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("statusline blocked on another writer")
	}
	if _, err := os.Stat(path + ".context.json"); !os.IsNotExist(err) {
		t.Fatalf("contended capture must not bypass the held lock: %v", err)
	}
}

func TestDelayedStatuslineCannotUndoNewerCompactionReset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	RecordStatusline([]byte(`{"session_id":"s","context_window":{"context_window_size":200000,"current_usage":null}}`), path, clock)
	RecordStatusline(status("s", 150000), path, clock.Add(-time.Second))
	got := Statusline(path, "s", clock.Add(-time.Hour), clock)
	if got.Tokens != nil || !got.At.Equal(clock) {
		t.Fatalf("old callback replaced reset: %+v", got)
	}
}
func TestSidecarReadRejectsOversizedCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	if err := os.WriteFile(path+".context.json", []byte(strings.Repeat(" ", maxSidecarBytes+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if got := Statusline(path, "s", clock, clock); got.Error == "" {
		t.Fatalf("oversized cache not reported: %+v", got)
	}
}

func TestPriorProcessLimitOnlyReadingCannotSupplyNewSessionCapacity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota")
	RecordStatusline([]byte(`{"session_id":"s","model":{"id":"fixture-model"},"context_window":{"context_window_size":1000000,"current_usage":null}}`), path, clock.Add(-time.Minute))
	started := clock.Add(-30 * time.Second)
	cached := Statusline(path, "s", started, clock)
	got := Combine(Snapshot{Tokens: ptr(64000), Model: "fixture-model", At: clock}, cached, started, clock)
	if !cached.Stale || got.Limit != nil {
		t.Fatalf("borrowed old process limit: cached=%+v, combined=%+v", cached, got)
	}
}
