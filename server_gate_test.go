//go:build server

package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

const testHost = "127.0.0.1:7431"

// backend stands in for Wails' server-mode mux: like Wails, it serves its
// WebSockets and /health beside the asset middleware, so only requireProxy
// guards the asset side and nothing guards the rest.
type backend struct {
	calls []string
}

func (b *backend) handler(secret string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		b.calls = append(b.calls, r.URL.Path)
		w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/wails/events", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil) // Wails' default origin policy
		if err != nil {
			return
		}
		b.calls = append(b.calls, r.URL.Path)
		c.Write(r.Context(), websocket.MessageText, []byte(`{"name":"terminal:ready"}`))
		c.Close(websocket.StatusNormalClosure, "")
	})
	mux.Handle("/", requireProxy(secret)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.calls = append(b.calls, r.Method+" "+r.URL.Path)
		if r.Header.Get(proxyHeader) != "" {
			http.Error(w, "proxy header leaked to Wails", 500)
			return
		}
		w.Write([]byte("ok"))
	})))
	return mux
}

func newTestFront(t *testing.T) (*front, *backend) {
	t.Helper()
	b := &backend{}
	f := newFront(allowedHosts("127.0.0.1", 7431), "thekey", b.handler("s3cret"))
	f.next = &secretAdder{secret: "s3cret", next: f.next}
	return f, b
}

// secretAdder does what proxyTo does, for tests that skip the network hop.
type secretAdder struct {
	secret string
	next   http.Handler
}

func (s *secretAdder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Header.Set(proxyHeader, s.secret)
	s.next.ServeHTTP(w, r)
}

