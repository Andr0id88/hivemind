package services

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/overview"
)

// ocIngest writes a synthetic opencode database holding one session in
// dir and scans it into the hub through the real adapter: the stored file
// of its prompts is the session inside the database.
func ocIngest(t *testing.T, hub *overview.Hub, dir string) string {
	t.Helper()
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	home := t.TempDir()
	db := octest.BuildDB(t, home, octest.Session{ID: "ses_a", Slug: "quick-meadow", Directory: dir, Created: at, Updated: at,
		Messages: []octest.Message{
			{ID: "msg_1", Type: "user", Seq: 1, At: at, Text: "hei"},
			{ID: "msg_2", Type: "assistant", Seq: 2, At: at, Model: "local-coder", Tokens: octest.Tokens{Input: 4966, Output: 5},
				Parts: []octest.Part{{Ordinal: 0, Type: "text", Data: json.RawMessage(`{"type":"text","text":"hallo"}`)}}},
		}})
	rep := ingest.New(hub.Store, &opencode.Adapter{Home: home}).Scan(context.Background())
	if len(rep.Agents) != 1 || rep.Agents[0].Err != "" {
		t.Fatalf("ingest: %+v", rep)
	}
	path := agent.SessionPath(db, "ses_a")
	if f := hub.Store.SessionFile("opencode", "ses_a"); f != path {
		t.Fatalf("session file = %q, want %q", f, path)
	}
	return db
}

// A handoff from an opencode session: my prompt from the store, its last
// reply from the database.
func TestTakeoverFromOpencode(t *testing.T) {
	hub, proj := agyHub(t)
	ocIngest(t, hub, proj)
	d, err := NewTakeoverService(hub).Prepare("opencode", "ses_a", "claude")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hei", "hallo"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("handoff lacks %q:\n%s", want, d.Text)
		}
	}
}

// The database holds every reply and the store only the prompts: a
// database that cannot be read is an error, not a handoff of the prompts.
func TestTakeoverFromUnreadableOpencode(t *testing.T) {
	hub, proj := agyHub(t)
	db := ocIngest(t, hub, proj)
	os.Remove(db + "-wal")
	if err := os.WriteFile(db, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewTakeoverService(hub).Prepare("opencode", "ses_a", "claude"); err == nil || !strings.Contains(err.Error(), "Could not read") {
		t.Fatalf("err = %v", err)
	}
}
