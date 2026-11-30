package changes

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/store"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func repo(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	runGit(t, d, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(d, "a.go"), []byte("package a\n"), 0o644)
	os.MkdirAll(filepath.Join(d, "sub"), 0o755)
	os.WriteFile(filepath.Join(d, "sub", "b.go"), []byte("package b\n"), 0o644)
	runGit(t, d, "add", ".")
	runGit(t, d, "commit", "-q", "-m", "start")
	return d
}

func TestGroupByRepository(t *testing.T) {
	r := repo(t)
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	outside := filepath.Join(t.TempDir(), "notes.md")
	os.WriteFile(outside, []byte("x"), 0o644)
	got := Group([]store.WriteRow{
		{Path: filepath.Join(r, "a.go"), Tool: "Write", At: at},
		{Path: filepath.Join(r, "sub", "b.go"), Tool: "Edit", At: at},
		{Path: filepath.Join(r, "a.go"), Tool: "Edit", At: at.Add(time.Minute)},
		{Path: outside, Tool: "Write", At: at},
		{Path: filepath.Join(r, "gone.go"), Tool: "Write", At: at},
	})
	if len(got) != 2 || got[0].Root != r || got[1].Root != "" {
		t.Fatalf("groups %+v", got)
	}
	fs := got[0].Files
	if len(fs) != 3 || fs[0].Path != "a.go" || fs[0].Writes != 2 || strings.Join(fs[0].Tools, ",") != "Edit,Write" || !fs[0].Last.Equal(at.Add(time.Minute)) {
		t.Errorf("a.go %+v", fs)
	}
	for _, f := range fs {
		if f.Path == "gone.go" && f.Exists {
			t.Error("a deleted file shown as there")
		}
	}
	if got[1].Files[0].Path != outside {
		t.Errorf("outside a repository keeps its whole path: %+v", got[1].Files)
	}
}

func TestDiffShowsWhatIsLeftOrWhatWasCommitted(t *testing.T) {
	r := repo(t)
	from := time.Now().Add(-time.Minute)
	// Uncommitted: the working tree's change.
	os.WriteFile(filepath.Join(r, "a.go"), []byte("package a\n\nfunc New() {}\n"), 0o644)
	d := Diff(r, "a.go", from, time.Now())
	if d.Kind != Working || !strings.Contains(d.Text, "+func New() {}") {
		t.Errorf("working %+v", d)
	}
	// New and never added.
	os.WriteFile(filepath.Join(r, "c.go"), []byte("package c\n"), 0o644)
	if d := Diff(r, "c.go", from, time.Now()); d.Kind != Working || !strings.Contains(d.Text, "+package c") {
		t.Errorf("untracked %+v", d)
	}
	// Committed during the session: those commits.
	runGit(t, r, "commit", "-q", "-am", "add New")
	if d := Diff(r, "a.go", from, time.Now()); d.Kind != Commits || !strings.Contains(d.Text, "add New") || !strings.Contains(d.Text, "+func New() {}") {
		t.Errorf("commits %+v", d)
	}
	// Nothing left and nothing in the session's time: said so.
	if d := Diff(r, "sub/b.go", time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)); d.Kind != None {
		t.Errorf("none %+v", d)
	}
	// Written, then deleted and never committed: said so, not "as committed".
	if d := Diff(r, "scratch.md", from, time.Now()); d.Kind != None || !strings.Contains(d.Note, "gone") {
		t.Errorf("deleted %+v", d)
	}
	// A path that leaves the repository is refused.
	if d := Diff(r, "../etc/passwd", from, time.Now()); d.Kind != None || d.Text != "" {
		t.Errorf("outside %+v", d)
	}
}

