package models

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGoophyHealth(t *testing.T) {
	for _, tc := range []struct {
		want   string
		status int
		body   string
	}{
		{"ready", 200, `{"data":[{"id":"coder"}]}`},
		{"missing", 200, `{"data":[{"id":"other"}]}`},
		{"missing", 200, `{"data":[]}`},
		{"invalid", 200, `{"ok":true}`},
		{"invalid", 200, `{"data":[{"name":"coder"}]}`},
		{"invalid", 200, `{"data":[{"id":" "}]}`},
		{"invalid", 200, `{"data":[{"id":"coder"},null]}`},
		{"invalid", 200, `{"data":[{"id":"coder"}]}garbage`},
		{"invalid", 200, strings.Repeat(" ", 1<<20) + `{"data":[{"id":"coder"}]}`},
		{"login", 401, "private error"},
		{"denied", 403, "private error"},
		{"upstream", 502, "private error"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			var called atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called.Add(1)
				if r.Method != "GET" || r.RequestURI != "/v1/models" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
					t.Errorf("unexpected request %s %s", r.Method, r.RequestURI)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			h := opencodeHomes(t, goophyConfig(server.URL+"/v1/"))
			if got := GoophyHealth(h, ""); got != tc.want || called.Load() != 1 {
				t.Fatalf("status %q, calls %d", got, called.Load())
			}
		})
	}
}

func goophyConfig(base string) string {
	return fmt.Sprintf(`{"model":"goophy/coder","provider":{"goophy":{"options":{"baseURL":%q,"apiKey":"test-key","headers":{"Authorization":"test-only"}}}}}`, base)
}

func TestGoophyHealthRequiresASelectedModel(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		fmt.Fprint(w, `{"data":[{"id":"other"}]}`)
	}))
	defer server.Close()
	for _, model := range []string{"goophy", "goophy/"} {
		cfg := strings.Replace(goophyConfig(server.URL+"/v1"), "goophy/coder", model, 1)
		if got := GoophyHealth(opencodeHomes(t, cfg), ""); got != "config" {
			t.Errorf("default %q: %s", model, got)
		}
	}
	if calls.Load() != 0 {
		t.Error("checked a provider without a selected model")
	}
}

func TestGoophyHealthAcceptsLocalhostRegardlessOfCase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"data":[{"id":"coder"}]}`)
	}))
	defer server.Close()
	base := strings.Replace(server.URL, "127.0.0.1", "LOCALHOST", 1) + "/v1"
	cfg := goophyConfig(base)
	if got := GoophyHealth(opencodeHomes(t, cfg), ""); got != "ready" {
		t.Errorf("status %q for %s", got, base)
	}
}

func TestGoophyHealthOnlyUsesConfiguredLoopback(t *testing.T) {
	var calls atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer redirect.Close()
	for _, url := range []string{"https://provider.invalid/v1", "http://localhost.example.org:8090/v1", "http://user@" + strings.TrimPrefix(target.URL, "http://") + "/v1", target.URL + "/v1?private", target.URL + "/admin", target.URL + "/v1#fragment", ""} {
		if got := GoophyHealth(opencodeHomes(t, goophyConfig(url)), ""); got != "unconfigured" {
			t.Errorf("%s: %s", url, got)
		}
	}
	if got := GoophyHealth(opencodeHomes(t, goophyConfig(redirect.URL+"/v1")), ""); got != "upstream" {
		t.Error(got)
	}
	c := goophyConfig(target.URL + "/v1")
	if got := GoophyHealth(opencodeHomes(t, c), "other/model"); got != "" {
		t.Error(got)
	}
	if got := GoophyHealth(opencodeHomes(t, strings.Replace(c, `{"model":`, `{"disabled_providers":["goophy"],"model":`, 1)), ""); got != "disabled" {
		t.Error(got)
	}
	if calls.Load() != 0 {
		t.Fatalf("unexpected requests: %d", calls.Load())
	}
	target.Close()
	if got := GoophyHealth(opencodeHomes(t, c), "goophy/coder"); got != "offline" {
		t.Error(got)
	}
}

func TestGoophyHealthTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	if got := checkGoophy(server.URL+"/v1", "coder", 150*time.Millisecond); got != "timeout" {
		t.Error(got)
	}
}
