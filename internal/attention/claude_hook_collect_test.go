package attention

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/claudehook"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestCollectUsesNotificationThenReturnsToTranscript(t *testing.T) {
	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 11, 3, 1, 0, 0, 0, time.UTC)
	path := filepath.Join(root, "session.jsonl")
	line := `{"type":"assistant","timestamp":"2026-11-03T00:59:00Z","message":{"content":[{"type":"tool_use","id":"t","name":"Bash","input":{"command":"echo fixture"}}]}}` + "\n"
	if err = os.WriteFile(path, []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	if err = st.Apply(path, store.FileState{}, []agent.Event{agent.Usage{Agent: "claude", Key: "u", Session: "s", At: now, Project: root}}); err != nil {
		t.Fatal(err)
	}
	lives := map[string]live.Live{"claude/s": {PID: 99999999, Start: now.Add(-time.Hour), Cwd: root}}
	input := `{"session_id":"s","hook_event_name":"Notification","notification_type":"permission_prompt"}`
	if err = claudehook.Record(root, strings.NewReader(input), now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	rows := Collect(st, lives, now, true, root)
	if len(rows) != 1 || rows[0].State != Permission || !rows[0].Exact {
		t.Fatalf("%+v", rows)
	}
	if err = claudehook.Record(root, strings.NewReader(`{"session_id":"s","hook_event_name":"PostToolUse"}`), now); err != nil {
		t.Fatal(err)
	}
	rows = Collect(st, lives, now, true, root)
	if len(rows) != 1 || rows[0].Exact {
		t.Fatalf("clear record should restore transcript-derived estimate: %+v", rows)
	}
}
