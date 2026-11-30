//go:build server

package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// The server build runs two listeners. Hivemind's own front server owns the
// address the browser uses and checks every request, WebSocket upgrades and
// Wails' fixed routes included. Wails listens on a second, random loopback
// address and only answers requests that carry the front's proxy secret,
// because Wails mounts /wails/events, /wails/stream/ws, /health and
// /wails/custom.js beside its asset middleware, where no check of ours runs.

const (
	sessionCookie = "hivemind_session"
	proxyHeader   = "X-Hivemind-Proxy"
	onceTTL       = 2 * time.Minute
)

// newSecret returns 24 random bytes as hex.
func newSecret() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// randomLoopback picks an address in 127.0.0.0/8 other than 127.0.0.1, so the
// browser's cookie for it is not also sent to every other service listening
// on 127.0.0.1, and a DNS-rebinding page cannot guess where to point.
func randomLoopback() string {
	b := make([]byte, 3)
	for {
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		if ip := net.IPv4(127, b[0], b[1], b[2]); b[2] != 0 && b[2] != 255 && !ip.Equal(net.IPv4(127, 0, 0, 1)) {
			return ip.String()
		}
	}
}

// loopbackHost validates the --host flag: empty picks a random loopback
// address, anything else must be a loopback IP literal.
func loopbackHost(flagValue string) (string, error) {
	if flagValue == "" {
		return randomLoopback(), nil
	}
	ip := net.ParseIP(flagValue)
	if ip == nil || !ip.IsLoopback() || ip.To4() == nil {
		return "", fmt.Errorf("--host must be an IPv4 loopback address such as 127.0.0.1, not %q", flagValue)
	}
	return ip.String(), nil
}

// allowedHosts is the Host header set the front accepts: the bound address,
// plus localhost when it is 127.0.0.1 (for ssh port forwarding).
func allowedHosts(host string, port int) map[string]bool {
	hosts := map[string]bool{fmt.Sprintf("%s:%d", host, port): true}
	if host == "127.0.0.1" {
		hosts[fmt.Sprintf("localhost:%d", port)] = true
	}
	return hosts
}

// clearWailsEnv stops WAILS_SERVER_HOST and WAILS_SERVER_PORT from moving
// Wails' listener: Wails prefers them over the options it is given, which
// could put it on a network interface. It returns what it removed.
func clearWailsEnv() []string {
	var removed []string
	for _, k := range []string{"WAILS_SERVER_HOST", "WAILS_SERVER_PORT"} {
		if _, ok := os.LookupEnv(k); ok {
			os.Unsetenv(k)
			removed = append(removed, k)
		}
	}
	return removed
}

// requireProxy is Wails' asset middleware: only the front, which knows the
// per-run secret, may call through Wails' assets and runtime.
func requireProxy(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get(proxyHeader)), []byte(secret)) != 1 {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			r.Header.Del(proxyHeader)
			next.ServeHTTP(w, r)
		})
	}
}

// front is the only handler the browser reaches.
type front struct {
	hosts   map[string]bool
	key     string // printed at startup, valid for the whole run
	session string // cookie value; never the key itself
	next    http.Handler
	now     func() time.Time

	mu   sync.Mutex
	once map[string]time.Time // single-use login tokens and their expiry
}

func newFront(hosts map[string]bool, key string, next http.Handler) *front {
	return &front{hosts: hosts, key: key, session: newSecret(), next: next, now: time.Now, once: map[string]time.Time{}}
}

// proxyTo forwards to Wails at target, keeping the browser's Host header (Wails
// checks WebSocket Origin against it) and adding the proxy secret.
func proxyTo(target *url.URL, secret string) http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Host = pr.In.Host
			pr.Out.Header.Set(proxyHeader, secret)
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "Hivemind is not ready yet; reload in a moment", http.StatusBadGateway)
		},
	}
}

// OnceToken returns a login token that works once, within onceTTL. --open
// hands the browser this instead of the key, since a command line is
// readable by every local user.
func (f *front) OnceToken() string {
	t := newSecret()
	f.mu.Lock()
	f.once[t] = f.now().Add(onceTTL)
	f.mu.Unlock()
	return t
}

func (f *front) takeOnce(t string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	ok := false
	for k, exp := range f.once {
		if now.After(exp) {
			delete(f.once, k)
			continue
		}
		if subtle.ConstantTimeCompare([]byte(k), []byte(t)) == 1 {
			delete(f.once, k)
			ok = true
		}
	}
	return ok
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")

	// A DNS-rebinding page names its own host.
	if !f.hosts[r.Host] {
		http.Error(w, "wrong host", http.StatusForbidden)
		return
	}
	r.Header.Del(proxyHeader)

	// Login: the printed key, or a single-use token from --open. Whoever
	// holds either is the user, so where the request came from does not matter.
	q := r.URL.Query()
	if k, t := q.Get("key"), q.Get("once"); k != "" || t != "" {
		if (k != "" && same(k, f.key)) || (t != "" && f.takeOnce(t)) {
			http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: f.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			q.Del("key")
			q.Del("once")
			u := url.URL{Path: "/" + strings.TrimLeft(r.URL.Path, "/"), RawQuery: q.Encode()}
			http.Redirect(w, r, u.String(), http.StatusSeeOther)
			return
		}
		if t != "" {
			http.Error(w, "this one-time link is expired or was already used; open the URL hivemind printed at startup (if you did not use this link, stop hivemind-server)", http.StatusUnauthorized)
			return
		}
	}

	// Cookies ignore ports, so a page on another loopback port is "same
	// site" and its requests carry our cookie. Only this origin, or the user
	// typing the address, may act.
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" && s != "none" {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
		http.Error(w, "cross-origin request refused", http.StatusForbidden)
		return
	}
	// The Wails runtime always POSTs with this header. A cross-origin page
	// cannot add it without a CORS preflight, which nothing here grants, and
	// a GET with query arguments (an <img>) never reaches a binding.
	if r.URL.Path == "/wails/runtime" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if r.Header.Get("x-wails-client-id") == "" {
			http.Error(w, "missing runtime header", http.StatusForbidden)
			return
		}
	}

	if c, err := r.Cookie(sessionCookie); err != nil || !same(c.Value, f.session) {
		http.Error(w, "open the URL hivemind printed at startup", http.StatusUnauthorized)
		return
	}
	f.next.ServeHTTP(w, r)
}