func runtimeCall(f *front, mutate func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "http://"+testHost+"/wails/runtime", strings.NewReader(`{"object":0,"method":0}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("x-wails-client-id", "abc")
	r.Header.Set("Origin", "http://"+testHost)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.session})
	if mutate != nil {
		mutate(r)
	}
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	return w
}

func TestRuntimeCallFromTheAppGoesThrough(t *testing.T) {
	f, b := newTestFront(t)
	if w := runtimeCall(f, nil); w.Code != 200 || len(b.calls) != 1 {
		t.Fatalf("status %d, calls %v: %s", w.Code, b.calls, w.Body)
	}
}

// Finding: a page on another 127.0.0.1 port is same-site, gets the cookie
// sent, and could call every binding with a no-cors text/plain POST or an
// <img> GET.
func TestCrossPortRequestsNeverReachBindings(t *testing.T) {
	cases := map[string]func(*http.Request){
		"foreign origin, no-cors text/plain": func(r *http.Request) {
			r.Header.Set("Origin", "http://127.0.0.1:29999")
			r.Header.Set("Sec-Fetch-Site", "same-site")
			r.Header.Set("Content-Type", "text/plain")
			r.Header.Del("x-wails-client-id")
		},
		"foreign origin only":   func(r *http.Request) { r.Header.Set("Origin", "http://127.0.0.1:29999") },
		"same-site fetch meta":  func(r *http.Request) { r.Header.Del("Origin"); r.Header.Set("Sec-Fetch-Site", "same-site") },
		"cross-site fetch meta": func(r *http.Request) { r.Header.Del("Origin"); r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"no runtime header":     func(r *http.Request) { r.Header.Del("x-wails-client-id") },
		"GET with query args": func(r *http.Request) {
			r.Method = "GET"
			r.URL.RawQuery = "object=0&method=0&args=%7B%7D"
			r.Header.Del("Origin")
			r.Header.Set("Sec-Fetch-Site", "same-site")
		},
		"GET with query args, no fetch metadata": func(r *http.Request) {
			r.Method = "GET"
			r.URL.RawQuery = "object=0&method=0&args=%7B%7D"
			r.Header.Del("Origin")
			r.Header.Del("Sec-Fetch-Site")
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f, b := newTestFront(t)
			w := runtimeCall(f, mutate)
			if len(b.calls) != 0 || w.Code < 400 {
				t.Fatalf("status %d, bindings reached: %v", w.Code, b.calls)
			}
		})
	}
}

func TestSameSitePageCannotLoadOrFrameTheApp(t *testing.T) {
	f, b := newTestFront(t)
	r := httptest.NewRequest("GET", "http://"+testHost+"/", nil)
	r.Header.Set("Sec-Fetch-Site", "same-site")
	r.Header.Set("Sec-Fetch-Dest", "iframe")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.session})
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || len(b.calls) != 0 {
		t.Fatalf("status %d, calls %v", w.Code, b.calls)
	}
	for k, v := range map[string]string{
		"X-Frame-Options":         "DENY",
		"Content-Security-Policy": "frame-ancestors 'none'",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
	} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestTypedAddressAndPageLoadsGoThrough(t *testing.T) {
	for _, site := range []string{"none", "same-origin", ""} {
		f, b := newTestFront(t)
		r := httptest.NewRequest("GET", "http://"+testHost+"/", nil)
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.session})
		w := httptest.NewRecorder()
		f.ServeHTTP(w, r)
		if w.Code != 200 || len(b.calls) != 1 {
			t.Fatalf("Sec-Fetch-Site %q: status %d, calls %v", site, w.Code, b.calls)
		}
	}
}

// Finding: the cookie value was the printed key itself.
func TestKeyURLSetsASessionCookieThatIsNotTheKey(t *testing.T) {
	f, _ := newTestFront(t)
	r := httptest.NewRequest("GET", "http://"+testHost+"/?key=thekey&x=1", nil)
	r.Header.Set("Sec-Fetch-Site", "none")
	w := httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/?x=1" {
		t.Fatalf("status %d location %q", w.Code, w.Header().Get("Location"))
	}
	c := w.Result().Cookies()
	if len(c) != 1 || c[0].Value != f.session || c[0].Value == "thekey" || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie %+v", c)
	}
	// The key keeps working for the whole run, as the printed URL promises.
	w = httptest.NewRecorder()
	f.ServeHTTP(w, httptest.NewRequest("GET", "http://"+testHost+"/?key=thekey", nil))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("second key use: %d", w.Code)
	}
	// The key itself is not a session.
	r = httptest.NewRequest("GET", "http://"+testHost+"/", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: "thekey"})
	w = httptest.NewRecorder()
	f.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("key as cookie: %d", w.Code)
	}
}

func TestWrongKeyAndWrongHostAreRefused(t *testing.T) {
	f, b := newTestFront(t)
	for _, tc := range []struct {
		url  string
		want int
	}{
		{"http://" + testHost + "/?key=nope", http.StatusUnauthorized},
		{"http://" + testHost + "/", http.StatusUnauthorized},
		{"http://rebind.test:7431/?key=thekey", http.StatusForbidden},
	} {
		w := httptest.NewRecorder()
		f.ServeHTTP(w, httptest.NewRequest("GET", tc.url, nil))
		if w.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.url, w.Code, tc.want)
		}
	}
	if len(b.calls) != 0 {
		t.Fatalf("backend reached: %v", b.calls)
	}
}

// Finding: --open put the long-lived key on a command line.
func TestOnceTokenWorksOnceAndExpires(t *testing.T) {
	f, _ := newTestFront(t)
	login := func(tok string) int {
		w := httptest.NewRecorder()
		f.ServeHTTP(w, httptest.NewRequest("GET", "http://"+testHost+"/?once="+tok, nil))
		return w.Code
	}
	tok := f.OnceToken()
	if tok == f.key {
		t.Fatal("once token is the key")
	}
	if c := login(tok); c != http.StatusSeeOther {
		t.Fatalf("first use: %d", c)
	}
	if c := login(tok); c != http.StatusUnauthorized {
		t.Fatalf("second use: %d", c)
	}
	now := time.Now()
	f.now = func() time.Time { return now }
	late := f.OnceToken()
	f.now = func() time.Time { return now.Add(onceTTL + time.Second) }
	if c := login(late); c != http.StatusUnauthorized {
		t.Fatalf("expired use: %d", c)
	}
}

func TestClientCannotForgeTheProxySecret(t *testing.T) {
	b := &backend{}
	srv := httptest.NewServer(b.handler("s3cret"))
	defer srv.Close()
	// Straight to Wails' listener, as a local user who found the port could.
	req, _ := http.NewRequest("GET", srv.URL+"/", nil)
	req.Header.Set(proxyHeader, "guess")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden || len(b.calls) != 0 {
		t.Fatalf("direct backend call: %d %v", resp.StatusCode, b.calls)
	}
}

// startChain runs front -> real reverse proxy -> backend over real sockets,
// the way main wires it, and returns the front's host:port.
func startChain(t *testing.T) (*front, *backend, string) {
	t.Helper()
	b := &backend{}
	back := httptest.NewServer(b.handler("s3cret"))
	t.Cleanup(back.Close)
	target, _ := url.Parse(back.URL)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	f := newFront(allowedHosts("127.0.0.1", port), "thekey", proxyTo(target, "s3cret"))
	srv := &http.Server{Handler: f}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return f, b, fmt.Sprintf("127.0.0.1:%d", port)
}

func dialEvents(addr, host, origin, cookie string) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	if cookie != "" {
		h.Set("Cookie", sessionCookie+"="+cookie)
	}
	h.Set("Host", host)
	c, resp, err := websocket.Dial(ctx, "ws://"+addr+"/wails/events", &websocket.DialOptions{
		HTTPHeader: h,
		HTTPClient: &http.Client{Transport: &hostTransport{host: host}},
	})
	if err != nil {
		if resp != nil {
			return resp.StatusCode, err
		}
		return 0, err
	}
	defer c.CloseNow()
	if _, _, err := c.Read(ctx); err != nil {
		return 101, err
	}
	return 101, nil
}

// hostTransport sets the Host header a rebinding page or a local tool would send.
type hostTransport struct{ host string }

func (h *hostTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r.Host = h.host
	return http.DefaultTransport.RoundTrip(r)
}

// Finding: /wails/events (and /wails/stream/ws, /health, /wails/custom.js)
// were served beside the gate, open to DNS rebinding and local clients.
func TestEventSocketIsGatedThroughTheProxy(t *testing.T) {
	f, b, addr := startChain(t)
	self := "http://" + addr
	for name, tc := range map[string]struct{ host, origin, cookie string }{
		"no cookie, no origin":      {addr, "", ""},
		"no cookie, own origin":     {addr, self, ""},
		"dns rebinding":             {"rebind.test:" + strings.Split(addr, ":")[1], "http://rebind.test:" + strings.Split(addr, ":")[1], f.session},
		"other loopback port page":  {addr, "http://127.0.0.1:29999", f.session},
		"cookie is the printed key": {addr, self, "thekey"},
	} {
		if code, err := dialEvents(addr, tc.host, tc.origin, tc.cookie); err == nil || code == 101 {
			t.Errorf("%s: upgrade allowed (%d)", name, code)
		}
	}
	if len(b.calls) != 0 {
		t.Fatalf("backend reached: %v", b.calls)
	}
	// The app's own page still gets its events, through the proxy.
	if code, err := dialEvents(addr, addr, self, f.session); err != nil || code != 101 {
		t.Fatalf("app's own event socket: %d %v", code, err)
	}
}

func TestHealthIsGated(t *testing.T) {
	f, _, addr := startChain(t)
	get := func(cookie string) int {
		req, _ := http.NewRequest("GET", "http://"+addr+"/health", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if c := get(""); c != http.StatusUnauthorized {
		t.Fatalf("health without session: %d", c)
	}
	if c := get(f.session); c != 200 {
		t.Fatalf("health with session: %d", c)
	}
}

func TestRuntimeCallThroughTheProxy(t *testing.T) {
	f, b, addr := startChain(t)
	req, _ := http.NewRequest("POST", "http://"+addr+"/wails/runtime", strings.NewReader("{}"))
	req.Header.Set("Origin", "http://"+addr)
	req.Header.Set("x-wails-client-id", "abc")
	req.Header.Set(proxyHeader, "client-forged")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.session})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 || len(b.calls) != 1 {
		t.Fatalf("status %d calls %v", resp.StatusCode, b.calls)
	}
}

// Finding: WAILS_SERVER_HOST/PORT silently override the loopback bind.
func TestWailsEnvOverridesAreCleared(t *testing.T) {
	t.Setenv("WAILS_SERVER_HOST", "0.0.0.0")
	t.Setenv("WAILS_SERVER_PORT", "80")
	got := clearWailsEnv()
	if len(got) != 2 {
		t.Fatalf("removed %v", got)
	}
	for _, k := range []string{"WAILS_SERVER_HOST", "WAILS_SERVER_PORT"} {
		if v, ok := os.LookupEnv(k); ok {
			t.Errorf("%s still set to %q", k, v)
		}
	}
}

func TestHostSelection(t *testing.T) {
	for i := 0; i < 50; i++ {
		h, err := loopbackHost("")
		ip := net.ParseIP(h)
		if err != nil || ip == nil || !ip.IsLoopback() || h == "127.0.0.1" {
			t.Fatalf("random host %q %v", h, err)
		}
	}
	for _, bad := range []string{"0.0.0.0", "192.168.1.2", "localhost", "::1", "example.com"} {
		if _, err := loopbackHost(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if h, err := loopbackHost("127.0.0.1"); err != nil || h != "127.0.0.1" {
		t.Fatalf("127.0.0.1: %q %v", h, err)
	}
	if hs := allowedHosts("127.4.5.6", 7431); len(hs) != 1 || !hs["127.4.5.6:7431"] {
		t.Fatalf("random host allows %v", hs)
	}
	if hs := allowedHosts("127.0.0.1", 7431); !hs["localhost:7431"] || !hs["127.0.0.1:7431"] {
		t.Fatalf("127.0.0.1 allows %v", hs)
	}
}

// Finding: the URL was printed and opened before the port was bound, so a
// squatter on the port received the browser.
func TestListenFailsBeforeAnythingIsAnnounced(t *testing.T) {
	squat, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer squat.Close()
	port := squat.Addr().(*net.TCPAddr).Port
	announced := false
	err = serve(serverConfig{host: "127.0.0.1", port: port}, func(string, *front) { announced = true })
	if err == nil || announced {
		t.Fatalf("err %v, announced %v", err, announced)
	}
}
