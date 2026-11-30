package preview

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func SetPick(dir string, s Set, i int, on bool) ([]int, error) {
	if !s.Pick {
		return nil, errors.New("this preview does not ask for a pick")
	}
	if i < 0 || i >= len(s.Items) || s.Items[i].Kind != KindImage {
		return nil, errors.New("only an image can be picked")
	}
	p := slices.DeleteFunc(Picks(dir, s), func(x int) bool { return x == i })
	if on {
		p = append(p, i)
	}
	slices.Sort(p)
	b, _ := json.Marshal(p)
	return p, announceFile(filepath.Join(dir, s.ID), "picked.json", b)
}

func Picks(dir string, s Set) []int {
	p := []int{}
	b, err := readBounded(filepath.Join(dir, s.ID, "picked.json"), 4<<10)
	if err != nil {
		return p
	}
	var raw []int
	if json.Unmarshal(b, &raw) != nil {
		return p
	}
	for _, i := range raw {
		if i >= 0 && i < len(s.Items) && s.Items[i].Kind == KindImage && !slices.Contains(p, i) {
			p = append(p, i)
		}
	}
	slices.Sort(p)
	return p
}

func CloseSet(dir string, s Set) error {
	return os.WriteFile(filepath.Join(dir, s.ID, "closed"), nil, 0o600)
}

func WaitPicks(ctx context.Context, dir string, s Set, every time.Duration) ([]string, bool) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if _, err := os.Stat(filepath.Join(dir, s.ID, "closed")); err == nil {
			return sources(dir, s), true
		}
		select {
		case <-ctx.Done():
			return sources(dir, s), false
		case <-t.C:
		}
	}
}

func sources(dir string, s Set) []string {
	out := []string{}
	for _, i := range Picks(dir, s) {
		out = append(out, s.Items[i].Source)
	}
	return out
}
