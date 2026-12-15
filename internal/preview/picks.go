package preview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

// A desktop window and a loopback server can review the same set. Lock
// the directory, which stays in place across atomic replacements of picked.json.
func lockReview(dir string, s Set) (*os.File, error) {
	if !SetID.MatchString(s.ID) {
		return nil, errors.New("invalid preview set")
	}
	f, err := os.Open(filepath.Join(dir, s.ID))
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// Completion is an empty file published by CloseSet. A missing review or
// damaged marker must never look like a deliberate selection or timeout.
func reviewClosed(dir string, s Set) (bool, error) {
	if !SetID.MatchString(s.ID) {
		return false, errors.New("invalid preview set")
	}
	info, err := os.Lstat(filepath.Join(dir, s.ID, "closed"))
	if errors.Is(err, os.ErrNotExist) {
		_, err = os.Stat(filepath.Join(dir, s.ID, "set.json"))
		return false, err
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() != 0 {
		return false, errors.New("damaged preview completion marker")
	}
	return true, nil
}

func SetPick(dir string, s Set, i int, on bool) ([]int, error) {
	if !s.Pick {
		return nil, errors.New("this preview does not ask for a pick")
	}
	if i < 0 || i >= len(s.Items) || s.Items[i].Kind != KindImage {
		return nil, errors.New("only an image can be picked")
	}
	lock, err := lockReview(dir, s)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if closed, err := reviewClosed(dir, s); err != nil {
		return nil, err
	} else if closed {
		return nil, errors.New("this review has already finished")
	}
	picks, err := Picks(dir, s)
	if err != nil {
		return nil, err
	}
	p := slices.DeleteFunc(picks, func(x int) bool { return x == i })
	if on {
		p = append(p, i)
	}
	slices.Sort(p)
	b, _ := json.Marshal(p)
	return p, announceFile(filepath.Join(dir, s.ID), "picked.json", b)
}

func Picks(dir string, s Set) ([]int, error) {
	if !SetID.MatchString(s.ID) {
		return nil, errors.New("invalid preview set")
	}
	b, err := readBounded(filepath.Join(dir, s.ID, "picked.json"), 4<<10)
	if errors.Is(err, os.ErrNotExist) {
		return []int{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read preview picks: %w", err)
	}
	// JSON null must not silently turn into a selection of image zero.
	var raw []*int
	if err := json.Unmarshal(b, &raw); err != nil || raw == nil {
		return nil, errors.New("saved preview picks are damaged")
	}
	p := make([]int, 0, len(raw))
	for _, i := range raw {
		if i == nil || *i < 0 || *i >= len(s.Items) || s.Items[*i].Kind != KindImage {
			return nil, errors.New("saved preview picks contain an invalid image")
		}
		if !slices.Contains(p, *i) {
			p = append(p, *i)
		}
	}
	slices.Sort(p)
	return p, nil
}

func CloseSet(dir string, s Set) error {
	lock, err := lockReview(dir, s)
	if err != nil {
		return err
	}
	defer lock.Close()
	if s.Pick {
		if _, err := Picks(dir, s); err != nil {
			return err
		}
	}
	if closed, err := reviewClosed(dir, s); err != nil || closed {
		return err
	}
	return announceFile(filepath.Join(dir, s.ID), "closed", nil)
}

func WaitPicks(ctx context.Context, dir string, s Set, every time.Duration) ([]string, bool, error) {
	t := time.NewTicker(every)
	defer t.Stop()
	// When the deadline falls between polls, check once more for a finish
	// already recorded before returning a timeout.
	done := false
	for {
		closed, err := reviewClosed(dir, s)
		if err != nil {
			return nil, false, err
		}
		if closed || done {
			return sources(dir, s, closed)
		}
		select {
		case <-ctx.Done():
			done = true
		case <-t.C:
		}
	}
}

func sources(dir string, s Set, closed bool) ([]string, bool, error) {
	p, err := Picks(dir, s)
	if err != nil {
		return nil, false, err
	}
	out := make([]string, 0, len(p))
	for _, i := range p {
		out = append(out, s.Items[i].Source)
	}
	return out, closed, nil
}
