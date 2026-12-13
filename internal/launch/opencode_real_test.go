//go:build realagents

package launch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// Exercise the interactive binary on a PTY. The run subcommand accepts
// --model, but the top-level CLI in v2.5.0 rejects it.
func TestOpencodeRealInteractiveModel(t *testing.T) {
	if os.Getenv("HIVEMIND_REAL_OPENCODE") != "1" {
		t.Skip("requires installed opencode")
	}
	bin := os.Getenv("HIVEMIND_OPENCODE_BIN")
	if !filepath.IsAbs(bin) {
		t.Fatal("set HIVEMIND_OPENCODE_BIN to an absolute executable path")
	}
	home, err := os.MkdirTemp("", "oc-tui-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	config := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(config, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, filepath.Join(home, "bin", "opencode")); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 10)
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.IsAbs() || r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Model    string
			Messages []struct{ Role string }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid", 400)
			return
		}
		for _, m := range req.Messages {
			if m.Role == "user" {
				select {
				case got <- req.Model:
				default:
				}
				break
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"t\",\"object\":\"chat.completion.chunk\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"hello\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer fake.Close()
	conf := []byte(fmt.Sprintf(`{"model":"fake/default","enabled_providers":["fake"],"provider":{"fake":{"npm":"@ai-sdk/openai-compatible","name":"Fake","options":{"baseURL":%q},"models":{"default":{"name":"Default"},"chosen":{"name":"Chosen"}}}},"autoupdate":false,"share":"disabled"}`, fake.URL+"/v1"))
	path := filepath.Join(config, "opencode.json")
	if err := os.WriteFile(path, conf, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", filepath.Join(home, "bin")+":/usr/bin:/bin")
	spec, err := WithTerm(Request{Kind: "opencode", Dir: home, Model: "fake/chosen", Prompt: "hello", OpencodeSessionID: NewOpencodeSessionID()}, "/bin/sh", home, "xterm-256color")
	if err != nil {
		t.Fatal(err)
	}
	// Use the launcher's exact command without sourcing the host login profile.
	cmd := exec.Command(spec.Argv[0], "-c", spec.Argv[2])
	cmd.Dir = spec.Dir
	cmd.Env = []string{"HOME=" + home, "PATH=" + home + "/bin:/usr/bin:/bin", "TMPDIR=" + home, "LANG=C.UTF-8", "OPENCODE_DISABLE_MODELS_FETCH=1", "OPENCODE_DISABLE_AUTOUPDATE=1", "HTTP_PROXY=" + fake.URL, "HTTPS_PROXY=" + fake.URL, "NO_PROXY=localhost,127.0.0.1"}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 120, Rows: 40})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan string, 1)
	go func() { var out bytes.Buffer; io.Copy(&out, io.LimitReader(f, 1<<20)); done <- out.String() }()
	defer func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); f.Close(); cmd.Wait() }()
	select {
	case model := <-got:
		if model != "chosen" {
			t.Fatalf("got %q, want chosen", model)
		}
	case out := <-done:
		t.Fatalf("OpenCode stopped before answering: %s", strings.TrimSpace(out[max(0, len(out)-380):]))
	case <-time.After(20 * time.Second):
		t.Fatal("OpenCode did not send the first prompt")
	}
	if b, err := os.ReadFile(path); err != nil || !bytes.Equal(b, conf) {
		t.Fatal("saved model changed")
	}
}
