// Package conflicts warns while two agents are editing the same file, not
// when the merge fails: it compares the changed hunks of every open task
// in one repository, in the base file's line numbers.
package conflicts

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// Ref names one side of a conflict.
type Ref struct {
	ID       string `json:"id"`
	Worktree string `json:"worktree"`
	Agent    string `json:"agent"`
	Title    string `json:"title"`
	Branch   string `json:"branch"`
}

type Conflict struct {
	A       Ref    `json:"a"`
	B       Ref    `json:"b"`
	File    string `json:"file"`
	Overlap bool   `json:"overlap"` // the same lines, not only the same file
	Lines   string `json:"lines"`   // the base file's lines both changed: "12-15, 30"
	// DifferentBases: the tasks started from different commits, so only the
	// file is compared, not its lines.
	DifferentBases bool `json:"differentBases,omitempty"`
}

func (c Conflict) Message() string {
	where := c.File
	if c.Lines != "" {
		where += ", lines " + c.Lines
	}
	if c.DifferentBases {
		where += " (from different starting points, so lines are not compared)"
	}
	return fmt.Sprintf("%s (%s) and %s (%s) both changed %s", agent.DisplayName(c.A.Agent), c.A.Title, agent.DisplayName(c.B.Agent), c.B.Title, where)
}

type span struct{ from, to int } // base lines, inclusive

// file is one changed file of a task.
type file struct {
	added bool   // new: it has no base lines
	whole bool   // deleted or binary: every base line changed
	spans []span // the base lines changed otherwise
}

type changes map[string]*file

type cached struct {
	key string
	ch  changes
}

// Finder caches each task's changes by its HEAD, status and the size and
// time of every changed file, so checking costs a few cheap git calls per
// task while nothing changes.
type Finder struct {
	store  *tasks.Store
	mu     sync.Mutex
	cache  map[string]cached
	diffs  int // diffs read, for tests
	flight sync.Mutex
}

func New(s *tasks.Store) *Finder { return &Finder{store: s, cache: map[string]cached{}} }

// git keeps names as they are: no octal quoting, no rename pairs.
func run(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	base := []string{"-C", dir, "-c", "core.quotePath=false"}
	out, err := exec.CommandContext(ctx, "git", append(base, args...)...).Output()
	return string(out), err
}

