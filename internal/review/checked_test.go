package review

import (
	"encoding/json"
	"github.com/Andr0id88/hivemind/internal/hive"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheckedReviewsPreserveReadFailures(t *testing.T) {
	s := New(nil, t.TempDir())
	if rows, err := s.ForChecked("task:fixture"); err != nil || len(rows) != 0 {
		t.Fatalf("absent review directory: %v %v", rows, err)
	}
	if err := os.MkdirAll(s.recordDir(), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.recordDir(), "broken.json"), []byte("invalid JSON"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForChecked("task:fixture"); err == nil {
		t.Fatal("corrupt review was reported as no running reviews")
	}
}

func TestCheckedReviewsRefusesCancelledRunUntilExecutionEnds(t *testing.T) {
	dir := t.TempDir()
	runID := "abc123"
	writeRun := func(ended time.Time) {
		t.Helper()
		b, _ := json.Marshal(hive.Run{ID: runID, Status: hive.Cancelled, Ended: ended})
		if err := os.WriteFile(filepath.Join(dir, runID+".json"), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeRun(time.Time{})
	s := New(&hive.Runner{Store: dir}, t.TempDir())
	if err := s.put(Review{Subject: "task:fixture", RunID: runID}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForChecked("task:fixture"); err == nil {
		t.Fatal("cancellation request was treated as completed execution")
	}
	writeRun(time.Now())
	s.runner = &hive.Runner{Store: dir}
	if rows, err := s.ForChecked("task:fixture"); err != nil || len(rows) != 1 {
		t.Fatalf("finished cancellation not recognized: %+v %v", rows, err)
	}
}
