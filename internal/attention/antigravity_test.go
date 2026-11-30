package attention

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

// agySummaries builds agy's conversation_summaries.db with the columns
// agy 1.5.9 has and Hivemind reads, one row per conversation id -> status,
// and an empty conversations/<id>.db for each. Synthetic ids and paths.
func agySummaries(t *testing.T, modified time.Time, statuses map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "antigravity-cli")
	if err := os.MkdirAll(filepath.Join(root, "conversations"), 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "conversation_summaries.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE `conversation_summaries` (`conversation_id` text,`title` text NOT NULL DEFAULT \"\",`preview` text NOT NULL DEFAULT \"\",`step_count` integer NOT NULL DEFAULT 0,`last_modified_time` datetime NOT NULL,`workspace_uris` text NOT NULL,`status` text NOT NULL DEFAULT \"\",`not_fully_idle` numeric NOT NULL DEFAULT false,`killed` numeric NOT NULL DEFAULT false,`last_user_input_time` datetime NOT NULL,PRIMARY KEY (`conversation_id`))"); err != nil {
		t.Fatal(err)
	}
	at := modified.Format("2006-01-02 15:04:05.999999999-07:00")
	for id, status := range statuses {
		if _, err := db.Exec(`INSERT INTO conversation_summaries (conversation_id, step_count, last_modified_time, workspace_uris, status, last_user_input_time)
			VALUES (?, 8, ?, '["file:///home/u/project"]', ?, ?)`, id, at, status, at); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "conversations", id+".db"), []byte("SQLite format 3\x00"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestAntigravityStateIsTheRunStatusAgyRecords(t *testing.T) {
	modified := time.Date(2026, 11, 15, 10, 43, 24, 687073696, time.UTC)
	const idle = "1d2c3b4a-0000-4000-8000-00000000000a"
	const running = "1d2c3b4a-0000-4000-8000-00000000000b"
	const unknown = "1d2c3b4a-0000-4000-8000-00000000000c"
	const unlisted = "1d2c3b4a-0000-4000-8000-00000000000d"
	root := agySummaries(t, modified, map[string]string{
		idle:    "CASCADE_RUN_STATUS_IDLE",
		running: "CASCADE_RUN_STATUS_RUNNING",
		unknown: "CASCADE_RUN_STATUS_SOMETHING_NEW",
	})
	conv := func(id string) string { return filepath.Join(root, "conversations", id+".db") }

	s, _, err := readSession("gemini", conv(idle), true)
	if err != nil || s.State != Idle || !s.Exact || !s.Since.Equal(modified) || s.NeedsYou() != true {
		t.Errorf("idle = %+v, %v; want an exact finished turn since agy last wrote it", s, err)
	}
	s, _, err = readSession("gemini", conv(running), true)
	// agy records no permission request, and a prompt waiting for one may
	// read as running: working is not claimed as certain, and the reason
	// says why.
	if err != nil || s.State != Working || s.Exact || !s.Since.Equal(modified) ||
		!strings.Contains(s.Why, "waiting for a permission answer") || !strings.Contains(s.Why, "Gemini does not report permission prompts") {
		t.Errorf("running = %+v, %v; want working, not exact, with the permission limit named", s, err)
	}
	// A status agy may add later, and a conversation the summaries do not
	// list yet, are what an unknown agent gets: working, not exact.
	for _, id := range []string{unknown, unlisted} {
		if id == unlisted {
			os.WriteFile(conv(id), []byte("SQLite format 3\x00"), 0o600)
		}
		s, _, err = readSession("gemini", conv(id), true)
		if err != nil || s.State != Working || s.Exact {
			t.Errorf("%s = %+v, %v; want the unknown-agent fallback", id, s, err)
		}
	}
	if _, _, err := readSession("gemini", conv("gone"), true); err == nil {
		t.Error("a conversation database that does not exist was read")
	}
}

func TestAntigravityWithoutReadableSummariesFallsBack(t *testing.T) {
	root := agySummaries(t, time.Now(), map[string]string{"1d2c3b4a-0000-4000-8000-00000000000a": "CASCADE_RUN_STATUS_IDLE"})
	if err := os.WriteFile(filepath.Join(root, "conversation_summaries.db"), []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _, err := readSession("gemini", filepath.Join(root, "conversations", "1d2c3b4a-0000-4000-8000-00000000000a.db"), true)
	if err != nil || s.State != Working || s.Exact {
		t.Errorf("unreadable summaries = %+v, %v; want the unknown-agent fallback, still listed", s, err)
	}
}
