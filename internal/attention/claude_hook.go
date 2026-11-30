package attention

import (
	"github.com/Andr0id88/hivemind/internal/claudehook"
	"time"
)

// A notification is evidence about this process, at a specific time. A newer
// transcript event, new process, future timestamp or old retained notification
// must never turn it into a current exact permission request.
func withClaudeHook(s Status, n claudehook.Notification, start, now time.Time) Status {
	if n.At.Before(start) || n.At.Before(s.Since) || n.At.After(now) || now.Sub(n.At) > 24*time.Hour {
		return s
	}
	switch n.Kind {
	case "permission_prompt":
		return Status{State: Permission, Since: n.At, Exact: true, Why: "Claude reported a permission request", Tool: s.Tool, Activity: s.Activity}
	case "idle_prompt":
		return Status{State: Idle, Since: n.At, Exact: true, Why: "Claude reported waiting for input"}
	default:
		return s
	}
}
