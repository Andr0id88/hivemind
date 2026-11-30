package attention

import (
	"github.com/Andr0id88/hivemind/internal/claudehook"
	"reflect"
	"testing"
	"time"
)

func TestClaudeHookIsExactOnlyUntilLaterProgress(t *testing.T) {
	now := time.Now()
	start := now.Add(-time.Hour)
	pending := Status{State: Permission, Since: now.Add(-time.Minute), Exact: false, Tool: "Bash"}
	n := claudehook.Notification{Session: "s", Kind: "permission_prompt", At: now.Add(-time.Second)}
	got := withClaudeHook(pending, n, start, now)
	if !got.Exact || got.State != Permission {
		t.Fatalf("%+v", got)
	}
	for _, change := range []func(*claudehook.Notification, *Status, *time.Time){
		func(n *claudehook.Notification, s *Status, start *time.Time) { n.At = now.Add(-25 * time.Hour) },
		func(n *claudehook.Notification, s *Status, start *time.Time) { n.At = now.Add(time.Minute) },
		func(n *claudehook.Notification, s *Status, start *time.Time) { *start = now },
		func(n *claudehook.Notification, s *Status, start *time.Time) { s.State = Working; s.Since = now },
		func(n *claudehook.Notification, s *Status, start *time.Time) { n.Kind = "clear" },
	} {
		nn, ss, started := n, pending, start
		change(&nn, &ss, &started)
		if got := withClaudeHook(ss, nn, started, now); !reflect.DeepEqual(got, ss) {
			t.Fatalf("stale/clear notification changed state: %+v", got)
		}
	}
	n.Kind = "idle_prompt"
	got = withClaudeHook(pending, n, start, now)
	if !got.Exact || got.State != Idle {
		t.Fatalf("%+v", got)
	}
}
