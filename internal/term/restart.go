package term

import (
	"context"
	"fmt"
)

// WaitClosed waits for requested PTYs to exit, including the normal kill grace
// period. A restart must not race a process that is still shutting down.
func (m *Manager) WaitClosed(ctx context.Context, ids []string) error {
	m.mu.Lock()
	var waits []<-chan struct{}
	for _, id := range ids {
		if _, ok := m.open[id]; ok {
			m.mu.Unlock()
			return fmt.Errorf("terminal %s is still open", id)
		}
		if r := m.closing[id]; r != nil {
			waits = append(waits, r.exited)
		}
	}
	m.mu.Unlock()
	for _, done := range waits {
		select {
		case <-done:
		case <-ctx.Done():
			return fmt.Errorf("waiting for terminal shutdown: %w", ctx.Err())
		}
	}
	return nil
}

// PrepareRestart prevents a new PTY racing a restart. Only the tmux attach
// terminal may remain; tmux owns its agents outside this process.
func (m *Manager) PrepareRestart(attach string) (func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, r := range m.open {
		if id != attach {
			return nil, fmt.Errorf("close the separate terminal tab %q before restarting; use the tmux workspace for agents that should survive restarts", r.Title)
		}
	}
	if len(m.closing) != 0 {
		return nil, fmt.Errorf("wait for closing terminal tabs to finish")
	}
	m.restarting = true
	return func() { m.mu.Lock(); m.restarting = false; m.mu.Unlock() }, nil
}
