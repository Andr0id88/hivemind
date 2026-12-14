package live

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/sys/unix"
)

// DaemonSnapshot contains only explicitly active user roots. Loaded idle threads
// may outlive their terminal, so they cannot establish a live session. The local
// 0.166 protocol provides no client-to-thread mapping for idle TUI sessions.
type DaemonSnapshot struct {
	Available bool
	Sessions  map[string]Live
}

// CodexDaemon reads the existing local managed daemon. It never starts a server,
// resumes a thread, subscribes to a thread, or supplies session input. Missing or
// stopped daemons are absent; unreadable state/protocol failures remain errors.
func CodexDaemon(ctx context.Context, home string) (DaemonSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	p, err := codexDaemonProcess(home)
	if err != nil || p.PID == 0 {
		return DaemonSnapshot{}, err
	}
	sessions, err := codexDaemonThreads(ctx, filepath.Join(home, "app-server-control", "app-server-control.sock"), p)
	if err != nil {
		return DaemonSnapshot{Available: true}, err
	}
	after, err := codexDaemonProcess(home)
	if err != nil {
		return DaemonSnapshot{Available: true}, err
	}
	if p.PID != after.PID || !p.Start.Equal(after.Start) {
		return DaemonSnapshot{}, errors.New("the Codex daemon changed during discovery")
	}
	return DaemonSnapshot{Available: true, Sessions: sessions}, nil
}

func codexDaemonProcess(home string) (Proc, error) {
	f, err := os.Open(filepath.Join(home, "app-server-daemon", "daemon.pid"))
	if errors.Is(err, os.ErrNotExist) {
		return Proc{}, nil
	}
	if err != nil {
		return Proc{}, fmt.Errorf("read Codex daemon identity: %w", err)
	}
	defer f.Close()
	var meta struct {
		PID      int `json:"pid"`
		Identity struct {
			BootID     string `json:"bootId"`
			StartTicks uint64 `json:"startTicks"`
		} `json:"processIdentity"`
	}
	if err := json.NewDecoder(io.LimitReader(f, 16384)).Decode(&meta); err != nil || meta.PID <= 0 || meta.Identity.StartTicks == 0 || meta.Identity.BootID == "" {
		return Proc{}, errors.New("invalid Codex daemon identity")
	}
	dir := "/proc/" + strconv.Itoa(meta.PID)
	stat, err := os.ReadFile(dir + "/stat")
	if errors.Is(err, os.ErrNotExist) {
		return Proc{}, nil
	}
	if err != nil {
		return Proc{}, fmt.Errorf("read Codex daemon process: %w", err)
	}
	_, ticks, ok := parseStat(stat)
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return Proc{}, fmt.Errorf("read boot identity: %w", err)
	}
	if !ok || ticks != meta.Identity.StartTicks || strings.TrimSpace(string(boot)) != meta.Identity.BootID {
		return Proc{}, nil
	}
	args, err := os.ReadFile(dir + "/cmdline")
	if err != nil {
		return Proc{}, fmt.Errorf("read Codex daemon command: %w", err)
	}
	words := strings.Split(strings.TrimRight(string(args), "\x00"), "\x00")
	if len(words) < 2 || filepath.Base(words[0]) != "codex" || words[1] != "app-server" {
		return Proc{}, nil
	}
	managed := false
	for _, word := range words[2:] {
		if word == "--managed-daemon" {
			managed = true
		}
	}
	if !managed {
		return Proc{}, nil
	}
	return Proc{PID: meta.PID, Agent: "codex", Start: bootTime().Add(time.Duration(ticks) * time.Second / clockTicks)}, nil
}

