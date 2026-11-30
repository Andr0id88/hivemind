// Package changes is what a session wrote, by repository, and what is left
// of it: the file-write index grouped under each file's git root, and a
// file's diff, either its uncommitted change or the commits that touched it
// while the session ran.
package changes

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/store"
)

// File is one file a session wrote.
type File struct {
	Path   string    `json:"path"` // relative to its repository; the whole path outside one
	Abs    string    `json:"abs"`
	Tools  []string  `json:"tools"`
	Writes int       `json:"writes"`
	Last   time.Time `json:"last"`
	Exists bool      `json:"exists"`
}

// Repo is the files under one git root; Root is "" for those outside any.
type Repo struct {
	Root  string `json:"root"`
	Files []File `json:"files"`
}

// isRepo is whether dir holds a repository as git would find it: a .git
// file (a worktree's or submodule's link) or a .git directory with a HEAD.
// An empty .git directory, which git ignores, is not one.
func isRepo(dir string) bool {
	st, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil {
		return false
	}
	if !st.IsDir() {
		return true
	}
	_, err = os.Lstat(filepath.Join(dir, ".git", "HEAD"))
	return err == nil
}

// root is the nearest directory above path with a .git in it, or "". It
// walks the tree without running git: a session can write hundreds of files.
func root(path string, seen map[string]string) string {
	dir := filepath.Dir(path)
	var walked []string
	for {
		if r, ok := seen[dir]; ok {
			for _, w := range walked {
				seen[w] = r
			}
			return r
		}
		walked = append(walked, dir)
		if isRepo(dir) {
			for _, w := range walked {
				seen[w] = dir
			}
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			for _, w := range walked {
				seen[w] = ""
			}
			return ""
		}
		dir = up
	}
}

// Group is a session's writes as files under their repositories, the
// repositories in the order first written and files by path; files outside
// any repository come last.
func Group(writes []store.WriteRow) []Repo {
	seen := map[string]string{}
	type acc struct {
		root string
		file File
	}
	byFile := map[string]*acc{}
	var order []string // repositories, in the order first written
	inOrder := map[string]bool{}
	for _, w := range writes {
		if w.Path == "" || !filepath.IsAbs(w.Path) {
			continue
		}
		a := byFile[w.Path]
		if a == nil {
			r := root(w.Path, seen)
			rel := w.Path
			if r != "" {
				rel, _ = filepath.Rel(r, w.Path)
			}
			_, err := os.Stat(w.Path)
			a = &acc{root: r, file: File{Path: rel, Abs: w.Path, Exists: err == nil}}
			byFile[w.Path] = a
			if !inOrder[r] {
				inOrder[r] = true
				order = append(order, r)
			}
		}
		a.file.Writes++
		if w.At.After(a.file.Last) {
			a.file.Last = w.At
		}
		if w.Tool != "" && !contains(a.file.Tools, w.Tool) {
			a.file.Tools = append(a.file.Tools, w.Tool)
		}
	}
	files := map[string][]File{}
	for _, a := range byFile {
		sort.Strings(a.file.Tools)
		files[a.root] = append(files[a.root], a.file)
	}
	var out []Repo
	for _, r := range order {
		if r != "" {
			out = append(out, Repo{Root: r, Files: files[r]})
		}
	}
	if fs, ok := files[""]; ok {
		out = append(out, Repo{Root: "", Files: fs})
	}
	for _, r := range out {
		sort.Slice(r.Files, func(a, b int) bool { return r.Files[a].Path < r.Files[b].Path })
	}
	return out
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// Kinds of diff.
const (
	Working = "working" // the change not committed yet
	Commits = "commits" // commits that touched the file while the session ran
	None    = "none"
)

// FileDiff is what is left of a session's change to a file.
type FileDiff struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated,omitempty"`
	Note      string `json:"note,omitempty"`
}

// maxDiff bounds the text sent to the window; maxFile the files compared.
const (
	maxDiff = 256 << 10
	maxFile = 8 << 20
)

// safe are the settings every git run here carries. The repository is one
// an agent wrote into, so its own config may name programs: an fsmonitor
// hook, a gpg program for signed commits, an external diff, a textconv
// driver. None of them runs. Clean filters can have any name, so git is
// never asked to read the working tree through them: Diff reads the file
// itself and compares it with HEAD's blob outside the repository.
var safe = []string{"-c", "core.quotePath=false", "-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "-c", "diff.submodule=short", "--no-pager"}

func git(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append(append([]string{}, safe...), args...)...)
	cmd.Dir = dir
	if dir == "" {
		cmd.Dir = os.TempDir()
	}
	out, err := cmd.Output()
	return string(out), err
}

