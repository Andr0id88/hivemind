package progress

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// repo makes a repo with a plan and a ledger; it returns the repo and the workspace.
func repo(t *testing.T, plan, ledger string) (string, string) {
	t.Helper()
	root := t.TempDir()
	ws := filepath.Join(root, ".superpowers", "sdd", "2026-10-02-x")
	must(t, os.MkdirAll(ws, 0o755))
	must(t, os.MkdirAll(filepath.Join(root, "docs", "plans"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "docs", "plans", "x.md"), []byte(plan), 0o644))
	if ledger != "" {
		must(t, os.WriteFile(filepath.Join(ws, "progress.md"), []byte(ledger), 0o644))
	}
	return root, ws
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

const plan4 = "# X\n\n## Global\n\n### Task 1: Read `projectId`\nbody\n### Task 2: Join\n### Task 3: VLAN line\n#### Task 9: not a task heading\n### Task 4: Hand-off\n"

func TestReadCountsTheLedgerAgainstThePlan(t *testing.T) {
	_, ws := repo(t, plan4, "# SDD ledger — plan: docs/plans/x.md\n\nTask 1: complete (abc..def, review clean)\nTask 2: complete-pending-fixes\nTask 2: fix round 1/3\n")
	p, err := Read(filepath.Join(ws, "progress.md"))
	if err != nil || p == nil {
		t.Fatalf("Read = %v, %v", p, err)
	}
	if p.Done != 1 || p.Total != 4 || p.Current != "Task 2: Join" {
		t.Errorf("plan = %+v", p)
	}
}

func TestCompleteLineForms(t *testing.T) {
	for ledger, done := range map[string]int{
		"**Task 1: complete.** Re-review clean\n":      1,
		"Tasks 1-3 complete. Next: Task 4\n":           3,
		"Tasks 2+3: complete (one commit)\n":           2,
		"- Task 4: complete — 1f2a\n":                  1,
		"Task 1: complete\nTask 1: complete (again)\n": 1,
		"Task 1: completed\n":                          0,
		"Task 1: complete-pending-fixes\n":             0,
		"Ruling: Task 1: complete is premature\n":      0,
	} {
		_, ws := repo(t, plan4, "# SDD ledger — plan: docs/plans/x.md\n"+ledger)
		if p, _ := Read(filepath.Join(ws, "progress.md")); p == nil || p.Done != done {
			t.Errorf("%q: plan = %+v, want done %d", ledger, p, done)
		}
	}
}

func TestAllDoneHasNoCurrent(t *testing.T) {
	_, ws := repo(t, plan4, "# SDD ledger — plan: docs/plans/x.md\nTasks 1-4 complete.\n")
	if p, _ := Read(filepath.Join(ws, "progress.md")); p == nil || p.Done != 4 || p.Current != "" {
		t.Errorf("all done = %+v", p)
	}
}

func TestCurrentDropsMarkdown(t *testing.T) {
	_, ws := repo(t, plan4, "# SDD ledger — plan: docs/plans/x.md\n")
	if p, _ := Read(filepath.Join(ws, "progress.md")); p == nil || p.Current != "Task 1: Read projectId" {
		t.Errorf("current = %+v", p)
	}
}

func TestNoPlan(t *testing.T) {
	cases := map[string]string{
		"no identity line":  "Task 1: complete\n",
		"plan missing":      "# SDD ledger — plan: docs/plans/gone.md\n",
		"plan not markdown": "# SDD ledger — plan: docs/plans/x.txt\n",
	}
	for name, ledger := range cases {
		_, ws := repo(t, plan4, ledger)
		if p, _ := Read(filepath.Join(ws, "progress.md")); p != nil {
			t.Errorf("%s: plan = %+v", name, p)
		}
	}
	_, ws := repo(t, "# no tasks here\n", "# SDD ledger — plan: docs/plans/x.md\n")
	if p, _ := Read(filepath.Join(ws, "progress.md")); p != nil {
		t.Errorf("a plan with no task headings = %+v", p)
	}
}

func TestAbsolutePlanPath(t *testing.T) {
	root, ws := repo(t, plan4, "")
	must(t, os.WriteFile(filepath.Join(ws, "progress.md"), []byte("# SDD ledger — plan: "+filepath.Join(root, "docs/plans/x.md")+"\n"), 0o644))
	if p, _ := Read(filepath.Join(ws, "progress.md")); p == nil || p.Total != 4 {
		t.Errorf("absolute plan path = %+v", p)
	}
}

func TestSizesAndFileKinds(t *testing.T) {
	_, ws := repo(t, plan4, "# SDD ledger — plan: docs/plans/x.md\n"+strings.Repeat("x\n", 140<<10))
	if p, _ := Read(filepath.Join(ws, "progress.md")); p != nil {
		t.Errorf("a ledger over 256 KB = %+v", p)
	}
	_, ws = repo(t, plan4+strings.Repeat("y\n", 600<<10), "# SDD ledger — plan: docs/plans/x.md\n")
	if p, _ := Read(filepath.Join(ws, "progress.md")); p != nil {
		t.Errorf("a plan over 1 MB = %+v", p)
	}
	root, ws := repo(t, plan4, "")
	must(t, os.WriteFile(filepath.Join(root, "elsewhere.md"), []byte("# SDD ledger — plan: docs/plans/x.md\n"), 0o644))
	must(t, os.Symlink(filepath.Join(root, "elsewhere.md"), filepath.Join(ws, "progress.md")))
	if p, _ := Read(filepath.Join(ws, "progress.md")); p != nil {
		t.Errorf("a progress.md that is a link = %+v", p)
	}
}

// The session runs in the main checkout; the ledger is in a worktree, and
// its relative plan path is the worktree's.
func TestFindFromTranscript(t *testing.T) {
	home := t.TempDir()
	wt := filepath.Join(home, "repo", "nova-center-projectns")
	ws := filepath.Join(wt, ".superpowers", "sdd", "2026-10-02-ns")
	must(t, os.MkdirAll(ws, 0o755))
	must(t, os.MkdirAll(filepath.Join(wt, "docs", "plans"), 0o755))
	must(t, os.WriteFile(filepath.Join(wt, "docs", "plans", "ns.md"), []byte(plan4), 0o644))
	must(t, os.WriteFile(filepath.Join(ws, "progress.md"), []byte("# SDD ledger — plan: docs/plans/ns.md\nTask 1: complete\n"), 0o644))
	old := filepath.Join(home, "repo", "old", ".superpowers", "sdd", "2026-09-01-old")
	must(t, os.MkdirAll(old, 0o755))
	must(t, os.WriteFile(filepath.Join(old, "progress.md"), []byte("# SDD ledger — plan: docs/plans/ns.md\n"), 0o644))
	must(t, os.MkdirAll(filepath.Join(home, "repo", "old", "docs", "plans"), 0o755))
	must(t, os.WriteFile(filepath.Join(home, "repo", "old", "docs", "plans", "ns.md"), []byte(plan4), 0o644))

	// The run's own ledger was written just now; the other one a day ago.
	day := time.Now().Add(-24 * time.Hour)
	must(t, os.Chtimes(filepath.Join(old, "progress.md"), day, day))

	tilde := `{"type":"assistant","message":{"content":[{"type":"tool_use","input":{"command":"W=~/repo/nova-center-projectns/.superpowers/sdd/2026-10-02-ns; cat $W/progress.md"}}]}}`
	abs := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + ws + `\n"}]}}`
	older := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + old + `"}]}}`
	relative := `{"type":"assistant","message":{"content":[{"type":"tool_use","input":{"command":"W=.superpowers/sdd/2026-10-02-ns"}}]}}`

	if p := Find([]string{older, tilde}, home); p == nil || p.Done != 1 || p.Total != 4 {
		t.Errorf("the newest mention, with ~/ = %+v", p)
	}
	if p := Find([]string{older, abs}, home); p == nil || p.Done != 1 {
		t.Errorf("the newest mention, absolute = %+v", p)
	}
	// A session that read another run's ledger after its own is still
	// running its own: the ledger written last decides, not the last named.
	if p := Find([]string{tilde, older}, home); p == nil || p.Done != 1 {
		t.Errorf("a ledger only looked at after the run's own = %+v", p)
	}
	must(t, os.Chtimes(filepath.Join(old, "progress.md"), time.Now().Add(time.Minute), time.Now().Add(time.Minute)))
	if p := Find([]string{tilde, older}, home); p == nil || p.Done != 0 {
		t.Errorf("the ledger written last = %+v", p)
	}
	must(t, os.Chtimes(filepath.Join(old, "progress.md"), day, day))
	// The newest ledger decides, even when its plan cannot be read: an
	// older ledger's plan is another run's progress.
	gone := filepath.Join(home, "repo", "gone", ".superpowers", "sdd", "2026-10-03-gone")
	must(t, os.MkdirAll(gone, 0o755))
	must(t, os.WriteFile(filepath.Join(gone, "progress.md"), []byte("# SDD ledger — plan: docs/plans/missing.md\n"), 0o644))
	soon := time.Now().Add(time.Hour)
	must(t, os.Chtimes(filepath.Join(gone, "progress.md"), soon, soon))
	goneLine := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + gone + `"}]}}`
	if p := Find([]string{tilde, goneLine}, home); p != nil {
		t.Errorf("the latest ledger's plan is gone, another one was shown: %+v", p)
	}
	// A mention whose progress.md is not a ledger is passed over.
	stray := filepath.Join(home, "repo", "stray", ".superpowers", "sdd", "x")
	must(t, os.MkdirAll(stray, 0o755))
	must(t, os.WriteFile(filepath.Join(stray, "progress.md"), []byte("notes\n"), 0o644))
	later := time.Now().Add(2 * time.Hour)
	must(t, os.Chtimes(filepath.Join(stray, "progress.md"), later, later))
	strayLine := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + stray + `"}]}}`
	if p := Find([]string{tilde, strayLine}, home); p == nil || p.Done != 1 {
		t.Errorf("a progress.md that is not a ledger hid the real one: %+v", p)
	}
	// A listing of many other workspaces after the run's own does not push
	// it out of reach.
	var many []string
	for i := 0; i < 20; i++ {
		d := filepath.Join(home, "repo", "many", ".superpowers", "sdd", "x"+string(rune('a'+i)))
		must(t, os.MkdirAll(d, 0o755))
		must(t, os.WriteFile(filepath.Join(d, "progress.md"), []byte("# SDD ledger — plan: docs/plans/ns.md\n"), 0o644))
		must(t, os.Chtimes(filepath.Join(d, "progress.md"), day, day))
		many = append(many, d)
	}
	listing := `{"type":"user","message":{"content":[{"type":"tool_result","content":"` + strings.Join(many, "\\n") + `"}]}}`
	if p := Find([]string{tilde, listing}, home); p == nil || p.Done != 1 {
		t.Errorf("the run's own ledger behind a listing of 20 = %+v", p)
	}
	if p := Find([]string{relative}, home); p != nil {
		t.Errorf("a relative mention = %+v", p)
	}
	if p := Find(nil, home); p != nil {
		t.Errorf("no mention = %+v", p)
	}
}

// Older plans head their tasks with "##", the current template with "###".
func TestTwoLevelTaskHeadings(t *testing.T) {
	_, ws := repo(t, "# X\n## Task 1: One\n## Task 2: Two\n### Task 2: Two, again\n#### Task 3: not one\n", "# SDD ledger — plan: docs/plans/x.md\nTask 1: complete\n")
	if p, _ := Read(filepath.Join(ws, "progress.md")); p == nil || p.Total != 2 || p.Done != 1 || p.Current != "Task 2: Two" {
		t.Errorf("## headings = %+v", p)
	}
}

// A session that only looked at another run's ledger is not running it: a
// ledger counts only if it was written since the session's process began.
func TestOnlyALedgerWrittenSinceTheProcessStarted(t *testing.T) {
	_, ws := repo(t, plan4, "# SDD ledger — plan: docs/plans/x.md\nTask 1: complete\n")
	day := time.Now().Add(-24 * time.Hour)
	must(t, os.Chtimes(filepath.Join(ws, "progress.md"), day, day))
	if p := FindIn([]string{ws}, "", time.Now().Add(-time.Hour)); p != nil {
		t.Errorf("a ledger last written a day before the process = %+v", p)
	}
	if p := FindIn([]string{ws}, "", day.Add(-time.Minute)); p == nil || p.Done != 1 {
		t.Errorf("a ledger written since the process started = %+v", p)
	}
}
