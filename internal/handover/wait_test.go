package handover

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func fresh(t *testing.T) Handover {
	t.Helper()
	h, err := Start(t.TempDir(), Request{To: "codex", Dir: "/r", Task: "x"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func always(b bool) Alive { return func() (bool, error) { return b, nil } }

func TestWaitReturnsTheResultOnDone(t *testing.T) {
	h := fresh(t)
	os.WriteFile(filepath.Join(h.Out, "a.png"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(h.Dir, "result.md"), []byte("## Handoff\n### Goal\nbackgrounds\n### Done\nthree\n### Verified\nlooked\n### Open questions\nnone\n### Files touched\na.png\n### Commands run\nnone\n"), 0o600)
	os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
	r := Wait(context.Background(), h, always(true), time.Millisecond)
	if r.Status != Done || r.Result.Goal != "backgrounds" || len(r.Files) != 1 || r.Files[0] != filepath.Join(h.Out, "a.png") {
		t.Errorf("result = %+v", r)
	}
}

func TestDoneWithoutAResultWarns(t *testing.T) {
	h := fresh(t)
	os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
	r := Wait(context.Background(), h, always(true), time.Millisecond)
	if r.Status != Done || r.Warning == "" || !r.Result.Empty() {
		t.Errorf("result = %+v; want done with a warning", r)
	}
}

func TestAFreeTextResultIsTheBody(t *testing.T) {
	h := fresh(t)
	os.WriteFile(filepath.Join(h.Dir, "result.md"), []byte("made two, the third failed"), 0o600)
	os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
	if r := Wait(context.Background(), h, always(true), time.Millisecond); r.Result.Body != "made two, the third failed" {
		t.Errorf("body = %q", r.Result.Body)
	}
}

func TestAClosedPaneIsClosed(t *testing.T) {
	h := fresh(t)
	if r := Wait(context.Background(), h, always(false), time.Millisecond); r.Status != Closed {
		t.Errorf("status = %s; want closed", r.Status)
	}
}

func TestDoneWinsOverAClosedPane(t *testing.T) {
	h := fresh(t)
	os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
	if r := Wait(context.Background(), h, always(false), time.Millisecond); r.Status != Done {
		t.Errorf("status = %s; want done", r.Status)
	}
}

func TestWaitTreatsAFailedReadAsUnknown(t *testing.T) {
	h := fresh(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	failing := func() (bool, error) { return false, errors.New("tmux: server busy") }
	if r := Wait(ctx, h, failing, time.Millisecond); r.Status != Timeout {
		t.Errorf("status = %s; a failed read must not count as closed", r.Status)
	}
}

func TestOneMissedReadIsNotClosed(t *testing.T) {
	h := fresh(t)
	reads := 0
	flaky := func() (bool, error) {
		reads++
		if reads == 3 {
			os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
		}
		return reads != 1, nil // absent once, then present
	}
	if r := Wait(context.Background(), h, flaky, time.Millisecond); r.Status != Done {
		t.Errorf("status = %s; one absent read is not closed", r.Status)
	}
}

func TestTimeout(t *testing.T) {
	h := fresh(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if r := Wait(ctx, h, always(true), time.Millisecond); r.Status != Timeout {
		t.Errorf("status = %s; want timeout", r.Status)
	}
}

func TestDoneWrittenBetweenChecksStillWins(t *testing.T) {
	h := fresh(t)
	calls := 0
	absent := func() (bool, error) {
		calls++
		// On the 2nd call, write done before returning absent
		if calls == 2 {
			os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
		}
		return false, nil // absent on every read
	}
	if r := Wait(context.Background(), h, absent, time.Millisecond); r.Status != Done {
		t.Errorf("status = %s; done written between checks must win over closed", r.Status)
	}
}

func TestDoneWrittenAtTheDeadlineStillWins(t *testing.T) {
	h := fresh(t)
	called := false
	aliveWritesDone := func() (bool, error) {
		if !called {
			called = true
			// Write done inside alive, which runs after the top-of-loop done check
			os.WriteFile(filepath.Join(h.Dir, "done"), nil, 0o600)
		}
		return true, nil // always present
	}
	// Use context with timeout 0 to trigger cancellation immediately after first iteration
	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	if r := Wait(ctx, h, aliveWritesDone, time.Millisecond); r.Status != Done {
		t.Errorf("status = %s; done written at deadline must win over timeout", r.Status)
	}
}
