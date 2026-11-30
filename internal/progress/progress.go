// Package progress says how far a plan run by subagent-driven development
// has come, from the skill's own ledger: <repo>/.superpowers/sdd/<slug>/
// progress.md names its plan on the first line and gets a "Task N:
// complete" line per finished task; the plan has a "### Task N:" heading
// per task. Nothing is estimated and nothing is written.
package progress

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Plan is how far a plan has come.
type Plan struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current,omitempty"` // the first task not done; "" when all are
}

const (
	maxLedger = 256 << 10
	maxPlan   = 1 << 20
	identity  = "# SDD ledger — plan: "
	looked    = 32 // distinct workspaces looked at per session, newest mention first
)

var (
	// An absolute or ~/ path to a workspace, not part of a longer word.
	workspace = regexp.MustCompile(`(?:^|[^\w.~/-])((?:~|/)[^\s"'\\$<>|;&()]*?/\.superpowers/sdd/[A-Za-z0-9._-]+)`)
	heading   = regexp.MustCompile(`(?m)^#{2,3} Task (\d+):[ \t]*(.*)$`) // "###" now, "##" in older plans
	// "Task 3: complete", "**Task 3: complete.**", "Tasks 1-3 complete.",
	// "Tasks 6+7: complete"; never "complete-pending-fixes".
	complete = regexp.MustCompile(`(?m)^[\s*_>-]*Tasks? (\d+)(?:\s*([-–+]|and)\s*(\d+))?:?\s+complete(?:[^\w-]|$)`)
)

// Mentions are the workspaces a line names (absolute, or under ~/), in
// the order it names them.
func Mentions(line string) []string {
	var out []string
	for _, m := range workspace.FindAllStringSubmatch(line, -1) {
		out = append(out, m[1])
	}
	return out
}

// Find is FindIn over the workspaces the transcript's lines name, with no
// bound on when the ledger was written.
func Find(lines []string, home string) *Plan {
	var dirs []string
	for _, l := range lines {
		dirs = append(dirs, Mentions(l)...)
	}
	return FindIn(dirs, home, time.Time{})
}

// FindIn is the plan of the ledger the session is running: of the
// workspaces it named (newest last), the one whose ledger was written
// last. A session also names ledgers it only looks at (another run's, a
// listing), and those are not written to as it goes: a ledger last written
// before since (the session's process started) is another run's. nil if
// none reads.
func FindIn(dirs []string, home string, since time.Time) *Plan {
	seen := map[string]bool{}
	var best string
	var bestMod time.Time
	for i := len(dirs) - 1; i >= 0 && len(seen) < looked; i-- {
		dir := dirs[i]
		if strings.HasPrefix(dir, "~/") {
			dir = filepath.Join(home, dir[2:])
		}
		dir = filepath.Clean(dir)
		if seen[dir] {
			continue
		}
		seen[dir] = true
		l := filepath.Join(dir, "progress.md")
		if fi, err := regular(l, maxLedger); err == nil && fi != nil && !fi.ModTime().Before(since) && fi.ModTime().After(bestMod) && isLedger(l) {
			best, bestMod = l, fi.ModTime()
		}
	}
	if best == "" {
		return nil
	}
	// That ledger decides, even when its plan cannot be read: another
	// ledger's plan is another run's progress.
	p, _ := Read(best)
	return p
}

type cached struct {
	ledger, plan stamp
	planPath     string
	p            *Plan
}

type stamp struct {
	size int64
	mod  time.Time
}

var (
	mu    sync.Mutex
	cache = map[string]cached{}
)

// Read is the plan a ledger names, counted against it; nil (and no error)
// when the file is not a ledger or its plan has no tasks.
func Read(ledger string) (*Plan, error) {
	ls, err := regular(ledger, maxLedger)
	if err != nil || ls == nil {
		return nil, err
	}
	mu.Lock()
	c, ok := cache[ledger]
	mu.Unlock()
	if ok && c.ledger == stampOf(ls) {
		if ps, _ := regular(c.planPath, maxPlan); ps != nil && stampOf(ps) == c.plan {
			return c.p, nil
		}
	}
	b, err := os.ReadFile(ledger)
	if err != nil {
		return nil, err
	}
	first, _, _ := strings.Cut(string(b), "\n")
	name, ok := strings.CutPrefix(strings.TrimSpace(first), identity)
	if !ok || !strings.HasSuffix(name, ".md") {
		return nil, nil
	}
	planPath := strings.TrimSpace(name)
	if !filepath.IsAbs(planPath) {
		// relative to the repo holding .superpowers/sdd/<slug>/
		planPath = filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(ledger)))), planPath)
	}
	ps, err := regular(planPath, maxPlan)
	if err != nil || ps == nil {
		return nil, nil
	}
	pb, err := os.ReadFile(planPath)
	if err != nil {
		return nil, nil
	}
	p := count(pb, b)
	mu.Lock()
	cache[ledger] = cached{stampOf(ls), stampOf(ps), planPath, p}
	mu.Unlock()
	return p, nil
}

// isLedger is whether path is a regular file whose first line names a plan.
func isLedger(path string) bool {
	fi, err := regular(path, maxLedger)
	if err != nil || fi == nil {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 4096)
	n, _ := f.Read(b)
	first, _, _ := strings.Cut(string(b[:n]), "\n")
	return strings.HasPrefix(strings.TrimSpace(first), identity)
}

// regular is the file's info when it is a regular file (not a link) of at
// most max bytes; nil otherwise.
func regular(path string, max int64) (os.FileInfo, error) {
	fi, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > max {
		return nil, nil
	}
	return fi, nil
}

func stampOf(fi os.FileInfo) stamp { return stamp{fi.Size(), fi.ModTime()} }

func count(plan, ledger []byte) *Plan {
	done := map[int]bool{}
	for _, m := range complete.FindAllSubmatch(ledger, -1) {
		a, _ := strconv.Atoi(string(m[1]))
		b := a
		if len(m[3]) > 0 {
			b, _ = strconv.Atoi(string(m[3]))
		}
		if string(m[2]) == "+" || string(m[2]) == "and" {
			done[a], done[b] = true, true
			continue
		}
		for n := a; n <= b && n-a < 100; n++ {
			done[n] = true
		}
	}
	p := &Plan{}
	seen := map[int]bool{}
	for _, m := range heading.FindAllSubmatch(plan, -1) {
		n, _ := strconv.Atoi(string(m[1]))
		if seen[n] {
			continue
		}
		seen[n] = true
		p.Total++
		if done[n] {
			p.Done++
		} else if p.Current == "" {
			p.Current = "Task " + string(m[1]) + ": " + strings.NewReplacer("`", "", "**", "").Replace(strings.TrimSpace(string(m[2])))
		}
	}
	if p.Total == 0 {
		return nil
	}
	return p
}
