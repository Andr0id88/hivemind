package tasks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

const maxCheckHistory = 20
const maxCheckRecord = 2 << 20

// Sequence IDs are monotonic under the per-task lock even when wall time moves
// backwards. The latest failed/interrupted run can never reveal an older pass.
func (s *Store) checkFiles(t Task) ([]os.DirEntry, error) {
	files, err := os.ReadDir(s.checkDir(t))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var records []os.DirEntry
	for _, file := range files {
		if !strings.HasSuffix(file.Name(), ".json") {
			continue
		}
		if _, err := strconv.ParseUint(strings.TrimSuffix(file.Name(), ".json"), 10, 64); err != nil {
			return nil, errors.New("invalid check record filename")
		}
		records = append(records, file)
	}
	sort.Slice(records, func(i, j int) bool {
		a, _ := strconv.ParseUint(strings.TrimSuffix(records[i].Name(), ".json"), 10, 64)
		b, _ := strconv.ParseUint(strings.TrimSuffix(records[j].Name(), ".json"), 10, 64)
		return a > b
	})
	return records, nil
}
func (s *Store) nextCheckID(t Task, now uint64) (string, error) {
	records, err := s.checkFiles(t)
	if err != nil {
		return "", err
	}
	if len(records) > 0 {
		previous, _ := strconv.ParseUint(strings.TrimSuffix(records[0].Name(), ".json"), 10, 64)
		if previous == math.MaxUint64 {
			return "", errors.New("check record sequence exhausted")
		}
		if now <= previous {
			now = previous + 1
		}
	}
	return fmt.Sprintf("%020d", now), nil
}
func (s *Store) pruneChecks(t Task) error {
	records, err := s.checkFiles(t)
	if err != nil {
		return err
	}
	for i := maxCheckHistory; i < len(records); i++ {
		if err := os.Remove(filepath.Join(s.checkDir(t), records[i].Name())); err != nil {
			return err
		}
	}
	return nil
}
func (s *Store) checkHistory(t Task) ([]CheckRun, error) {
	records, err := s.checkFiles(t)
	if err != nil {
		return nil, err
	}
	history := []CheckRun{}
	if len(records) == 0 {
		return history, nil
	}
	if len(records) > maxCheckHistory {
		return nil, errors.New("too many check records; refusing an unbounded history read")
	}
	root, err := os.OpenRoot(s.checkDir(t))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, file := range records {
		f, err := root.OpenFile(file.Name(), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
		if err != nil {
			return nil, err
		}
		st, err := f.Stat()
		if err != nil {
			f.Close()
			return nil, err
		}
		if !st.Mode().IsRegular() || st.Size() > maxCheckRecord {
			f.Close()
			return nil, errors.New("invalid or oversized check record")
		}
		b, err := io.ReadAll(io.LimitReader(f, maxCheckRecord+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if len(b) > maxCheckRecord {
			return nil, errors.New("oversized check record")
		}
		var r CheckRun
		if err := json.Unmarshal(b, &r); err != nil {
			return nil, fmt.Errorf("damaged check record: %w", err)
		}
		if r.ID+".json" != file.Name() {
			return nil, errors.New("check record ID does not match its file")
		}
		history = append(history, r)
	}
	return history, nil
}
