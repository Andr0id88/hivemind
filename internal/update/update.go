// Package update replaces the installed Hivemind binaries with the newest
// release: `hive update` and `hivemind update`.
//
// Releases are public, so requests are anonymous. Only when GitHub answers
// with a rate limit (403 or 429) is the request repeated once with a token,
// if one is at hand: GH_TOKEN or GITHUB_TOKEN if set, otherwise whatever
// `gh auth token` prints, looked up only then. The tarball is checked against the
// release's checksums.txt before anything on disk is touched, and only
// binaries already installed beside the one that ran are replaced: an update
// never adds a program the user did not install.
package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Repo is where releases are published.
const Repo = "Andr0id88/hivemind"

// Binaries are the programs a release carries.
var Binaries = []string{"hive", "hivemind", "hivemind-server"}

// AssetName is the tarball for one platform: hivemind-0.2.0-linux-amd64.tar.gz.
func AssetName(tag, goos, goarch string) string {
	return fmt.Sprintf("hivemind-%s-%s-%s.tar.gz", strings.TrimPrefix(tag, "v"), goos, goarch)
}

// Updater talks to GitHub. Use Default for the real one.
type Updater struct {
	API  string // https://api.github.com
	Repo string
	// TokenSource gives a token for one retry after a rate limit; nil or
	// "" means none. It is called only then.
	TokenSource func() string
	Client      *http.Client
	Dir         string // where the installed binaries are
	StableOnly  bool   // desktop updates use stable releases; CLI retains its explicit channel
	Progress    func(Progress)
	rename      func(string, string) error // injectable replacement failures in scratch-directory tests
	syncFile    func(*os.File) error       // injectable file and directory sync failures
}

type Progress struct {
	Phase           string
	Received, Total int64
}

func (u *Updater) report(phase string, received, total int64) {
	if u.Progress != nil {
		u.Progress(Progress{phase, received, total})
	}
}

// Default is the updater for the binaries next to the running executable.
func Default() (*Updater, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return nil, err
	}
	return &Updater{
		API: "https://api.github.com", Repo: Repo, TokenSource: token,
		Client: &http.Client{Timeout: 5 * time.Minute}, Dir: filepath.Dir(self),
	}, nil
}

