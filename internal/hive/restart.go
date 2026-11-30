package hive

import "errors"

// PrepareRestart rejects new work only when no run (including ephemeral work)
// is active. The returned function restores launches if another guard fails.
func (r *Runner) PrepareRestart() (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.cancels) != 0 {
		return nil, errors.New("wait for Hivemind's agent jobs to finish before restarting")
	}
	r.restarting = true
	return func() { r.mu.Lock(); r.restarting = false; r.mu.Unlock() }, nil
}
