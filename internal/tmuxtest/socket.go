// Package tmuxtest isolates tests that start a real tmux server.
package tmuxtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Socket returns a private -L name and stops the server at test cleanup.
// Use a short directory because tmux adds its own directory and socket name
// to TMUX_TMPDIR, all of which must fit in a Unix socket address.
func Socket(t *testing.T) string {
	t.Helper()
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("tmux unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "hm-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	t.Setenv("TMUX_TMPDIR", root)
	name := filepath.Base(root)
	stop := exec.Command(tmux, "-L", name, "kill-server")
	// Tests can install a wrapper or start a second server later.
	stop.Env = os.Environ()
	t.Cleanup(func() { _ = stop.Run() })
	return name
}
