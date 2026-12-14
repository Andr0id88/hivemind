//go:build realagents

package models

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// Exercise the installed proxy against a loopback upstream with a dummy
// key and temporary HOME. No login or live model service is needed.
func TestGoophyRealModelAccess(t *testing.T) {
	bin := os.Getenv("HIVEMIND_GOOPHY_BIN")
	if bin == "" {
		t.Skip("set HIVEMIND_GOOPHY_BIN to a Goophy executable")
	}
	if !filepath.IsAbs(bin) {
		t.Fatal("HIVEMIND_GOOPHY_BIN must be an absolute path")
	}
	var failure atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture-only" {
			http.Error(w, "login", http.StatusUnauthorized)
			return
		}
		if status := failure.Load(); status != 0 {
			http.Error(w, "fixture unavailable", int(status))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"coder"}]}`)
	}))
	defer upstream.Close()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	cmd := exec.Command(bin, "serve", "--no-tui", "--host", "127.0.0.1", "--port", fmt.Sprint(port), "--api-endpoint", upstream.URL, "--api-key", "fixture-only")
	cmd.Dir = home
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "PATH=/usr/bin:/bin", "DISABLE_AUTO_UPDATE=true", "HTTP_PROXY=http://127.0.0.1:1", "HTTPS_PROXY=http://127.0.0.1:1", "NO_PROXY=localhost,127.0.0.1"}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	h := opencodeHomes(t, goophyConfig(fmt.Sprintf("http://localhost:%d/v1", port)))
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := GoophyHealth(h, "")
		if got == "ready" {
			break
		}
		if got != "offline" || time.Now().After(deadline) {
			t.Fatalf("proxy startup returned %q", got)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := GoophyHealth(h, "goophy/other"); got != "missing" {
		t.Errorf("missing model: %s", got)
	}
	for _, step := range []struct {
		code int32
		want string
	}{
		{http.StatusUnauthorized, "login"},
		{0, "ready"},
		{http.StatusServiceUnavailable, "upstream"},
		{0, "ready"},
	} {
		failure.Store(step.code)
		if got := GoophyHealth(h, "goophy/coder"); got != step.want {
			t.Errorf("after upstream status %d: got %q, want %q", step.code, got, step.want)
		}
	}
}
