package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/hive"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewAttemptDurableBeforePaidStartAndNeverRepeated(t *testing.T) {
	dir := t.TempDir()
	attempt := strings.Repeat("a", 32)
	calls := 0
	run, err := attemptReview(dir, "task", attempt, func() (string, error) {
		calls++
		var marker reviewAttempt
		if err := strictRecoveryJSON(filepath.Join(dir, attempt+".json"), &marker); err != nil || marker.TaskID != "task" || marker.Finished {
			t.Fatalf("missing prelaunch intent %+v %v", marker, err)
		}
		return "run-known", nil
	})
	if err != nil || run != "run-known" || calls != 1 {
		t.Fatalf("%s %v calls %d", run, err, calls)
	}
	if _, err := attemptReview(dir, "task", attempt, func() (string, error) { calls++; return "duplicate", nil }); err == nil || calls != 1 {
		t.Fatal("attempt repeated")
	}
	if err := reviewNotStarted(dir, t.TempDir(), t.TempDir(), "task", "/fixture", attempt, nil); err == nil {
		t.Fatal("started run released")
	}
	blocked := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocked, []byte("x"), 0600)
	if _, err := attemptReview(blocked, "task", strings.Repeat("b", 32), func() (string, error) { calls++; return "bad", nil }); err == nil || calls != 1 {
		t.Fatal("paid run started before durable intent")
	}
}
func TestUnstartedReviewRecoveryIsStrictAndConservative(t *testing.T) {
	dir, records, runs := t.TempDir(), t.TempDir(), t.TempDir()
	attempt := strings.Repeat("c", 32)
	check := func() error { return reviewNotStarted(dir, records, runs, "task", "/fixture", attempt, nil) }
	if err := check(); err != nil {
		t.Fatal("before entry should resolve", err)
	}
	if _, err := attemptReview(dir, "task", attempt, func() (string, error) { return "", errors.New("no reviewer available") }); err == nil {
		t.Fatal("callback error lost")
	}
	if err := check(); err != nil {
		t.Fatal("recorded prelaunch failure should resolve", err)
	}
	write := func(path string, value any) {
		b, _ := json.Marshal(value)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, attempt+".json"), reviewAttempt{TaskID: "task"})
	if err := check(); err == nil {
		t.Fatal("uncertain mid-launch released")
	}
	os.Remove(filepath.Join(dir, attempt+".json"))
	os.WriteFile(filepath.Join(records, "corrupt.json"), []byte("{"), 0600)
	if err := check(); err == nil {
		t.Fatal("corrupt saved review treated as empty")
	}
	os.Remove(filepath.Join(records, "corrupt.json"))
	write(filepath.Join(runs, "active.json"), hive.Run{ID: "active", Dir: "/fixture", Status: hive.Running})
	if err := check(); err == nil {
		t.Fatal("persisted active run ignored")
	}
	os.Remove(filepath.Join(runs, "active.json"))
	if err := reviewNotStarted(dir, records, runs, "task", "/fixture", attempt, []hive.Run{{Dir: "/fixture", Status: hive.Running}}); err == nil {
		t.Fatal("runtime active run ignored")
	}
	if err := reviewNotStarted(dir, records, runs, "task", "/fixture", "", nil); err == nil {
		t.Fatal("legacy unknown released")
	}
}

func TestReviewRecoveryRequiresKnownTerminalStateAndEndTime(t *testing.T) {
	for _, status := range []hive.Status{"unknown", hive.Running, hive.Done, hive.Failed, hive.Cancelled} {
		for _, ended := range []bool{false, true} {
			t.Run(string(status)+fmt.Sprint(ended), func(t *testing.T) {
				dir, records, runs := t.TempDir(), t.TempDir(), t.TempDir()
				attempt := strings.Repeat("d", 32)
				r := hive.Run{ID: "fixture-run", Dir: "/fixture", Status: status}
				if ended {
					r.Ended = time.Now()
				}
				want := ended && (status == hive.Done || status == hive.Failed || status == hive.Cancelled)
				err := reviewNotStarted(dir, records, runs, "task", "/fixture", attempt, []hive.Run{r})
				if (err == nil) != want {
					t.Fatalf("runtime status %s ended=%v err=%v", status, ended, err)
				}
				b, _ := json.Marshal(r)
				os.WriteFile(filepath.Join(runs, "run.json"), b, 0600)
				err = reviewNotStarted(dir, records, runs, "task", "/fixture", attempt, nil)
				if (err == nil) != want {
					t.Fatalf("disk status %s ended=%v err=%v", status, ended, err)
				}
			})
		}
	}
}
