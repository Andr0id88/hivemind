package attention

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestARunningAgentWithNoConversationYetIsReady(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	start := time.Date(2026, 10, 3, 15, 9, 55, 0, time.UTC)
	const id = "48a28a9f-f1cb-4067-9dd2-848eaeb5f1d2"
	lives := map[string]live.Live{"claude/" + id: {PID: 745287, Start: start, Cwd: "/home/u/repo/novabot"}}
	items := Collect(st, lives, start.Add(time.Minute), true)
	if len(items) != 1 {
		t.Fatalf("items = %+v, want the one running agent", items)
	}
	it := items[0]
	if it.Agent != "claude" || it.Session != id || it.PID != 745287 || it.Project != "/home/u/repo/novabot" {
		t.Errorf("item = %+v", it)
	}
	if it.State != Ready || !it.Since.Equal(start) || it.NeedsYou() {
		t.Errorf("status = %+v, want ready since it started, not needing the user", it.Status)
	}
}
