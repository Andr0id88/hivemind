package attention

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
)

// An opencode session's state is its newest message: the idle marker
// opencode writes when a turn ends, a tool call that has not ended, or
// anything else, which is a turn in progress.
func TestOpencodeSessionStatus(t *testing.T) {
	at := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	user := octest.Message{ID: "msg_1", Type: "user", Seq: 1, At: at, Text: "hei"}
	reply := func(status string) octest.Message {
		return octest.Message{ID: "msg_2", Type: "assistant", Seq: 2, At: at.Add(time.Second), Model: "m", Tokens: octest.Tokens{Input: 1},
			Parts: []octest.Part{{Ordinal: 0, Type: "tool", At: at.Add(2 * time.Second),
				Data: json.RawMessage(`{"type":"tool","id":"call_1","name":"shell","state":{"status":"` + status + `","input":{"command":"go test ./..."}}}`)}}}
	}
	idle := octest.Message{ID: "msg_3", Type: "idle", Seq: 3, At: at.Add(time.Minute), Data: json.RawMessage(`{"outcome":"succeeded"}`)}
	cases := map[string]struct {
		msgs []octest.Message
		want Status
	}{
		"turn over":     {[]octest.Message{user, reply("completed"), idle}, Status{State: Idle, Since: at.Add(time.Minute), Exact: true}},
		"tool runs":     {[]octest.Message{user, reply("running")}, Status{State: Pending, Tool: "shell", Since: at.Add(2 * time.Second)}},
		"just prompted": {[]octest.Message{user}, Status{State: Working, Since: at}},
		"tool ended":    {[]octest.Message{user, reply("completed")}, Status{State: Working, Since: at.Add(2 * time.Second)}}, // its newest part
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			db := octest.BuildDB(t, t.TempDir(), octest.Session{ID: "ses_a", Slug: "a", Directory: "/work/repo", Created: at, Updated: at, Messages: c.msgs})
			s, _, err := readSession("opencode", agent.SessionPath(db, "ses_a"), true)
			if err != nil {
				t.Fatal(err)
			}
			if s.State != c.want.State || s.Tool != c.want.Tool || !s.Since.Equal(c.want.Since) || s.Exact != c.want.Exact || s.Why == "" {
				t.Errorf("status = %+v, want %+v", s, c.want)
			}
		})
	}
}
