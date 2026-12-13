package attention

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A screenshot read after a launch is one line of half a megabyte: the
// launch must not fall out of what is looked at with it.
func TestALaunchBeforeAHugeLineIsKept(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.jsonl")
	write(t, f, strings.Join([]string{
		`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"b1","name":"Agent","input":{"description":"Implement Task 1"}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"b1","content":"ok"}]},"toolUseResult":{"isAsync":true,"agentId":"ag1"}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:03Z","message":{"content":[{"type":"tool_result","tool_use_id":"r1","content":[{"type":"image","source":{"data":"` + strings.Repeat("A", 600<<10) + `"}}]}]}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"Running."}]}}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
	}, "\n")+"\n")
	s, _, err := readSession("claude", f, true)
	if err != nil {
		t.Fatal(err)
	}
	if s = Background(s, t0); s.State != Working || s.Background != 1 {
		t.Errorf("launch before a 600 KB line = %+v", s)
	}
	// Its notification arrives later, appended.
	a, _ := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
	a.WriteString(`{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-01T10:01:00Z","content":"<task-notification><tool-use-id>b1</tool-use-id></task-notification>"}` + "\n")
	a.Close()
	if s, _, _ = readSession("claude", f, true); Background(s, t0).Background != 0 {
		t.Errorf("after its notification = %+v", Background(s, t0))
	}
}

// The ledger a run names at its start stays found after a huge line.
func TestAWorkspaceMentionBeforeAHugeLineIsKept(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.jsonl")
	write(t, f, `{"type":"user","timestamp":"2026-10-01T10:00:01Z","message":{"content":[{"type":"tool_result","tool_use_id":"x","content":"/home/u/repo/r/.superpowers/sdd/2026-10-01-p"}]}}`+"\n"+
		`{"type":"user","timestamp":"2026-10-01T10:00:03Z","message":{"content":[{"type":"tool_result","tool_use_id":"r1","content":"`+strings.Repeat("A", 600<<10)+`"}]}}`+"\n")
	_, ws, err := readSession("claude", f, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 || ws[0] != "/home/u/repo/r/.superpowers/sdd/2026-10-01-p" {
		t.Errorf("workspaces = %v", ws)
	}
}

// A session running a tool in the foreground keeps its background tasks:
// Decide turns the pending call into running or a permission prompt and
// must not drop them.
func TestDecideKeepsTheBackground(t *testing.T) {
	s := Classify("claude", lines(
		`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"b1","name":"Bash","input":{"command":"make check"}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"b1","content":"ok"}]},"toolUseResult":{"backgroundTaskId":"bg1"}}`,
		`{"type":"assistant","timestamp":"2026-10-01T10:00:03Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"go test"}}]}}`,
	))
	if s.State != Pending {
		t.Fatalf("setup: %+v", s)
	}
	for _, started := range []bool{true, false} {
		d := Background(Decide(s, t0.Add(time.Minute), started), t0)
		if d.Background != 1 || len(d.Launches()) != 1 {
			t.Errorf("Decide(started=%v) dropped the background: %+v", started, d)
		}
	}
}

// A background shell or monitor may never end (a dev server, a
// port-forward, tail -f): it gets a row, but a turn over with only those
// running waits for the user.
func TestLastingBackgroundStillNeedsYou(t *testing.T) {
	for _, tool := range []string{"Bash", "Monitor"} {
		s := Background(Classify("claude", lines(
			`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"b1","name":"`+tool+`","input":{"command":"npm run dev"}}]}}`,
			`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"b1","content":"ok"}]},"toolUseResult":{"backgroundTaskId":"bg1","taskId":"bg1"}}`,
			`{"type":"assistant","timestamp":"2026-10-01T10:00:05Z","message":{"stop_reason":"end_turn","content":[{"type":"text","text":"The dev server is up. Which page next?"}]}}`,
			`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`,
		)), t0)
		if !s.NeedsYou() || s.Background != 1 || len(s.Launches()) != 1 {
			t.Errorf("%s: turn over, only a lasting task running = %+v", tool, s)
		}
	}
}

// Some notifications name only the task's own id, not the call.
func TestANotificationByTaskIDEndsItsLaunch(t *testing.T) {
	s := Background(Classify("claude", lines(
		`{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"a1","name":"Agent","input":{}}]}}`,
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"a1","content":"ok"}]},"toolUseResult":{"isAsync":true,"agentId":"ag7"}}`,
		`{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-01T10:01:00Z","content":"<task-notification>\n<task-id>ag7</task-id>\n<status>completed</status>\n</task-notification>"}`,
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:01:06Z"}`,
	)), t0)
	if s.Background != 0 || !s.NeedsYou() {
		t.Errorf("reported by task id = %+v", s)
	}
}

// The CLI looks once per tmux tick: it reads the tail only and keeps no
// tracker, so a file of hundreds of MB costs no more than the tail.
func TestTailOnlyKeepsNoTracker(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.jsonl")
	write(t, f, `{"type":"assistant","timestamp":"2026-10-01T10:00:01Z","message":{"stop_reason":"tool_use","content":[{"type":"tool_use","id":"a1","name":"Agent","input":{}}]}}`+"\n"+
		`{"type":"user","timestamp":"2026-10-01T10:00:02Z","message":{"content":[{"type":"tool_result","tool_use_id":"a1","content":"ok"}]},"toolUseResult":{"isAsync":true,"agentId":"ag1"}}`+"\n"+
		`{"type":"system","subtype":"turn_duration","timestamp":"2026-10-01T10:00:06Z"}`+"\n")
	s, _, err := readSession("claude", f, false)
	if err != nil {
		t.Fatal(err)
	}
	trackersMu.Lock()
	_, kept := trackers[f]
	trackersMu.Unlock()
	if kept {
		t.Error("the tail-only view built a tracker")
	}
	if Background(s, t0).Background != 1 {
		t.Errorf("the tail still sees a launch in it: %+v", Background(s, t0))
	}
}

// A session inside a shared database (opencode) has no transcript to tail:
// while the database is there, it is the unknown-agent fallback, working
// as of the database's last change, never an error that hides the session.
func TestSessionInSharedDatabaseIsTheFallback(t *testing.T) {
	db := filepath.Join(t.TempDir(), "opencode.db")
	write(t, db, "SQLite format 3")
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	os.Chtimes(db, at, at)
	s, _, err := readSession("opencode", db+"#ses_x", true)
	if err != nil {
		t.Fatal(err)
	}
	if s.State != Working || s.Exact || !s.Since.Equal(at) {
		t.Errorf("status = %+v, want working, not exact, since %v", s, at)
	}
	if _, _, err := readSession("opencode", filepath.Join(filepath.Dir(db), "gone.db")+"#ses_x", true); !os.IsNotExist(err) {
		t.Errorf("a missing database: %v, want not-exist", err)
	}
}
