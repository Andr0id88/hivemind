package services

import (
	"errors"
	"sync"
)

// One process may prepare a source build, install a release, or hand off to
// another executable at a time. It never locks the user's tmux server.
var binaryOperation sync.Mutex

func acquireBinaryOperation() error {
	if !binaryOperation.TryLock() {
		return errors.New("another build, update, or restart is in progress; wait for it to finish")
	}
	return nil
}
