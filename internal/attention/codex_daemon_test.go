package attention

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestCollectDaemonUsesThreadStatusWithoutSharedProcessInference(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now()
	path := filepath.Join(root, "session.jsonl")
	// An old incomplete tool call cannot determine which of a shared daemon's
	// threads is working or awaiting approval. Explicit thread metadata can.
	line := `{"type":"response_item","timestamp":"2026-10-01T10:00:00Z","payload":{"type":"function_call","name":"exec_command","call_id":"c1","arguments":"{\"cmd\":\"echo fixture\"}"}}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(path, store.FileState{}, []agent.Event{agent.Usage{Agent: "codex", Key: "u", Session: "root", At: now, Project: root}}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		state string
		stale bool
		want  State
	}{
		{"active", false, Working}, {"waitingOnApproval", false, Permission}, {"waitingOnUserInput", false, Idle}, {"waitingOnApproval", true, Pending},
	} {
		l := live.Live{PID: os.Getpid(), Start: now.Add(-time.Hour), Discovery: "codex-daemon", RuntimeState: tc.state, Stale: tc.stale, Cwd: root}
		rows := Collect(st, map[string]live.Live{"codex/root": l}, now, false)
		if len(rows) != 1 || rows[0].State != tc.want || rows[0].Discovery != "codex-daemon" || rows[0].Stale != tc.stale || rows[0].Pane != nil || rows[0].Exact == tc.stale {
			t.Fatalf("%+v: %+v", tc, rows)
		}
		// A session with usage but no indexed prompt has a file and no session summary.
		if rows[0].Project != root {
			t.Fatalf("lost daemon project with a readable transcript: got %q, want %q", rows[0].Project, root)
		}
		if tc.stale && rows[0].NeedsYou() {
			t.Fatal("stale daemon metadata could trigger a waiting notification")
		}
	}
	// The current daemon directory follows the thread when its old transcript
	// summary still points to another project.
	if err := st.Apply(path, store.FileState{}, []agent.Event{agent.Prompt{Agent: "codex", Key: "old", Session: "root", Project: "/old", At: now, Text: "example"}}); err != nil {
		t.Fatal(err)
	}
	moved := Collect(st, map[string]live.Live{"codex/root": {Discovery: "codex-daemon", RuntimeState: "active", Cwd: root}}, now, false)
	if len(moved) != 1 || moved[0].Project != root {
		t.Fatalf("moved daemon thread = %+v", moved)
	}
	// A newly discovered active root appears even before transcript ingestion.
	rows := Collect(st, map[string]live.Live{"codex/new": {Discovery: "codex-daemon", RuntimeState: "active", Cwd: root}}, now, false)
	if len(rows) != 1 || rows[0].State != Working || rows[0].Project != root {
		t.Fatalf("new active root = %+v", rows)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	rows = Collect(st, map[string]live.Live{"codex/root": {Discovery: "codex-daemon", RuntimeState: "active", Cwd: root}}, now, false)
	if len(rows) != 1 || rows[0].State != Working || rows[0].Activity != "Transcript unavailable" {
		t.Fatalf("unreadable transcript hid explicitly active root: %+v", rows)
	}
}
