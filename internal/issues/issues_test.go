package issues

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestRemoteIdentity(t *testing.T) {
	for _, raw := range []string{"https://github.com/owner/repo.git", "git@github.com:owner/repo.git", "ssh://git@github.com/owner/repo.git"} {
		if got, err := Remote(raw); err != nil || got != "owner/repo" {
			t.Fatal(raw, got, err)
		}
	}
	for _, raw := range []string{"https://evil.test/owner/repo", "git@github.com:../repo", "https://github.com/owner/repo?token=x", "https://github.com/owner/repo/extra", "file:///tmp/repo", "--repo=evil", "https://github.com.evil.test/owner/repo"} {
		if _, err := Remote(raw); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}
func TestListKeepsSearchAsArgumentAndReportsLimit(t *testing.T) {
	query := `label:bug $(touch /tmp/should-not-exist)`
	calls := 0
	c := Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		calls++
		if program != "gh" || input != "" || dir != "/repo" || args[len(args)-1] != query {
			t.Fatal(program, args)
		}
		if !reflect.DeepEqual(args[:4], []string{"issue", "list", "--repo", "github.com/owner/repo"}) {
			t.Fatal(args)
		}
		rows := make([]Issue, Limit)
		for i := range rows {
			rows[i] = Issue{Number: i + 1, State: "OPEN", URL: "javascript:bad()"}
		}
		return json.Marshal(rows)
	}}
	rows, limited, err := c.List(Repository{Dir: "/repo", Name: "owner/repo"}, "open", query)
	if err != nil || !limited || rows[0].State != "open" || rows[0].URL != "https://github.com/owner/repo/issues/1" {
		t.Fatal(rows, limited, err)
	}
	if _, _, err = c.List(Repository{}, "bad", ""); err == nil || calls != 1 {
		t.Fatal("invalid filter made a request")
	}
}
func TestCreateUsesJSONStdinAndReturnsReceiptWithoutFollowup(t *testing.T) {
	title := "A `title` $(literal)"
	body := "line one\nline two with 'quotes' and $HOME"
	calls := 0
	c := Client{Run: func(dir, input, program string, args ...string) ([]byte, error) {
		calls++
		if program != "gh" || !reflect.DeepEqual(args, []string{"api", "--hostname", "github.com", "--method", "POST", "repos/owner/repo/issues", "--input", "-"}) {
			t.Fatal(program, args)
		}
		var payload map[string]string
		if err := json.Unmarshal([]byte(input), &payload); err != nil || payload["title"] != title || payload["body"] != body {
			t.Fatal(input, err)
		}
		return []byte(`{"number":12,"title":"Created","state":"open","updated_at":"2026-10-05T10:00:00Z"}`), nil
	}}
	got, err := c.Create(Repository{Name: "owner/repo"}, title, body)
	if err != nil || got.Number != 12 || got.UpdatedAt.IsZero() || got.URL != "https://github.com/owner/repo/issues/12" || calls != 1 {
		t.Fatal(got, calls, err)
	}
	if _, err = c.Create(Repository{}, " ", body); err == nil || calls != 1 {
		t.Fatal("empty title submitted")
	}
	if _, err = c.Create(Repository{}, title, strings.Repeat("x", 64001)); err == nil || calls != 1 {
		t.Fatal("oversized body submitted")
	}
	c.Run = func(string, string, string, ...string) ([]byte, error) {
		return nil, errors.New("connection interrupted")
	}
	if _, err = c.Create(Repository{Name: "owner/repo"}, title, body); err == nil || !strings.Contains(err.Error(), "refresh the board before retrying") {
		t.Fatal(err)
	}
}
func TestBoundedCapture(t *testing.T) {
	b := &bounded{limit: 4}
	b.Write([]byte("123"))
	b.Write([]byte("456789"))
	b.Write([]byte("0"))
	if b.String() != "1234" || !b.full {
		t.Fatal(b.String(), b.full)
	}
}
