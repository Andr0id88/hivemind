package services

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	editorpkg "github.com/Andr0id88/hivemind/internal/editor"
	"github.com/Andr0id88/hivemind/internal/term"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

type EditorResult struct {
	Terminal *term.Session `json:"terminal,omitempty"`
	Reused   bool          `json:"reused"`
}

// OpenFile reuses a reachable configured Nvim, or opens a terminal owned by
// Hivemind. The originating terminal contributes only its NVIM socket value.
func (s *TerminalService) OpenFile(path string, line int, dir, pane, tab string) (EditorResult, error) {
	cfg := userconfig.Load(userconfig.DefaultPath())
	if cfg.Error != "" {
		return EditorResult{}, fmt.Errorf("editor configuration: %s", cfg.Error)
	}
	p, err := editorpkg.Prepare(path, line, dir, cfg.Editor.Command)
	if err != nil {
		return EditorResult{}, err
	}
	server := cfg.Editor.Server
	if server == "" {
		server = s.editorServer(pane, tab)
	}
	if strings.HasPrefix(server, "~/") {
		home, _ := os.UserHomeDir()
		server = filepath.Join(home, server[2:])
	}
	if p.Nvim && server != "" {
		conn, dialErr := net.DialTimeout("unix", server, 300*time.Millisecond)
		if dialErr == nil {
			conn.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "nvim", p.RemoteArgs(server)...)
			cmd.Dir = p.Dir
			if output, e := cmd.CombinedOutput(); e != nil {
				return EditorResult{}, fmt.Errorf("could not open file in the running editor: %w: %s", e, strings.TrimSpace(string(output)))
			}
			return EditorResult{Reused: true}, nil
		}
	}
	t, err := s.mgr.Open(term.Spec{Title: "Edit · " + filepath.Base(p.Path), Dir: p.Dir, Argv: p.Argv})
	if err != nil {
		return EditorResult{}, fmt.Errorf("could not start editor: %w", err)
	}
	if s.recovery != nil {
		s.recovery.wake()
	}
	return EditorResult{Terminal: &t}, nil
}

func (s *TerminalService) editorServer(pane, tab string) string {
	pid := 0
	if pane != "" {
		if panes, err := s.ws.Panes(); err == nil {
			for _, p := range panes {
				if p.ID == pane {
					pid = p.PID
					break
				}
			}
		}
	} else if tab != "" {
		for _, t := range s.mgr.List() {
			if t.ID == tab {
				pid = t.PID
				break
			}
		}
	}
	if pid > 0 {
		if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ"); err == nil {
			// Only use complete entries. A concurrent exec can cut a read short.
			for entry, rest, ok := strings.Cut(string(b), "\x00"); ok; entry, rest, ok = strings.Cut(rest, "\x00") {
				if value, ok := strings.CutPrefix(entry, "NVIM="); ok {
					return value
				}
			}
		}
		// A shell can replace itself between opening the tab and this read.
		// Fall back to that tab's original socket before the app's own value.
		if pane == "" && tab != "" {
			if socket, ok := s.mgr.InheritedNvimSocket(tab); ok {
				return socket
			}
		}
	}
	return os.Getenv("NVIM")
}
