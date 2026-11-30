package live

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const activeRoot = "11111111-1111-1111-1111-111111111111"

// The real 0.166 daemon retains an idle crashed root and loaded subagents
// alongside the active root. Only its explicit active user thread is evidence
// of a running conversation; the daemon's old TTY is not a terminal mapping.
func TestCodexDaemonActiveRoots(t *testing.T) {
	ids := []string{activeRoot, "22222222-2222-2222-2222-222222222222", "33333333-3333-3333-3333-333333333333"}
	socket := daemonFixture(t, func(method string, params json.RawMessage) (any, bool) {
		switch method {
		case "thread/loaded/list":
			var p map[string]any
			json.Unmarshal(params, &p)
			if cursor, present := p["cursor"]; present && cursor == "" {
				t.Error("the real daemon rejects an empty pagination cursor")
				return nil, false
			}
			return map[string]any{"data": ids}, true
		case "thread/read":
			var p struct {
				ThreadID     string `json:"threadId"`
				IncludeTurns bool   `json:"includeTurns"`
			}
			json.Unmarshal(params, &p)
			if p.IncludeTurns {
				t.Error("discovery requested conversation contents")
			}
			state, source := "active", "user"
			if p.ThreadID == ids[1] {
				state = "idle"
			}
			if p.ThreadID == ids[2] {
				source = "subagent"
			}
			return map[string]any{"thread": map[string]any{"id": p.ThreadID, "cwd": "/project", "threadSource": source, "status": map[string]any{"type": state, "activeFlags": []string{"waitingOnApproval"}}}}, true
		}
		return nil, false
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	got, err := codexDaemonThreads(ctx, socket, Proc{PID: os.Getpid(), Start: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	l, ok := got["codex/"+activeRoot]
	if len(got) != 1 || !ok || l.PID != os.Getpid() || l.Pane != nil || l.Cwd != "/project" || l.Discovery != "codex-daemon" || l.RuntimeState != "waitingOnApproval" {
		t.Fatalf("active root without guessed terminal = %+v", got)
	}
}

func TestCodexDaemonReadFailureIsNotEmpty(t *testing.T) {
	socket := daemonFixture(t, func(string, json.RawMessage) (any, bool) { return nil, false })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if got, err := codexDaemonThreads(ctx, socket, Proc{PID: os.Getpid()}); err == nil || got != nil {
		t.Fatalf("failed RPC must be an error, got %+v, %v", got, err)
	}
}

func TestCodexDaemonAbsent(t *testing.T) {
	got, err := CodexDaemon(context.Background(), t.TempDir())
	if err != nil || got.Available || len(got.Sessions) != 0 {
		t.Fatalf("absent daemon = %+v, %v", got, err)
	}
}

func TestCodexDaemonRejectsWrongSocketProcess(t *testing.T) {
	socket := daemonFixture(t, func(string, json.RawMessage) (any, bool) {
		t.Error("wrong peer must be rejected before sending RPC")
		return nil, false
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := codexDaemonThreads(ctx, socket, Proc{PID: os.Getpid() + 1}); err == nil || !strings.Contains(err.Error(), "identity") {
		t.Fatalf("wrong peer accepted: %v", err)
	}
}

func TestCodexDaemonMalformedAndBoundedReads(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result any
	}{
		{"missing-list", map[string]any{}},
		{"invalid-id", map[string]any{"data": []string{"not-a-thread"}}},
		{"too-many", map[string]any{"data": make([]string, 65)}},
		{"duplicate", map[string]any{"data": []string{activeRoot, activeRoot}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			socket := daemonFixture(t, func(method string, _ json.RawMessage) (any, bool) {
				if method == "thread/loaded/list" {
					return tc.result, true
				}
				return map[string]any{"thread": map[string]any{"id": activeRoot, "threadSource": "user", "status": map[string]any{"type": "active"}}}, true
			})
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if got, err := codexDaemonThreads(ctx, socket, Proc{PID: os.Getpid()}); err == nil || got != nil {
				t.Fatalf("malformed response accepted: %+v %v", got, err)
			}
		})
	}
}

func TestCodexDaemonDeadline(t *testing.T) {
	release := make(chan struct{})
	socket := daemonFixture(t, func(string, json.RawMessage) (any, bool) { <-release; return nil, false })
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	if _, err := codexDaemonThreads(ctx, socket, Proc{PID: os.Getpid()}); err == nil {
		t.Fatal("unresponsive daemon appeared successful")
	}
	if time.Since(started) > time.Second {
		t.Fatal("discovery ignored its deadline")
	}
}

func TestCodexDaemonInvalidIdentityIsAnError(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "app-server-daemon"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "app-server-daemon", "daemon.pid"), []byte(`{"pid":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CodexDaemon(context.Background(), home); err == nil {
		t.Fatal("unreadable identity appeared absent")
	}
}

func daemonFixture(t *testing.T, reply func(string, json.RawMessage) (any, bool)) string {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "d.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			_, b, err := c.Read(r.Context())
			if err != nil {
				return
			}
			var req struct {
				ID     int             `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if err := json.Unmarshal(b, &req); err != nil {
				t.Error(err)
				return
			}
			if req.Method == "initialized" {
				continue
			}
			var result any
			var ok bool
			if req.Method == "initialize" {
				result, ok = map[string]any{}, true
			} else if req.Method == "thread/loaded/list" || req.Method == "thread/read" {
				result, ok = reply(req.Method, req.Params)
			} else {
				t.Errorf("discovery sent mutating/unknown method %q", req.Method)
				return
			}
			response := map[string]any{"id": req.ID, "result": result}
			if !ok {
				response = map[string]any{"id": req.ID, "error": map[string]any{"code": -32000, "message": "fixture read failed"}}
			}
			b, _ = json.Marshal(response)
			if c.Write(r.Context(), websocket.MessageText, b) != nil {
				return
			}
		}
	})}
	go srv.Serve(listener)
	t.Cleanup(func() { srv.Close(); listener.Close() })
	return socket
}
