package models

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// GoophyHealth checks model-list access through the configured loopback
// proxy. Goophy supplies its own authentication upstream. Never read its
// login, send a prompt or return response bodies to the UI.
func GoophyHealth(h agent.Homes, model string) string {
	c, err := readOpencodeConfig(h)
	if err != nil {
		return "config"
	}
	if model == "" {
		model = c.Model
	}
	p, id, _ := strings.Cut(model, "/")
	if p != "goophy" {
		return ""
	}
	if strings.TrimSpace(id) == "" {
		return "config"
	}
	if !c.enabled(p) {
		return "disabled"
	}
	return checkGoophy(c.Provider[p].BaseURL, id, 2500*time.Millisecond)
}

func checkGoophy(base, id string, timeout time.Duration) string {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Port() == "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || strings.TrimSuffix(u.Path, "/") != "/v1" {
		return "unconfigured"
	}
	// Do not let a custom hosts file or an HTTP proxy redirect the check.
	host := strings.ToLower(u.Hostname())
	switch host {
	case "localhost":
		host = "127.0.0.1"
	case "127.0.0.1", "::1":
	default:
		return "unconfigured"
	}
	client := http.Client{
		Timeout:       timeout,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Get("http://" + net.JoinHostPort(host, u.Port()) + "/v1/models")
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return "timeout"
		}
		if errors.Is(err, syscall.ECONNREFUSED) {
			return "offline"
		}
		return "unreachable"
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized:
		return "login"
	case http.StatusForbidden:
		return "denied"
	case http.StatusOK:
	default:
		return "upstream"
	}
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout"
	}
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err != nil || len(b) > limit || json.Unmarshal(b, &list) != nil || list.Data == nil {
		return "invalid"
	}
	status := "missing"
	for _, m := range list.Data {
		if strings.TrimSpace(m.ID) == "" {
			return "invalid"
		}
		if m.ID == id {
			status = "ready"
		}
	}
	return status
}
