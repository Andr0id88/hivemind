package services

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Andr0id88/hivemind/internal/update"
)

// updateFake is an UpdateService whose GitHub is a fake publishing tag.
func updateFake(t *testing.T, version, tag string) *UpdateService {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`[{"tag_name":"` + tag + `","html_url":"https://example.invalid/` + tag + `"}]`))
	}))
	t.Cleanup(srv.Close)
	return &UpdateService{version: version, updater: func() (*update.Updater, error) {
		return &update.Updater{API: srv.URL, Repo: "o/r", Client: srv.Client(), Dir: t.TempDir()}, nil
	}}
}

func TestCheckSaysWhenANewerReleaseIsOut(t *testing.T) {
	c, err := updateFake(t, "v0.2.0", "v0.3.0").Check()
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != "v0.2.0" || c.Latest != "v0.3.0" || !c.Newer || c.Dev {
		t.Errorf("check = %+v; want v0.3.0 newer than v0.2.0", c)
	}
}

func TestCheckOnTheNewestReleaseIsNotNewer(t *testing.T) {
	c, err := updateFake(t, "v0.3.0", "v0.3.0").Check()
	if err != nil {
		t.Fatal(err)
	}
	if c.Newer {
		t.Errorf("check = %+v; the newest release is not newer than itself", c)
	}
}

// Local builds keep a separate identity from release ordering. Installing a
// stable release requires the explicit replacement action.
func TestCheckFromADevelopmentBuild(t *testing.T) {
	c, err := updateFake(t, "dev", "v0.3.0").Check()
	if err != nil {
		t.Fatal(err)
	}
	if !c.Dev || c.Newer || c.Latest != "v0.3.0" {
		t.Errorf("check = %+v; want dev, not newer, latest named", c)
	}
}

// updates.check off: the daily background check asks GitHub nothing, and
// the manual Check for updates still does.
func TestBackgroundCheckHonoursUpdatesCheckSetting(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.Write([]byte(`[{"tag_name":"v0.3.0","html_url":"https://example.invalid/v0.3.0"}]`))
	}))
	t.Cleanup(srv.Close)
	enabled := false
	s := &UpdateService{version: "v0.2.0", automatic: func() bool { return enabled }, updater: func() (*update.Updater, error) {
		return &update.Updater{API: srv.URL, Repo: "o/r", Client: srv.Client(), Dir: t.TempDir()}, nil
	}}
	if st, err := s.CheckBackground(); err != nil || st.Latest != "" || requests != 0 {
		t.Fatalf("background check with updates.check off: %+v, %v, %d requests; want none", st, err, requests)
	}
	if st, err := s.Check(); err != nil || st.Latest != "v0.3.0" || requests != 1 {
		t.Fatalf("manual check: %+v, %v, %d requests; want v0.3.0 from one request", st, err, requests)
	}
	enabled = true
	s.state.CheckedAt = 0
	if _, err := s.CheckBackground(); err != nil || requests != 2 {
		t.Fatalf("background check with updates.check on: %v, %d requests; want a second request", err, requests)
	}
}
