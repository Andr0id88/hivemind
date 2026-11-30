package sweep

import (
	"path/filepath"
	"testing"
)

// Two Hivemind processes on one data dir (two Sweepers here, each with its
// own lock file descriptor): only the first sweeps and applies; the other
// does not run the model, says so in Status, and takes over once the first
// lets go.
func TestOneSweeperPerDataDir(t *testing.T) {
	s1, st, r1 := setup(t, oneCandidate)
	lock := filepath.Join(filepath.Dir(s1.State.Path), "brain-sweep.lock")
	s1.LockFile = lock
	r2 := &fakeRunner{answer: oneCandidate}
	s2 := &Sweeper{State: s1.State, Store: st, Runner: r2, Vault: s1.Vault, Folder: s1.Folder, Settings: s1.Settings, Now: s1.Now, LockFile: lock}
	t.Cleanup(s1.Release)
	t.Cleanup(s2.Release)

	if sw, err := s1.Status(); err != nil || sw.OtherSweeper {
		t.Fatalf("the first holds the lock: %+v %v", sw, err)
	}
	if worked := tick(t, s2); worked || r2.calls != 0 {
		t.Fatalf("the second does not sweep: worked %v, %d model runs", worked, r2.calls)
	}
	if sw, err := s2.Status(); err != nil || !sw.OtherSweeper {
		t.Fatalf("the second says another sweeps: %+v %v", sw, err)
	}

	// Nor does it apply: a pending candidate stays for the first.
	root := gitVault(t, s1, st)
	head := git(t, root, "rev-parse", "HEAD")
	seed(t, s1, &Candidate{Action: "new", Slug: "fresh", Description: "Fresh", Body: "f", Confidence: "high"})
	tick(t, s2)
	if c := cand(t, s2, "fresh"); c.State != "pending" || git(t, root, "rev-parse", "HEAD") != head {
		t.Fatalf("the second applied: %+v", c)
	}
	tick(t, s1)
	if c := cand(t, s1, "fresh"); c.State != "applied" || r1.calls != 0 {
		t.Fatalf("the first applies: %+v, %d model runs", c, r1.calls)
	}

	s1.Release()
	tick(t, s2)
	if sw, _ := s2.Status(); sw.OtherSweeper {
		t.Fatal("the second takes over once the first lets go")
	}
	if worked := tick(t, s1); worked || r1.calls != 0 {
		t.Fatal("released (the app stopping), the first sweeps no more")
	}
}