var hunk = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+\d+(?:,\d+)? @@`)

// name is a path from a ---/+++ line: "" for /dev/null, the prefix gone,
// a C-quoted name unquoted, and the tab git adds after a spaced name cut.
func name(s, prefix string) string {
	s = strings.TrimSuffix(s, "\t")
	if s == "/dev/null" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		if u, err := strconv.Unquote(s); err == nil {
			s = u
		}
	}
	return strings.TrimPrefix(s, prefix)
}

// key is what the cached changes hold for: HEAD, and every changed or
// untracked file with its size and time, so a second edit to a file that
// was already changed is seen too.
func key(wt string) (string, []string, error) {
	head, err := run(wt, "rev-parse", "HEAD")
	if err != nil {
		return "", nil, err
	}
	status, err := run(wt, "status", "--porcelain", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return "", nil, err
	}
	var b strings.Builder
	b.WriteString(head)
	var untracked []string
	for _, e := range strings.Split(status, "\x00") {
		if len(e) < 4 {
			continue
		}
		path := e[3:]
		if e[:2] == "??" {
			untracked = append(untracked, path)
		}
		fmt.Fprintf(&b, "\x00%s", e)
		if fi, err := os.Lstat(filepath.Join(wt, path)); err == nil {
			fmt.Fprintf(&b, " %d %d", fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return b.String(), untracked, nil
}

func (f *Finder) changesOf(t tasks.Task) (changes, error) {
	k, untracked, err := key(t.Worktree)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	if c, ok := f.cache[t.ID]; ok && c.key == k {
		f.mu.Unlock()
		return c.ch, nil
	}
	f.diffs++
	f.mu.Unlock()
	out, err := run(t.Worktree, "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-renames", t.BaseCommit)
	if err != nil {
		return nil, err
	}
	ch := parse(out)
	// Binary files have no ---/+++ lines; numstat names them as "-\t-".
	if num, err := run(t.Worktree, "diff", "--numstat", "-z", "--no-renames", t.BaseCommit); err == nil {
		for _, e := range strings.Split(num, "\x00") {
			if p, ok := strings.CutPrefix(e, "-\t-\t"); ok {
				ch.get(p).whole = true
			}
		}
	}
	// New files not yet added: no base lines, like an added file.
	for _, u := range untracked {
		if _, ok := ch[u]; !ok {
			ch.get(u).added = true
		}
	}
	f.mu.Lock()
	f.cache[t.ID] = cached{k, ch}
	f.mu.Unlock()
	return ch, nil
}

func (c changes) get(p string) *file {
	if c[p] == nil {
		c[p] = &file{}
	}
	return c[p]
}

// parse reads a --unified=0 diff. A file's ---/+++ lines count only in its
// header, between "diff --git" and its first hunk, so a changed line that
// starts with "+++" is never taken for a name.
func parse(out string) changes {
	ch := changes{}
	header := false
	var old, cur string
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			header, old, cur = true, "", ""
		case header && strings.HasPrefix(l, "--- "):
			old = name(l[4:], "a/")
		case header && strings.HasPrefix(l, "+++ "):
			cur = name(l[4:], "b/")
			switch {
			case old == "" && cur != "":
				ch.get(cur).added = true
			case cur == "" && old != "":
				cur = old // deleted: its name is the old one
				ch.get(cur).whole = true
			}
		case header && strings.HasPrefix(l, "@@"):
			header = false
			fallthrough
		case !header && cur != "" && hunk.MatchString(l):
			m := hunk.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			from, _ := strconv.Atoi(m[1])
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			to := from + n - 1
			if n == 0 { // a pure insertion after line from
				from = max(from, 1)
				to = from
			}
			fl := ch.get(cur)
			if !fl.added && !fl.whole {
				fl.spans = append(fl.spans, span{from, to})
			}
		}
	}
	return ch
}

// lines is where two sets of spans meet: overlapping, or touching, which
// git's merge counts as a conflict too. "" when they are apart.
func lines(a, b []span) string {
	var hits []string
	for _, x := range a {
		for _, y := range b {
			if x.from > y.to+1 || y.from > x.to+1 {
				continue
			}
			lo, hi := max(x.from, y.from), min(x.to, y.to)
			if lo > hi { // touching only
				lo, hi = hi, lo
			}
			if lo == hi {
				hits = append(hits, strconv.Itoa(lo))
			} else {
				hits = append(hits, fmt.Sprintf("%d-%d", lo, hi))
			}
		}
	}
	return strings.Join(hits, ", ")
}

// Find is every pair of open tasks in one repository that changed the same
// file, those on the same lines first. One check runs at a time; a caller
// arriving during one waits for it and reuses the per-task cache.
func (f *Finder) Find() []Conflict {
	f.flight.Lock()
	defer f.flight.Unlock()
	ts, err := f.store.List()
	if err != nil {
		return nil
	}
	type side struct {
		t  tasks.Task
		ch changes
	}
	byRepo := map[string][]side{}
	open := map[string]bool{}
	for _, t := range ts {
		if t.State != tasks.Active {
			continue
		}
		open[t.ID] = true
		ch, err := f.changesOf(t)
		if err != nil {
			continue
		}
		byRepo[t.Repo] = append(byRepo[t.Repo], side{t, ch})
	}
	f.mu.Lock()
	for id := range f.cache {
		if !open[id] {
			delete(f.cache, id)
		}
	}
	f.mu.Unlock()
	var out []Conflict
	for _, sides := range byRepo {
		for i := 0; i < len(sides); i++ {
			for j := i + 1; j < len(sides); j++ {
				a, b := sides[i], sides[j]
				for p, fa := range a.ch {
					fb, ok := b.ch[p]
					if !ok {
						continue
					}
					c := Conflict{A: ref(a.t), B: ref(b.t), File: p}
					switch {
					case a.t.BaseCommit != b.t.BaseCommit:
						// Line numbers of two different base files say nothing.
						c.DifferentBases = true
					case fa.added || fb.added || fa.whole || fb.whole:
						c.Overlap = true
					default:
						c.Lines = lines(fa.spans, fb.spans)
						c.Overlap = c.Lines != ""
					}
					out = append(out, c)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Overlap != out[j].Overlap {
			return out[i].Overlap
		}
		return out[i].File < out[j].File
	})
	return out
}

func ref(t tasks.Task) Ref {
	return Ref{ID: t.ID, Worktree: t.Worktree, Agent: t.Agent, Title: t.Title, Branch: t.Branch}
}