// Diff is rel's change in the repository at root: uncommitted (a new or a
// deleted file counts), or else the commits that touched it between from
// and to (with a little slack on each side), or None with a note. A path
// that leaves the repository, itself or through a link, is never read.
func Diff(root, rel string, from, to time.Time) FileDiff {
	clean := filepath.Clean(rel)
	if root == "" || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return FileDiff{Kind: None}
	}
	cut := func(kind, s string) FileDiff {
		d := FileDiff{Kind: kind, Text: s}
		if len(s) > maxDiff {
			n := maxDiff
			for n > 0 && s[n]&0xC0 == 0x80 {
				n--
			}
			d.Text, d.Truncated = s[:n], true
		}
		return d
	}
	if d, ok := working(root, clean); ok {
		if d.Kind == None {
			return d
		}
		return cut(d.Kind, d.Text)
	}
	since := from.Add(-time.Minute).Unix()
	until := to.Add(30 * time.Minute).Unix()
	if out, err := git(root, "log", "--no-color", "--no-ext-diff", "--no-textconv", "-p", "--since=@"+strconv.FormatInt(since, 10), "--until=@"+strconv.FormatInt(until, 10), "--", clean); err == nil && strings.TrimSpace(out) != "" {
		return cut(Commits, out)
	}
	if _, err := os.Lstat(filepath.Join(root, clean)); err != nil {
		return FileDiff{Kind: None, Note: "The file is gone, and no commit touched it while the session ran: nothing of the change is left."}
	}
	return FileDiff{Kind: None, Note: "Nothing left to show: the file is as committed, and no commit touched it while the session ran."}
}

// side is one side of a comparison: absent, a file's bytes, or a link's
// target, which is what git keeps for a symlink.
type side struct {
	there, link bool
	data        []byte
}

// working is the uncommitted change to clean, compared by hand: HEAD's blob
// (cat-file runs no filter) against the file as it is on disk. ok is false
// when there is none, so the commits are looked at instead.
func working(root, clean string) (FileDiff, bool) {
	if !within(root, filepath.Dir(filepath.Join(root, clean))) {
		return FileDiff{Kind: None, Note: "The file is reached through a link out of the repository, so it is not read."}, true
	}
	slash := filepath.ToSlash(clean)
	var head side
	if mode, err := git(root, "ls-tree", "--format=%(objectmode)", "HEAD", "--", slash); err == nil && strings.TrimSpace(mode) != "" {
		mode = strings.TrimSpace(mode)
		if mode != "100644" && mode != "100755" && mode != "120000" {
			return FileDiff{}, false // a directory or a submodule
		}
		blob, err := git(root, "cat-file", "blob", "HEAD:"+slash)
		if err != nil {
			return FileDiff{}, false
		}
		head = side{there: true, link: mode == "120000", data: []byte(blob)}
	}
	var disk side
	full := filepath.Join(root, clean)
	if fi, err := os.Lstat(full); err == nil {
		switch {
		case fi.Mode()&os.ModeSymlink != 0:
			t, err := os.Readlink(full)
			if err != nil {
				return FileDiff{}, false
			}
			disk = side{there: true, link: true, data: []byte(t)}
		case fi.Mode().IsRegular():
			if fi.Size() > maxFile {
				return FileDiff{Kind: None, Note: "The file is too large to diff here."}, true
			}
			b, err := os.ReadFile(full)
			if err != nil {
				return FileDiff{}, false
			}
			disk = side{there: true, data: b}
		default:
			return FileDiff{}, false
		}
	}
	if !head.there {
		// New: shown when git would list it, not when it is ignored.
		out, _ := git(root, "ls-files", "--cached", "--others", "--exclude-standard", "--", slash)
		if !disk.there || strings.TrimSpace(out) == "" {
			return FileDiff{}, false
		}
	}
	if head.there == disk.there && head.link == disk.link && string(head.data) == string(disk.data) {
		return FileDiff{}, false
	}
	if len(head.data) > maxFile {
		return FileDiff{Kind: None, Note: "The file is too large to diff here."}, true
	}
	text, err := compare(slash, head, disk)
	if err != nil || strings.TrimSpace(text) == "" {
		return FileDiff{}, false
	}
	return FileDiff{Kind: Working, Text: text}, true
}

// within says dir, its links resolved, is still under root. A directory
// that is gone is judged by the nearest one above it that is there.
func within(root, dir string) bool {
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	for {
		if _, err := os.Lstat(dir); err == nil {
			break
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	return d == r || strings.HasPrefix(d, r+string(filepath.Separator))
}

// Compare is a unified diff of two versions of one file.
func Compare(name string, old, new []byte) (string, error) {
	return compare(name, side{there: true, data: old}, side{there: true, data: new})
}

// compare diffs two sides with git diff --no-index in a scratch directory
// outside any repository, so only the user's own config applies, and names
// them as the file.
func compare(name string, a, b side) (string, error) {
	tmp, err := os.MkdirTemp("", "hivemind-diff-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	put := func(n string, s side) (string, error) {
		if !s.there {
			return os.DevNull, nil
		}
		p := filepath.Join(tmp, n)
		if s.link {
			return n, os.Symlink(string(s.data), p)
		}
		return n, os.WriteFile(p, s.data, 0o600)
	}
	pa, err := put("old", a)
	if err != nil {
		return "", err
	}
	pb, err := put("new", b)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append(append([]string{}, safe...), "diff", "--no-index", "--no-color", "--no-ext-diff", "--no-textconv", "--", pa, pb)...)
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(tmp))
	out, err := cmd.Output()
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 1 {
		err = nil // --no-index exits 1 when the sides differ
	}
	if err != nil {
		return "", err
	}
	// Name the sides as the file, in the header only.
	text := string(out)
	head, body := text, ""
	if i := strings.Index(text, "\n@@"); i >= 0 {
		head, body = text[:i], text[i:]
	}
	head = strings.NewReplacer("a/old", "a/"+name, "b/new", "b/"+name, "a/new", "a/"+name, "b/old", "b/"+name).Replace(head)
	return head + body, nil
}
