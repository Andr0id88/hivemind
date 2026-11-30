package sweep

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// sole is whether this Sweeper is the one that sweeps and applies for its
// data dir: it holds an exclusive lock on LockFile, taken on the first try
// that gets it and kept, file open, for the life of the process (Release
// lets it go). Another Hivemind on the machine (the app beside a dev
// hivemind-server sharing $HOME) shares the state file, and fileMu only
// serialises one process: two sweeping would pay for one session twice and
// write over each other's state. A process that cannot get the lock does
// neither, and says so. No LockFile is no lock (one process, as in tests).
//
// The lock does not cover the user's own actions: a manual accept, dismiss
// or undo in the other instance still writes the state file, serialised
// only within its process. They are rare and by hand; a clash loses at
// most that one change to the state, not a note.
func (s *Sweeper) sole() (bool, error) {
	s.lockMu.Lock()
	defer s.lockMu.Unlock()
	if s.LockFile == "" {
		return true, nil
	}
	if s.lockF != nil {
		return true, nil
	}
	if s.released {
		return false, nil
	}
	f, err := os.OpenFile(s.LockFile, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return false, fmt.Errorf("the sweep's lock: %w", err)
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			s.other = true
			return false, nil
		}
		return false, fmt.Errorf("the sweep's lock %s: %w", s.LockFile, err)
	}
	s.lockF, s.other = f, false
	return true, nil
}

// otherSweeps is whether the last try for the lock found another process
// holding it.
func (s *Sweeper) otherSweeps() bool {
	s.lockMu.Lock()
	defer s.lockMu.Unlock()
	return s.other
}

// Release lets the lock go, for good: the app is stopping, and this
// Sweeper sweeps no more.
func (s *Sweeper) Release() {
	s.lockMu.Lock()
	defer s.lockMu.Unlock()
	s.released = true
	if s.lockF != nil {
		s.lockF.Close() // closing the last descriptor drops the flock
		s.lockF = nil
	}
}
