package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// fakeGitHub serves one release whose tarball holds the given binaries, and
// records whether the token was sent.
type fakeGitHub struct {
	*httptest.Server
	tag       string
	tarball   []byte
	sums      string
	gotTokens []string
}

func tarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func newFake(t *testing.T, tag string, files map[string]string) *fakeGitHub {
	f := &fakeGitHub{tag: tag, tarball: tarGz(t, files)}
	asset := AssetName(tag, runtime.GOOS, runtime.GOARCH)
	sum := sha256.Sum256(f.tarball)
	f.sums = hex.EncodeToString(sum[:]) + "  " + asset + "\n"
	mux := http.NewServeMux()
	// The list GitHub gives, not /releases/latest, which never names a
	// pre-release: an older release first, a draft newer than all, and the
	// one to take, a pre-release.
	mux.HandleFunc("/repos/o/r/releases", func(w http.ResponseWriter, r *http.Request) {
		f.gotTokens = append(f.gotTokens, r.Header.Get("Authorization"))
		fmt.Fprintf(w, `[
			{"tag_name":"v0.0.1","html_url":"https://example/old","assets":[{"id":9,"name":"x"}]},
			{"tag_name":"v99.0.0","draft":true,"html_url":"https://example/draft","assets":[{"id":9,"name":"x"}]},
			{"tag_name":%q,"prerelease":true,"html_url":"https://example/rel","assets":[
			{"id":1,"name":%q},{"id":2,"name":"checksums.txt"}]}]`, tag, asset)
	})
	mux.HandleFunc("/repos/o/r/releases/assets/1", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/octet-stream" {
			http.Error(w, "want octet-stream", 400)
			return
		}
		w.Write(f.tarball)
	})
	mux.HandleFunc("/repos/o/r/releases/assets/2", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(f.sums))
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func updater(f *fakeGitHub, dir string) *Updater {
	return &Updater{API: f.URL, Repo: "o/r", TokenSource: func() string { return "tok" }, Client: f.Client(), Dir: dir}
}

func TestUpdateReplacesInstalledBinaries(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("old hive"), 0o755)
	os.WriteFile(filepath.Join(dir, "hivemind"), []byte("old app"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"hive": "new hive", "hivemind": "new app", "hivemind-server": "new server"})

	res, err := updater(f, dir).Run(context.Background(), "v0.1.0", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.To != "v0.2.0" || len(res.Replaced) != 2 {
		t.Errorf("result %+v; want v0.2.0 with the two installed binaries replaced", res)
	}
	for name, want := range map[string]string{"hive": "new hive", "hivemind": "new app"} {
		got, _ := os.ReadFile(filepath.Join(dir, name))
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
		if st, _ := os.Stat(filepath.Join(dir, name)); st.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s lost its executable bit", name)
		}
	}
	// A binary that was not installed is not added.
	if _, err := os.Stat(filepath.Join(dir, "hivemind-server")); err == nil {
		t.Error("installed a binary that was not there before")
	}
	// Releases are public: a token at hand is kept for a rate limit only.
	if len(f.gotTokens) == 0 || f.gotTokens[0] != "" {
		t.Errorf("first request sent Authorization %q; want an anonymous request", f.gotTokens)
	}
}

func TestUpToDateDoesNothing(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("current"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"hive": "new"})
	res, err := updater(f, dir).Run(context.Background(), "v0.2.0", false)
	if err != nil || len(res.Replaced) != 0 || !res.Current {
		t.Errorf("result %+v, %v; want current and nothing replaced", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "hive")); string(got) != "current" {
		t.Errorf("hive changed to %q", got)
	}
}

func TestBadChecksumReplacesNothing(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("old"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"hive": "tampered"})
	f.sums = strings.Repeat("0", 64) + "  " + AssetName("v0.2.0", runtime.GOOS, runtime.GOARCH) + "\n"
	if _, err := updater(f, dir).Run(context.Background(), "v0.1.0", false); err == nil {
		t.Fatal("update with a wrong checksum succeeded")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "hive")); string(got) != "old" {
		t.Errorf("hive = %q after a failed update", got)
	}
}

func TestDevBuildNeedsForce(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("dev"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"hive": "new"})
	if _, err := updater(f, dir).Run(context.Background(), "dev", false); err == nil {
		t.Error("a dev build was replaced without --force")
	}
	if _, err := updater(f, dir).Run(context.Background(), "dev", true); err != nil {
		t.Errorf("forced: %v", err)
	}
}

