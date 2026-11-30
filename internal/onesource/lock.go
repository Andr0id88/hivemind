package onesource

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

// A short-lived lock also serializes the desktop, server and sync daemon.
// It is held across the read/compare/write/state transaction.
func (e *Engine) processLock() (func(), error) {
	if err := os.MkdirAll(filepath.Dir(e.State), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(e.State+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}
