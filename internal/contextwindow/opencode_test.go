package contextwindow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

// ocConfig writes opencode.json in a fresh configuration folder.
func ocConfig(t *testing.T, body string) {
	t.Helper()
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	if body == "" {
		return
	}
	os.MkdirAll(filepath.Join(cfg, "opencode"), 0o700)
	if err := os.WriteFile(filepath.Join(cfg, "opencode", "opencode.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ocSession is a session whose latest assistant message read 5000 tokens
// (input 4000, cache reads 966, cache writes 34) from model local-coder of provider goophy,
// a minute before clock; an older call used another model.
func ocSession(t *testing.T) string {
	t.Helper()
	at := clock.Add(-time.Minute)
	db := octest.BuildDB(t, t.TempDir(), octest.Session{ID: "ses_a", Slug: "a", Directory: "/work/repo", Created: at, Updated: at,
		Messages: []octest.Message{
			{ID: "msg_1", Type: "user", Seq: 1, At: at.Add(-time.Minute), Text: "hei"},
			{ID: "msg_2", Type: "assistant", Seq: 2, At: at.Add(-time.Minute), Model: "old", Provider: "goophy", Tokens: octest.Tokens{Input: 10}},
			{ID: "msg_3", Type: "assistant", Seq: 3, At: at, Model: "local-coder", Provider: "goophy", Tokens: octest.Tokens{Input: 4000, CacheRead: 966, CacheWrite: 34, Output: 5},
				Parts: []octest.Part{{Ordinal: 0, Type: "text", Data: json.RawMessage(`{"text":"hallo"}`)}}},
			{ID: "msg_4", Type: "idle", Seq: 4, At: at, Data: json.RawMessage(`{"outcome":"succeeded"}`)},
		}})
	return agent.SessionPath(db, "ses_a")
}

func TestOpencodeContextIsTheLatestCallsInputAndTheConfiguredWindow(t *testing.T) {
	ocConfig(t, `{"provider":{"goophy":{"models":{"local-coder":{"limit":{"context":131072,"output":8192}},"old":{"limit":{"context":1}}}}}}`)
	got := Read("opencode", ocSession(t), "ses_a", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 5000 || got.Limit == nil || *got.Limit != 131072 || got.Model != "local-coder" || got.Stale ||
		!got.At.Equal(clock.Add(-time.Minute)) || got.Error != "" || got.Source == "" {
		t.Fatalf("snapshot=%+v", got)
	}
	if !Supports("opencode") {
		t.Error("Supports does not name opencode")
	}
}

// Without a window in opencode.json there is no reading: an empty
// snapshot that says why, not an error.
func TestOpencodeContextWithoutAConfiguredWindow(t *testing.T) {
	for name, body := range map[string]string{
		"no opencode.json": "",
		"no limit":         `{"provider":{"goophy":{"models":{"local-coder":{}}}}}`,
		"another model":    `{"provider":{"goophy":{"models":{"other":{"limit":{"context":5}}}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			ocConfig(t, body)
			got := Read("opencode", ocSession(t), "ses_a", clock.Add(-time.Hour), clock)
			if got.Tokens != nil || got.Limit != nil || got.Error != "" || got.Reason == "" {
				t.Errorf("snapshot=%+v", got)
			}
		})
	}
}

// A configuration that cannot be read is an error, never no reading.
func TestOpencodeContextUnreadableConfigOrSession(t *testing.T) {
	ocConfig(t, `{"provider":`)
	if got := Read("opencode", ocSession(t), "ses_a", clock.Add(-time.Hour), clock); got.Error == "" || !strings.Contains(got.Error, "opencode.json") {
		t.Errorf("malformed opencode.json: %+v", got)
	}
	ocConfig(t, `{}`)
	db := octest.BuildDB(t, t.TempDir())
	if got := Read("opencode", agent.SessionPath(db, "ses_gone"), "ses_gone", clock.Add(-time.Hour), clock); got.Error == "" {
		t.Errorf("missing session: %+v", got)
	}
}
