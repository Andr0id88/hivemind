package termthumb

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIsolatedTmuxCaptureLeavesWorkspaceUntouched(t *testing.T) {
	if os.Getenv("HIVEMIND_THUMBNAIL_TEST") != "1" {
		t.Skip("requires explicitly isolated test environment")
	}
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	socket := filepath.Join(t.TempDir(), "tmux.sock")
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("tmux", append([]string{"-S", socket, "-f", "/dev/null"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("tmux fixture: %v %s", err, out)
		}
		return string(out)
	}
	run("new-session", "-d", "-s", "fixture", "-x", "100", "-y", "30", "printf '\033[32mfixture first\033[0m\\n'; sleep 30")
	t.Cleanup(func() { exec.Command("tmux", "-S", socket, "kill-server").Run() })
	target := strings.TrimSpace(run("display-message", "-p", "-t", "fixture:0", "#{pane_id}"))
	run("new-window", "-t", "fixture:", "sleep 30")
	state := func() string {
		return run("list-panes", "-a", "-F", "#{session_id}:#{window_id}:#{pane_id}:#{pane_pid}:#{window_active}:#{pane_active}:#{pane_width}:#{pane_height}")
	}
	before := state()
	time.Sleep(50 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := Capture(ctx, target, func(ctx context.Context, args ...string) (string, error) {
		return Run(ctx, "tmux", append([]string{"-S", socket}, args...))
	}, func(tty string) bool { return strings.HasPrefix(tty, "/dev/pts/") })
	if err != nil || !strings.Contains(got.Text, "fixture first") || got.Columns != 100 {
		t.Fatalf("%+v %v", got, err)
	}
	if after := state(); before != after {
		t.Fatalf("capture mutated workspace: before=%s after=%s", before, after)
	}
}