func token() string {
	for _, k := range []string{"GH_TOKEN", "GITHUB_TOKEN"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "gh", "auth", "token").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Result is what an update did.
type Result struct {
	From, To string
	URL      string
	Current  bool     // already on the newest release
	Replaced []string // binaries replaced
}

type release struct {
	Tag        string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	URL        string `json:"html_url"`
	Assets     []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"assets"`
}

// Latest is the newest published release, a pre-release included: GitHub's
// /releases/latest never names one, so while every release is an rc it
// would find none. Drafts are not published.
func (u *Updater) Latest(ctx context.Context) (release, error) {
	var newest release
	body, err := u.get(ctx, "/repos/"+u.Repo+"/releases?per_page=50", "application/vnd.github+json")
	if err != nil {
		return newest, err
	}
	var all []release
	if err := json.Unmarshal(body, &all); err != nil {
		return newest, err
	}
	for _, r := range all {
		if !r.Draft && (!u.StableOnly || (!r.Prerelease && !strings.Contains(r.Tag, "-"))) && (newest.Tag == "" || Newer(r.Tag, newest.Tag)) {
			newest = r
		}
	}
	if newest.Tag == "" {
		return newest, errors.New("GitHub has no published release yet")
	}
	return newest, nil
}

// Run updates to the newest release. A "dev" build (one not made by the
// release job) is only replaced with force, because it may be newer than
// anything published.
func (u *Updater) Run(ctx context.Context, current string, force bool) (Result, error) {
	u.report("checking", 0, 0)
	rel, err := u.Latest(ctx)
	if err != nil {
		return Result{}, err
	}
	res := Result{From: current, To: rel.Tag, URL: rel.URL}
	if current == "dev" && !force {
		return res, fmt.Errorf("this is a development build; `update --force` replaces it with %s", rel.Tag)
	}
	if current != "dev" && !Newer(rel.Tag, current) {
		res.Current = true
		return res, nil
	}
	want := AssetName(rel.Tag, runtime.GOOS, runtime.GOARCH)
	var tarID, sumsID int64
	for _, a := range rel.Assets {
		switch a.Name {
		case want:
			tarID = a.ID
		case "checksums.txt":
			sumsID = a.ID
		}
	}
	if tarID == 0 {
		return res, fmt.Errorf("%s has no build for %s/%s", rel.Tag, runtime.GOOS, runtime.GOARCH)
	}
	if sumsID == 0 {
		return res, fmt.Errorf("%s has no checksums.txt; refusing an unverified download", rel.Tag)
	}
	sums, err := u.get(ctx, fmt.Sprintf("/repos/%s/releases/assets/%d", u.Repo, sumsID), "application/octet-stream")
	if err != nil {
		return res, err
	}
	u.report("downloading", 0, 0)
	tarball, err := u.getProgress(ctx, fmt.Sprintf("/repos/%s/releases/assets/%d", u.Repo, tarID), "application/octet-stream", true)
	if err != nil {
		return res, err
	}
	u.report("verifying", int64(len(tarball)), int64(len(tarball)))
	if err := verify(tarball, sums, want); err != nil {
		return res, err
	}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	res.Replaced, err = u.installContext(ctx, tarball)
	return res, err
}

func (u *Updater) get(ctx context.Context, path, accept string) ([]byte, error) {
	return u.getProgress(ctx, path, accept, false)
}

func (u *Updater) getProgress(ctx context.Context, path, accept string, progress bool) ([]byte, error) {
	body, status, err := u.fetch(ctx, path, accept, progress, "")
	if err != nil && (status == http.StatusForbidden || status == http.StatusTooManyRequests) && u.TokenSource != nil {
		// Rate-limited: one retry with a token, if there is one.
		if tok := u.TokenSource(); tok != "" {
			body, _, err = u.fetch(ctx, path, accept, progress, tok)
		}
	}
	if err != nil {
		return nil, err
	}
	return body, nil
}

// fetch makes one request and returns the body of a 200, or the status of
// anything else.
func (u *Updater) fetch(ctx context.Context, path, accept string, progress bool, token string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.API+path, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "hivemind-updater")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("reaching GitHub: %w; check your connection and retry", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, statusError(resp.StatusCode, resp.Header, token != "")
	}
	var reader io.Reader = resp.Body
	if progress {
		reader = &progressReader{Reader: reader, total: resp.ContentLength, report: u.report}
	}
	body, err := io.ReadAll(io.LimitReader(reader, (512<<20)+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if len(body) > 512<<20 {
		return nil, resp.StatusCode, errors.New("release download exceeds 512 MiB; nothing was replaced")
	}
	return body, resp.StatusCode, nil
}

// statusError explains a failed answer and what to do about it. The token
// itself never appears in it.
func statusError(status int, h http.Header, withToken bool) error {
	switch {
	case status == http.StatusUnauthorized && withToken:
		return errors.New("GitHub rejected the token; check GH_TOKEN or sign in again with `gh auth login`")
	case status == http.StatusUnauthorized:
		return errors.New("GitHub refused an anonymous request; wait and retry")
	case status == http.StatusTooManyRequests || status == http.StatusForbidden && h.Get("X-RateLimit-Remaining") == "0":
		if withToken {
			return errors.New("GitHub rate limit reached; wait for the limit to reset, then check again")
		}
		return errors.New("GitHub rate limit reached; wait for the limit to reset, or set GH_TOKEN (or sign in with `gh auth login`) for a higher limit")
	case status == http.StatusForbidden:
		return errors.New("GitHub denied release access; wait and retry, or check your token with `gh auth status`")
	case status == http.StatusNotFound:
		return errors.New("GitHub has no published release yet")
	}
	return fmt.Errorf("GitHub answered %d %s", status, http.StatusText(status))
}

type progressReader struct {
	io.Reader
	received, total int64
	report          func(string, int64, int64)
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.received += int64(n)
	r.report("downloading", r.received, max(r.total, 0))
	return n, err
}

func verify(data, sums []byte, name string) error {
	got := sha256.Sum256(data)
	for _, line := range strings.Split(string(sums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			if f[0] != hex.EncodeToString(got[:]) {
				return fmt.Errorf("%s does not match its checksum; nothing was replaced", name)
			}
			return nil
		}
	}
	return fmt.Errorf("checksums.txt does not list %s; nothing was replaced", name)
}

// install writes each binary that is both in the tarball and already in Dir
// to a temporary file beside it, then renames it over the old one. Linux
// keeps a running binary's old inode, so replacing the program doing the
// replacing is safe.
func (u *Updater) install(tarball []byte) ([]string, error) {
	return u.installContext(context.Background(), tarball)
}
func (u *Updater) installContext(ctx context.Context, tarball []byte) ([]string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(tarball))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	syncFile := u.syncFile
	if syncFile == nil {
		syncFile = (*os.File).Sync
	}
	tr := tar.NewReader(gz)
	installed := map[string]bool{}
	for _, b := range Binaries {
		if st, err := os.Stat(filepath.Join(u.Dir, b)); err == nil && st.Mode().IsRegular() {
			installed[b] = true
		}
	}
	type staged struct{ tmp, dst, name, backup string }
	var ready []staged
	seen := map[string]bool{}
	cleanup := func() {
		for _, s := range ready {
			os.Remove(s.tmp)
		}
	}
	defer cleanup()
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanup()
			return nil, err
		}
		// Only a bare file name we expect: nothing with a directory, so no
		// entry can land outside Dir.
		name := h.Name
		if h.Typeflag != tar.TypeReg || name != filepath.Base(name) || !installed[name] {
			continue
		}
		if seen[name] {
			return nil, fmt.Errorf("release repeats %s; nothing was replaced", name)
		}
		if h.Size <= 0 || h.Size > 512<<20 {
			return nil, fmt.Errorf("release binary %s has an invalid size; nothing was replaced", name)
		}
		seen[name] = true
		tmp, err := os.CreateTemp(u.Dir, "."+name+".update-*")
		if err != nil {
			cleanup()
			return nil, err
		}
		_, err = io.Copy(tmp, io.LimitReader(tr, 512<<20))
		if err == nil {
			err = tmp.Chmod(0o755)
		}
		if err == nil {
			err = syncFile(tmp)
		}
		err = errors.Join(err, tmp.Close())
		ready = append(ready, staged{tmp: tmp.Name(), dst: filepath.Join(u.Dir, name), name: name})
		if err != nil {
			cleanup()
			return nil, err
		}
	}
	for name := range installed {
		if !seen[name] {
			return nil, fmt.Errorf("release is missing installed binary %s; nothing was replaced", name)
		}
	}
	if len(ready) == 0 {
		return nil, errors.New("no installed Hivemind binaries found beside the running executable; nothing was replaced")
	}
	dir, err := os.Open(u.Dir)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	removeBackups := func(files []staged) {
		for _, s := range files {
			if s.backup != "" {
				os.Remove(s.backup)
			}
		}
	}
	// Persist the hard links before replacing anything, and keep them
	// until the directory entries for every new binary are durable.
	for i := range ready {
		backup, err := os.CreateTemp(u.Dir, "."+ready[i].name+".previous-*")
		if err != nil {
			removeBackups(ready)
			return nil, err
		}
		backup.Close()
		os.Remove(backup.Name())
		if err := os.Link(ready[i].dst, backup.Name()); err != nil {
			removeBackups(ready)
			return nil, err
		}
		ready[i].backup = backup.Name()
	}
	if err := syncFile(dir); err != nil {
		removeBackups(ready)
		return nil, fmt.Errorf("sync update backups: %w", err)
	}
	if err := ctx.Err(); err != nil {
		removeBackups(ready)
		return nil, err
	}
	u.report("installing", 0, 0)
	replace := u.rename
	if replace == nil {
		replace = os.Rename
	}
	var done []string
	rollback := func(cause error) ([]string, error) {
		var remaining []string
		var recovery []error
		for j := len(done) - 1; j >= 0; j-- {
			prior := ready[j]
			if err := replace(prior.backup, prior.dst); err != nil {
				remaining = append(remaining, prior.name)
				recovery = append(recovery, fmt.Errorf("restore %s manually from %s: %w", prior.name, prior.backup, err))
			}
		}
		removeBackups(ready[len(done):])
		if err := syncFile(dir); err != nil {
			recovery = append(recovery, fmt.Errorf("sync restored binaries: %w", err))
		}
		if len(recovery) > 0 {
			return remaining, fmt.Errorf("partial installation after replacing %s: %w; rollback incomplete: %w", strings.Join(done, ", "), cause, errors.Join(recovery...))
		}
		return nil, fmt.Errorf("%w; previous binaries restored", cause)
	}
	for _, s := range ready {
		if err := replace(s.tmp, s.dst); err != nil {
			return rollback(fmt.Errorf("could not replace %s: %w", s.name, err))
		}
		done = append(done, s.name)
	}
	if err := syncFile(dir); err != nil {
		return rollback(fmt.Errorf("sync updated binaries: %w", err))
	}
	removeBackups(ready)
	if err := syncFile(dir); err != nil {
		return done, fmt.Errorf("binaries installed but could not sync backup cleanup: %w", err)
	}
	return done, nil
}

// Newer reports whether version a is newer than b (vMAJOR.MINOR.PATCH, with a
// release newer than its own pre-releases).
func Newer(a, b string) bool {
	pa, preA := parse(a)
	pb, preB := parse(b)
	for i := range 3 {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	switch {
	case preA == "" && preB != "":
		return true
	case preA != "" && preB == "":
		return false
	}
	return preNewer(preA, preB)
}

// preNewer compares pre-release tags as semver does: dot by dot, numbers as
// numbers, so rc.10 is newer than rc.9.
func preNewer(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		x, errX := strconv.Atoi(as[i])
		y, errY := strconv.Atoi(bs[i])
		switch {
		case errX == nil && errY == nil:
			return x > y
		case errX == nil: // a number is older than a word
			return false
		case errY == nil:
			return true
		}
		return as[i] > bs[i]
	}
	return len(as) > len(bs)
}

func parse(v string) ([3]int, string) {
	v = strings.TrimPrefix(v, "v")
	core, pre, _ := strings.Cut(v, "-")
	var out [3]int
	for i, p := range strings.SplitN(core, ".", 3) {
		out[i], _ = strconv.Atoi(p)
	}
	return out, pre
}