func codexDaemonThreads(ctx context.Context, socket string, p Proc) (map[string]Live, error) {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		c, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
		if err != nil {
			return nil, err
		}
		// The control socket is a symlink. Check its actual peer, not a stale
		// file name, before trusting metadata or associating a PID.
		raw, err := c.(*net.UnixConn).SyscallConn()
		var cred *unix.Ucred
		if err == nil {
			err = raw.Control(func(fd uintptr) { cred, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) })
		}
		if err != nil || cred == nil || int(cred.Pid) != p.PID || cred.Uid != uint32(os.Getuid()) {
			c.Close()
			return nil, errors.New("the Codex daemon socket identity does not match")
		}
		return c, nil
	}}
	defer transport.CloseIdleConnections()
	c, response, err := websocket.Dial(ctx, "ws://localhost/", &websocket.DialOptions{HTTPClient: &http.Client{Transport: transport}})
	if response != nil && response.Body != nil {
		defer response.Body.Close()
	}
	if err != nil {
		return nil, fmt.Errorf("connect to Codex daemon: %w", err)
	}
	defer c.CloseNow()
	c.SetReadLimit(1 << 20)
	id := 0
	rpc := func(method string, params, result any) error {
		id++
		b, _ := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
		if err := c.Write(ctx, websocket.MessageText, b); err != nil {
			return err
		}
		for range 100 {
			_, b, err := c.Read(ctx)
			if err != nil {
				return err
			}
			var reply struct {
				ID     int             `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Code int `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(b, &reply); err != nil {
				return err
			}
			if reply.ID != id {
				continue
			}
			if reply.Error != nil {
				return fmt.Errorf("the Codex %s request failed (code %d)", method, reply.Error.Code)
			}
			if len(reply.Result) == 0 || string(reply.Result) == "null" {
				return fmt.Errorf("the Codex %s request returned no result", method)
			}
			return json.Unmarshal(reply.Result, result)
		}
		return errors.New("too many notifications during Codex discovery")
	}
	var initialized json.RawMessage
	if err := rpc("initialize", map[string]any{"clientInfo": map[string]string{"name": "hivemind_discovery", "version": "1"}}, &initialized); err != nil {
		return nil, err
	}
	if err := c.Write(ctx, websocket.MessageText, []byte(`{"method":"initialized"}`)); err != nil {
		return nil, err
	}
	out := map[string]Live{}
	cursor := ""
	seen := map[string]bool{}
	for page := 0; page < 4; page++ {
		var listed struct {
			Data []string `json:"data"`
			Next string   `json:"nextCursor"`
		}
		params := map[string]any{"limit": 64}
		if cursor != "" {
			params["cursor"] = cursor
		}
		if err := rpc("thread/loaded/list", params, &listed); err != nil {
			return nil, err
		}
		if listed.Data == nil || len(listed.Data) > 64 {
			return nil, errors.New("invalid Codex loaded-thread response")
		}
		for _, threadID := range listed.Data {
			if !sessionID.MatchString(threadID) || seen[threadID] {
				return nil, errors.New("invalid Codex loaded-thread identity")
			}
			seen[threadID] = true
			var read struct {
				Thread struct {
					ID     string `json:"id"`
					Cwd    string `json:"cwd"`
					Source string `json:"threadSource"`
					Status struct {
						Type  string   `json:"type"`
						Flags []string `json:"activeFlags"`
					} `json:"status"`
				} `json:"thread"`
			}
			if err := rpc("thread/read", map[string]any{"threadId": threadID, "includeTurns": false}, &read); err != nil {
				return nil, err
			}
			t := read.Thread
			if t.ID != threadID || t.Status.Type == "" || t.Source == "" {
				return nil, errors.New("incomplete Codex thread metadata")
			}
			if t.Source != "user" || t.Status.Type != "active" {
				continue
			}
			state := "active"
			for _, flag := range t.Status.Flags {
				if flag == "waitingOnApproval" {
					state = flag
					break
				}
				if flag == "waitingOnUserInput" {
					state = flag
				}
			}
			out["codex/"+threadID] = Live{PID: p.PID, Start: p.Start, Cwd: t.Cwd, Discovery: "codex-daemon", RuntimeState: state}
		}
		if listed.Next == "" {
			return out, nil
		}
		if listed.Next == cursor {
			return nil, errors.New("the Codex loaded-thread cursor did not advance")
		}
		cursor = listed.Next
	}
	return nil, errors.New("too many pages during Codex loaded-thread discovery")
}
