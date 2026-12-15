package preview

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"
)

func pickSet(t *testing.T) (string, Set) {
	t.Helper()
	src, dir := t.TempDir(), t.TempDir()
	md := filepath.Join(src, "r.md")
	os.WriteFile(md, []byte("# r"), 0o600)
	s, err := PublishSet(dir, []string{md, pngFile(t, src, "a.png", 2, 2), pngFile(t, src, "b.png", 2, 2)}, "", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return dir, s
}

func TestPickAndWait(t *testing.T) {
	dir, s := pickSet(t)
	if _, err := SetPick(dir, s, 2, true); err != nil {
		t.Fatal(err)
	}
	CloseSet(dir, s)
	got, closed, err := WaitPicks(context.Background(), dir, s, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if !closed || len(got) != 1 || got[0] != s.Items[2].Source {
		t.Errorf("picks %v closed %v", got, closed)
	}
}

func TestADocumentIsNeverPicked(t *testing.T) {
	dir, s := pickSet(t)
	if _, err := SetPick(dir, s, 0, true); err == nil {
		t.Error("a document was picked")
	}
}

func TestNoPickingWithoutPick(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	s, _ := PublishSet(dir, []string{pngFile(t, src, "a.png", 2, 2)}, "", false, time.Now())
	if _, err := SetPick(dir, s, 0, true); err == nil {
		t.Error("picked in a set that does not ask for picks")
	}
}

func TestPicksSurviveReopen(t *testing.T) {
	dir, s := pickSet(t)
	SetPick(dir, s, 1, true)
	SetPick(dir, s, 2, true)
	SetPick(dir, s, 1, false)
	if p, err := Picks(dir, s); err != nil || len(p) != 1 || p[0] != 2 {
		t.Errorf("picks %v; want [2]", p)
	}
	CloseSet(dir, s)
	CloseSet(dir, s) // closed twice (reopened with Leader v, closed again)
	if got, _, err := WaitPicks(context.Background(), dir, s, time.Millisecond); err != nil || len(got) != 1 {
		t.Errorf("picks after a second close: %v", got)
	}
}

func TestWaitPicksTimesOut(t *testing.T) {
	dir, s := pickSet(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	got, closed, err := WaitPicks(ctx, dir, s, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if closed || got == nil {
		t.Errorf("closed %v, picks %v; want not closed and an empty list", closed, got)
	}
}

func TestDamagedPicksCannotBeOverwrittenOrFinished(t *testing.T) {
	for _, bad := range []string{"[1,", "null", "[0]", "[42]", "[1,null]"} {
		t.Run(bad, func(t *testing.T) {
			dir, s := pickSet(t)
			path := filepath.Join(dir, s.ID, "picked.json")
			if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := SetPick(dir, s, 2, true); err == nil {
				t.Error("replaced unreadable picks")
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != bad {
				t.Errorf("picks changed to %q: %v", b, err)
			}
			if err := CloseSet(dir, s); err == nil {
				t.Error("finished review with unreadable picks")
			}
			if _, err := os.Stat(filepath.Join(dir, s.ID, "closed")); !os.IsNotExist(err) {
				t.Error("published invalid result to CLI")
			}
		})
	}
}

func TestCompletedReviewKeepsTheResultSentToTheCLI(t *testing.T) {
	dir, s := pickSet(t)
	if _, err := SetPick(dir, s, 1, true); err != nil {
		t.Fatal(err)
	}
	if err := CloseSet(dir, s); err != nil {
		t.Fatal(err)
	}
	if _, err := SetPick(dir, s, 2, true); err == nil {
		t.Error("a second viewer changed a finished review")
	}
}

func TestWaitPicksChecksCompletionBetweenLastTickAndDeadline(t *testing.T) {
	dir, set := pickSet(t)
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		go func() {
			time.Sleep(100 * time.Millisecond)
			if _, err := SetPick(dir, set, 1, true); err != nil {
				t.Error(err)
			}
			if err := CloseSet(dir, set); err != nil {
				t.Error(err)
			}
		}()
		got, closed, err := WaitPicks(ctx, dir, set, 500*time.Millisecond)
		if err != nil || !closed || len(got) != 1 || got[0] != set.Items[1].Source {
			t.Fatalf("finished before the deadline, got picks %v closed=%v err=%v", got, closed, err)
		}
	})
}

func TestDamagedCompletionCannotReleaseAReview(t *testing.T) {
	for _, kind := range []string{"directory", "unexpected data"} {
		t.Run(kind, func(t *testing.T) {
			dir, s := pickSet(t)
			path := filepath.Join(dir, s.ID, "closed")
			var err error
			if kind == "directory" {
				err = os.Mkdir(path, 0700)
			} else {
				err = os.WriteFile(path, []byte("invalid"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if paths, closed, err := WaitPicks(ctx, dir, s, time.Millisecond); closed || paths != nil || err == nil {
				t.Errorf("wait returned paths=%v closed=%v err=%v", paths, closed, err)
			}
			if h, err := ListSets(dir); err != nil || len(h.Problems) != 1 || len(h.PendingReviews) != 0 {
				t.Errorf("history did not flag damaged review: %+v, %v", h, err)
			}
			if err := CloseSet(dir, s); err == nil {
				t.Error("overwrote damaged completion marker")
			}
		})
	}
}

func TestMissingReviewDoesNotLookLikeAnEmptyTimeout(t *testing.T) {
	dir, s := pickSet(t)
	if err := os.Rename(filepath.Join(dir, s.ID), filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if paths, closed, err := WaitPicks(ctx, dir, s, time.Millisecond); closed || paths != nil || !os.IsNotExist(err) {
		t.Fatalf("wait returned paths=%v closed=%v err=%v", paths, closed, err)
	}
}