func TestTarballPathsCannotEscape(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("old"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"../hive": "escaped", "hive": "new"})
	if _, err := updater(f, dir).Run(context.Background(), "v0.1.0", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "hive")); err == nil {
		t.Error("tarball wrote outside the install directory")
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.2.0", "v0.1.9", true},
		{"v0.10.0", "v0.9.0", true},
		{"v1.0.0", "v1.0.0", false},
		{"v1.0.0", "v1.0.0-rc.1", true},
		{"v1.0.0-rc.1", "v0.9.0", true},
		{"v0.1.0-rc.10", "v0.1.0-rc.9", true}, // numbers, not text
		{"v0.1.0-rc.9", "v0.1.0-rc.10", false},
		{"v0.1.0-rc.4", "v0.1.0-rc.3", true},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

// Releases are public: with no token at all, an update still runs and sends
// no Authorization header.
func TestUpdateWorksWithoutToken(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("old hive"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"hive": "new hive"})
	u := updater(f, dir)
	u.TokenSource = nil
	res, err := u.Run(context.Background(), "v0.1.0", false)
	if err != nil || len(res.Replaced) != 1 {
		t.Fatalf("result %+v, %v; want hive replaced without a token", res, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "hive")); string(got) != "new hive" {
		t.Errorf("hive = %q", got)
	}
	for _, h := range f.gotTokens {
		if h != "" {
			t.Errorf("sent Authorization %q without a token", h)
		}
	}
}

// Requests are anonymous. Only when GitHub answers with a rate limit (403 or
// 429) is the request repeated once, with a token if one is available; the
// token is looked up only then.
func TestTokenOnlyAfterRateLimit(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var seen []string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = append(seen, r.Header.Get("Authorization"))
				if r.Header.Get("Authorization") == "" {
					w.Header().Set("X-RateLimit-Remaining", "0")
					w.WriteHeader(status)
					return
				}
				fmt.Fprint(w, `[{"tag_name":"v1.2.3","html_url":"https://example/rel"}]`)
			}))
			defer srv.Close()
			looked := 0
			u := &Updater{API: srv.URL, Repo: "o/r", Client: srv.Client(), TokenSource: func() string { looked++; return "tok" }}
			rel, err := u.Latest(context.Background())
			if err != nil || rel.Tag != "v1.2.3" {
				t.Fatalf("Latest = %+v, %v; want v1.2.3 from the retry with a token", rel, err)
			}
			if len(seen) != 2 || seen[0] != "" || seen[1] != "Bearer tok" {
				t.Errorf("requests %q; want one anonymous, then one with the token", seen)
			}
			if looked != 1 {
				t.Errorf("token looked up %d times; want once", looked)
			}
		})
	}
}

// Without a rate limit the token is never looked up (no `gh auth token`
// on an ordinary check), and with no token available a rate limit is
// reported once, not retried.
func TestNoTokenLookupWithoutRateLimit(t *testing.T) {
	looked := 0
	source := func() string { looked++; return "" }
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "hive"), []byte("old"), 0o755)
	f := newFake(t, "v0.2.0", map[string]string{"hive": "new"})
	u := updater(f, dir)
	u.TokenSource = source
	if _, err := u.Run(context.Background(), "v0.1.0", false); err != nil {
		t.Fatal(err)
	}
	if looked != 0 {
		t.Errorf("token looked up %d times without a rate limit", looked)
	}

	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	u = &Updater{API: srv.URL, Repo: "o/r", Client: srv.Client(), TokenSource: source}
	if _, err := u.Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "GH_TOKEN") {
		t.Fatalf("error %v; want a rate-limit error suggesting GH_TOKEN", err)
	}
	if requests != 1 {
		t.Errorf("%d requests with no token available; want 1", requests)
	}
}

func TestTokenlessErrorsDoNotClaimAPrivateRepo(t *testing.T) {
	cases := map[string]struct {
		status int
		header map[string]string
		want   string
	}{
		"not found":  {http.StatusNotFound, nil, "no published release"},
		"rate limit": {http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0"}, "GH_TOKEN"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range c.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(c.status)
			}))
			defer srv.Close()
			u := &Updater{API: srv.URL, Repo: "o/r", Client: srv.Client()}
			_, err := u.Latest(context.Background())
			if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("error %v; want it to mention %q and not a private repository", err, c.want)
			}
		})
	}
}