// A repository an agent wrote into can name programs in its own config:
// an fsmonitor hook, a textconv or clean filter (from .gitattributes or
// .git/info/attributes), a gpg program for signed commits. Diffing a file
// there must run none of them, and still show the change.
func TestDiffRunsNothingTheRepositoryNames(t *testing.T) {
	r := repo(t)
	marker := filepath.Join(t.TempDir(), "ran")
	prog := filepath.Join(t.TempDir(), "prog.sh")
	os.WriteFile(prog, []byte("#!/bin/sh\ntouch "+marker+"\ncat \"$@\"\n"), 0o755)
	runGit(t, r, "config", "core.fsmonitor", prog)
	runGit(t, r, "config", "diff.x.textconv", prog)
	runGit(t, r, "config", "filter.f.clean", prog)
	runGit(t, r, "config", "filter.g.clean", prog)
	runGit(t, r, "config", "log.showSignature", "true")
	runGit(t, r, "config", "gpg.program", prog)
	os.WriteFile(filepath.Join(r, ".gitattributes"), []byte("a.go diff=x filter=f\n"), 0o644)
	os.WriteFile(filepath.Join(r, ".git", "info", "attributes"), []byte("*.go filter=g\nnew.go diff=x\n"), 0o644)
	from := time.Now().Add(-time.Minute)
	ran := func(what string) {
		t.Helper()
		if _, err := os.Stat(marker); err == nil {
			t.Fatalf("%s ran a program the repository's config names", what)
		}
	}

	os.WriteFile(filepath.Join(r, "a.go"), []byte("package a\n\nfunc New() {}\n"), 0o644)
	if d := Diff(r, "a.go", from, time.Now()); d.Kind != Working || !strings.Contains(d.Text, "+func New() {}") || !strings.Contains(d.Text, "a/a.go") {
		t.Errorf("working %+v", d)
	}
	ran("a working diff")
	os.WriteFile(filepath.Join(r, "new.go"), []byte("package n\n"), 0o644)
	if d := Diff(r, "new.go", from, time.Now()); d.Kind != Working || !strings.Contains(d.Text, "+package n") || !strings.Contains(d.Text, "b/new.go") {
		t.Errorf("new %+v", d)
	}
	ran("a new file's diff")
	os.Remove(filepath.Join(r, "sub", "b.go"))
	if d := Diff(r, "sub/b.go", from, time.Now()); d.Kind != Working || !strings.Contains(d.Text, "-package b") {
		t.Errorf("deleted %+v", d)
	}
	ran("a deleted file's diff")
	// A signed commit makes log.showSignature run gpg.program.
	runGit(t, r, "add", "a.go")
	tree := gitOut(t, r, "write-tree")
	head := gitOut(t, r, "rev-parse", "HEAD")
	now := strconv.FormatInt(time.Now().Unix(), 10)
	body := "tree " + tree + "\nparent " + head + "\nauthor t <t@t> " + now + " +0000\ncommitter t <t@t> " + now + " +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n iQEz\n -----END PGP SIGNATURE-----\n\nsigned New\n"
	cmd := exec.Command("git", "-C", r, "hash-object", "-t", "commit", "-w", "--stdin")
	cmd.Stdin = strings.NewReader(body)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, r, "update-ref", "HEAD", strings.TrimSpace(string(out)))
	os.Remove(marker) // git add ran the clean filter, as it should
	if d := Diff(r, "a.go", from, time.Now()); d.Kind != Commits || !strings.Contains(d.Text, "signed New") {
		t.Errorf("commits %+v", d)
	}
	ran("the commits' diff")
}

// A file the session wrote may be a symlink out of the repository: the
// diff shows the link, never what it points at.
func TestDiffNeverFollowsALinkOut(t *testing.T) {
	r := repo(t)
	secret := filepath.Join(t.TempDir(), "secret")
	os.WriteFile(secret, []byte("TOKEN=hunter2\n"), 0o600)
	os.Symlink(secret, filepath.Join(r, "link"))
	d := Diff(r, "link", time.Now().Add(-time.Minute), time.Now())
	if strings.Contains(d.Text, "hunter2") {
		t.Fatalf("followed the link: %+v", d)
	}
	if d.Kind != Working || !strings.Contains(d.Text, "+"+secret) {
		t.Errorf("link %+v", d)
	}
	// Nor through a linked directory.
	os.Symlink(filepath.Dir(secret), filepath.Join(r, "out"))
	if d := Diff(r, "out/secret", time.Now().Add(-time.Minute), time.Now()); strings.Contains(d.Text, "hunter2") {
		t.Fatalf("followed a linked directory: %+v", d)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// A tracked file whose whole directory was removed is a deletion, not a
// link out of the repository.
func TestDiffOfAFileWhoseDirectoryIsGone(t *testing.T) {
	r := repo(t)
	os.RemoveAll(filepath.Join(r, "sub"))
	if d := Diff(r, "sub/b.go", time.Now().Add(-time.Minute), time.Now()); d.Kind != Working || !strings.Contains(d.Text, "-package b") {
		t.Errorf("deleted directory %+v", d)
	}
	if d := Diff(r, "tmpd/x", time.Now().Add(-time.Minute), time.Now()); d.Kind != None || !strings.Contains(d.Note, "gone") {
		t.Errorf("scratch directory %+v", d)
	}
}

// An empty .git directory is not a repository (git itself says so); a file
// below it belongs to whatever repository is further up, or none.
func TestAnEmptyGitDirectoryIsNotARepository(t *testing.T) {
	r := repo(t)
	inner := filepath.Join(r, "vendor", "x")
	os.MkdirAll(filepath.Join(inner, ".git"), 0o755)
	f := filepath.Join(inner, "f.go")
	os.WriteFile(f, []byte("x"), 0o644)
	got := Group([]store.WriteRow{{Path: f, Tool: "Write", At: time.Now()}})
	if len(got) != 1 || got[0].Root != r {
		t.Errorf("groups %+v; want the file under %s", got, r)
	}
}

func TestCompare(t *testing.T) {
	d, err := Compare("n.md", []byte("a\nb\n"), []byte("a\nc\n"))
	if err != nil || !strings.Contains(d, "-b") || !strings.Contains(d, "+c") || !strings.Contains(d, "a/n.md") {
		t.Fatalf("%q %v", d, err)
	}
}
