package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/Andr0id88/hivemind/internal/board"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/review"
)

type reviewAttempt struct {
	TaskID   string `json:"taskId"`
	RunID    string `json:"runId,omitempty"`
	Finished bool   `json:"finished"`
}

var attemptID = regexp.MustCompile(`^[a-f0-9]{32}$`)

// The entry marker is durable before the callback can start a paid run. Missing
// markers prove non-entry only for the new attempt IDs durably saved by the board.
func attemptReview(dir, taskID, attempt string, start func() (string, error)) (string, error) {
	if !attemptID.MatchString(attempt) {
		return "", errors.New("invalid review attempt")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, attempt+".json")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal(reviewAttempt{TaskID: taskID})
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = syncReviewDir(dir)
	}
	if err != nil {
		return "", err
	}
	run, startErr := start()
	b, _ = json.Marshal(reviewAttempt{TaskID: taskID, RunID: run, Finished: true})
	tmp, err := os.CreateTemp(dir, ".attempt-*")
	if err == nil {
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(b)
		if err == nil {
			err = tmp.Sync()
		}
		closeErr = tmp.Close()
		if err == nil {
			err = closeErr
		}
		if err == nil {
			err = os.Rename(tmp.Name(), path)
		}
		if err == nil {
			err = syncReviewDir(dir)
		}
	}
	if err != nil {
		return run, fmt.Errorf("review outcome could not be saved: %w", err)
	}
	return run, startErr
}
func syncReviewDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func strictRecoveryJSON(path string, dest any) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return errors.New("recovery record is not a bounded regular file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return errors.New("recovery record changed while opening")
	}
	b, err := io.ReadAll(io.LimitReader(f, (2<<20)+1))
	if err != nil {
		return err
	}
	if len(b) > 2<<20 {
		return errors.New("recovery record exceeds limit")
	}
	after, statErr := f.Stat()
	if statErr != nil || after.Size() != opened.Size() || after.ModTime() != opened.ModTime() || int64(len(b)) != opened.Size() {
		return errors.New("recovery record changed during inspection")
	}
	if json.Unmarshal(b, dest) != nil {
		return errors.New("recovery record is invalid")
	}
	return nil
}
func recoveryFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(entries) > 10000 {
		return nil, errors.New("too many recovery records; inspect history before proceeding")
	}
	var paths []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".json") {
			paths = append(paths, filepath.Join(dir, entry.Name()))
		}
	}
	return paths, nil
}
func reviewNotStarted(dir, records, runs, taskID, worktree, attempt string, runtime []hive.Run) error {
	if !attemptID.MatchString(attempt) {
		return errors.New("legacy review outcome is unknown; keep its reservation")
	}
	var marker reviewAttempt
	err := strictRecoveryJSON(filepath.Join(dir, attempt+".json"), &marker)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot inspect review attempt: %w", err)
	}
	if err == nil && (marker.TaskID != taskID || !marker.Finished || marker.RunID != "") {
		return errors.New("review may have started; attach its saved run or inspect Tools before proceeding")
	}
	paths, err := recoveryFiles(records)
	if err != nil {
		return err
	}
	for _, path := range paths {
		var r review.Review
		if err := strictRecoveryJSON(path, &r); err != nil {
			return fmt.Errorf("cannot inspect saved reviews: %w", err)
		}
		if r.Subject == "" || r.RunID == "" {
			return errors.New("saved review metadata is incomplete")
		}
		if r.Subject == "task:"+taskID {
			return errors.New("saved reviews exist for this task; attach the intended review instead")
		}
	}
	paths, err = recoveryFiles(runs)
	if err != nil {
		return err
	}
	for _, path := range paths {
		var r hive.Run
		if err := strictRecoveryJSON(path, &r); err != nil {
			return fmt.Errorf("cannot inspect runtime records: %w", err)
		}
		if r.ID == "" || r.Dir == "" || r.Status == "" {
			return errors.New("runtime metadata is incomplete")
		}
		if r.Dir == worktree && !reviewRunFinished(r) {
			return errors.New("runtime outcome is not known to be finished; inspect Tools and keep the reservation")
		}
	}
	for _, r := range runtime {
		if r.Dir == worktree && !reviewRunFinished(r) {
			return errors.New("a runtime in this task is not known to be finished; inspect it before recovery")
		}
	}
	return nil
}

// ResolveUnstartedReview is an explicit inspection action. Unknown metadata,
// unreadable records or any possibility of a paid run retain the reservation.
func (s *BoardService) ResolveUnstartedReview(id string) error {
	if s.reviews == nil {
		return errors.New("review recovery unavailable")
	}
	return s.engine.ResolveUnstartedReview(id, func(item board.Item) error {
		task, err := s.reviews.tasks.Get(item.TaskID)
		if err != nil {
			return err
		}
		runtime := s.reviews.runner.List(10001)
		if len(runtime) > 10000 {
			return errors.New("runtime history exceeds recovery limit")
		}
		return reviewNotStarted(s.attemptDir, filepath.Join(s.reviews.hub.Paths.Data, "reviews"), s.reviews.runner.Store, item.TaskID, task.Worktree, item.ReviewAttempt, runtime)
	})
}

func reviewRunFinished(r hive.Run) bool {
	return !r.Ended.IsZero() && (r.Status == hive.Done || r.Status == hive.Failed || r.Status == hive.Cancelled)
}
