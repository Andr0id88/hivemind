package claudehook

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRecordsAreBoundedPrivateAndConcurrent(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	for i := 0; i < maxSessions+2; i++ {
		in := fmt.Sprintf(`{"session_id":"s%d","hook_event_name":"Notification","notification_type":"permission_prompt"}`, i)
		if err := Record(root, strings.NewReader(in), now); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(root, "claude-notifications")
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != maxSessions {
		t.Fatalf("count=%d err=%v", len(files), err)
	}
	old := now.Add(-8 * 24 * time.Hour)
	for _, p := range files {
		if err = os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := Record(root, strings.NewReader(`{"session_id":"same","hook_event_name":"PostToolUse"}`), now); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	n, err := Read(root, "same")
	if err != nil || n.Kind != "clear" {
		t.Fatalf("%+v %v", n, err)
	}
	files, _ = filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("expired records remain: %d", len(files))
	}
	st, err := os.Stat(files[0])
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("record mode %v %v", st, err)
	}
	if err = Record(root, strings.NewReader(strings.Repeat("x", (1<<20)+1)), now); err == nil {
		t.Fatal("oversized payload accepted")
	}
}
func TestRecordDoesNotFollowRecordSymlink(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "claude-notifications")
	os.Mkdir(dir, 0700)
	outside := filepath.Join(root, "private")
	os.WriteFile(outside, []byte("keep"), 0600)
	os.Symlink(outside, filepath.Join(dir, recordName("s")))
	if _, err := Read(root, "s"); err == nil {
		t.Fatal("followed record symlink")
	}
	if err := Record(root, strings.NewReader(`{"session_id":"s","hook_event_name":"PostToolUse"}`), time.Now()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(outside)
	if string(b) != "keep" {
		t.Fatal("record changed symlink target")
	}
}
