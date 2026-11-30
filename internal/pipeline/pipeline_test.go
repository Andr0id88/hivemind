package pipeline

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/handoff"
	"github.com/Andr0id88/hivemind/internal/hive"
)

// engine wires a pipeline engine to fake agents that echo what they were
// asked, so a test can see one step's output arrive in the next step's
// prompt. No real agent runs.
func engine(t *testing.T) (*Engine, string) {
	t.Helper()
	bin := t.TempDir()
	// Each fake prints a marker and the first line of its prompt's last
	// paragraph, which is where each step puts what it hands over.
	echo := func(name string) string {
		return `#!/bin/sh
prompt=""
for a in "$@"; do
  case "$a" in --prompt=*) prompt="${a#--prompt=}"; break;; esac
  prompt="$a"
done
printf '%s\n' "$prompt" > "` + bin + `/` + name + `.last"
echo "` + strings.ToUpper(name) + ` SAYS: $(printf '%s' "$prompt" | head -c 60 | tr '\n' ' ')"
`
	}
	for _, n := range []string{"claude", "codex", "copilot"} {
		body := echo(n)
		if n == "claude" { // claude answers in JSON
			body = strings.Replace(body, `echo "`+strings.ToUpper(n)+` SAYS: $(printf '%s' "$prompt" | head -c 60 | tr '\n' ' ')"`,
				`printf '{"result":"CLAUDE SAYS: %s"}\n' "$(printf '%s' "$prompt" | head -c 60 | tr '\n"' '  ')"`, 1)
		}
		os.WriteFile(filepath.Join(bin, n), []byte(body), 0o755)
	}
	r := &hive.Runner{Store: t.TempDir(), Bin: map[string]string{
		"claude": filepath.Join(bin, "claude"), "codex": filepath.Join(bin, "codex"), "copilot": filepath.Join(bin, "copilot")}}
	return &Engine{Runner: r, Root: t.TempDir()}, bin
}

func waitFor(t *testing.T, e *Engine, id string, cond func(Pipeline) bool) Pipeline {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if p, ok := e.Get(id); ok && cond(p) {
			return p
		}
		time.Sleep(30 * time.Millisecond)
	}
	p, _ := e.Get(id)
	t.Fatalf("timed out; pipeline = %+v", p)
	return Pipeline{}
}

func finished(p Pipeline) bool { return p.Status == Done || p.Status == Failed }

func TestSecondOpinion(t *testing.T) {
	e, bin := engine(t)
	p, err := e.Start(Request{Kind: SecondOpinion, Dir: t.TempDir(), Goal: "is the retry loop safe?",
		Agents: map[string]string{"answer": "claude", "review": "codex"}})
	if err != nil {
		t.Fatal(err)
	}
	p = waitFor(t, e, p.ID, finished)
	if p.Status != Done || len(p.Steps) != 2 {
		t.Fatalf("pipeline = %+v", p)
	}
	// The reviewer saw the question and the first agent's answer.
	got, _ := os.ReadFile(filepath.Join(bin, "codex.last"))
	if !strings.Contains(string(got), "is the retry loop safe?") || !strings.Contains(string(got), "CLAUDE SAYS") {
		t.Errorf("review prompt lacks the question or the answer:\n%s", got)
	}
	for _, s := range p.Steps {
		b, err := os.ReadFile(s.Handoff)
		if err != nil || !strings.Contains(string(b), "## Output") {
			t.Errorf("step %s handoff %s: %v\n%s", s.Name, s.Handoff, err, b)
		}
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q")
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n"), 0o644)
	run("add", ".")
	run("commit", "-qm", "init")
	return dir
}

func TestReviewDiff(t *testing.T) {
	e, bin := engine(t)
	dir := gitRepo(t)
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nfunc Retry() {}\n"), 0o644)
	p, _ := e.Start(Request{Kind: ReviewDiff, Dir: dir, Agents: map[string]string{"review": "copilot"}})
	p = waitFor(t, e, p.ID, finished)
	if p.Status != Done {
		t.Fatalf("pipeline = %+v", p)
	}
	got, _ := os.ReadFile(filepath.Join(bin, "copilot.last"))
	if !strings.Contains(string(got), "+func Retry() {}") {
		t.Errorf("reviewer did not get the diff:\n%s", got)
	}
}

func TestReviewDiffWithNothingToReview(t *testing.T) {
	e, _ := engine(t)
	p, _ := e.Start(Request{Kind: ReviewDiff, Dir: gitRepo(t), Agents: map[string]string{"review": "codex"}})
	p = waitFor(t, e, p.ID, finished)
	if p.Status != Failed || !strings.Contains(p.Note, "no changes") {
		t.Errorf("pipeline = %+v; want a failure saying there is nothing to review", p)
	}
}

func TestPlanImplementVerifyWaitsForTheHuman(t *testing.T) {
	e, bin := engine(t)
	dir := gitRepo(t)
	p, _ := e.Start(Request{Kind: PlanImplementVerify, Dir: dir, Goal: "add a Retry func",
		Agents: map[string]string{"plan": "claude", "implement": "codex", "verify": "copilot"}})
	p = waitFor(t, e, p.ID, func(p Pipeline) bool { return p.Status == Waiting || finished(p) })
	if p.Status != Waiting || p.Steps[1].Status != Waiting {
		t.Fatalf("pipeline = %+v; the implement step must wait, never run headless", p)
	}
	if _, err := os.Stat(filepath.Join(bin, "codex.last")); err == nil {
		t.Fatal("the implementer was run headless")
	}
	h := e.Handover(p.ID)
	if h.Agent != "codex" || !strings.Contains(h.Prompt, p.Steps[0].Handoff) || h.Dir != dir {
		t.Errorf("handover = %+v; want codex, in the repo, pointed at the plan", h)
	}
	// The human implements, then says so.
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\nfunc Retry() {}\n"), 0o644)
	if err := e.Continue(p.ID); err != nil {
		t.Fatal(err)
	}
	p = waitFor(t, e, p.ID, finished)
	if p.Status != Done {
		t.Fatalf("pipeline = %+v", p)
	}
	got, _ := os.ReadFile(filepath.Join(bin, "copilot.last"))
	if !strings.Contains(string(got), "CLAUDE SAYS") || !strings.Contains(string(got), "+func Retry() {}") {
		t.Errorf("verifier lacks the plan or the diff:\n%s", got)
	}
}

func TestPersistedAcrossRestart(t *testing.T) {
	e, _ := engine(t)
	p, _ := e.Start(Request{Kind: SecondOpinion, Dir: t.TempDir(), Goal: "q", Agents: map[string]string{"answer": "copilot", "review": "codex"}})
	waitFor(t, e, p.ID, finished)
	again := &Engine{Runner: e.Runner, Root: e.Root}
	if got, ok := again.Get(p.ID); !ok || got.Status != Done || got.Goal != "q" {
		t.Errorf("reloaded = %+v, %v", got, ok)
	}
}

func TestValidation(t *testing.T) {
	e, _ := engine(t)
	for _, r := range []Request{
		{Kind: "nope", Dir: t.TempDir(), Goal: "x"},
		{Kind: SecondOpinion, Dir: t.TempDir(), Goal: "", Agents: map[string]string{"answer": "claude", "review": "codex"}},
		{Kind: SecondOpinion, Dir: t.TempDir(), Goal: "x", Agents: map[string]string{"answer": "claude"}},
		{Kind: SecondOpinion, Dir: "/missing", Goal: "x", Agents: map[string]string{"answer": "claude", "review": "codex"}},
	} {
		if _, err := e.Start(r); err == nil {
			t.Errorf("accepted %+v", r)
		}
	}
}

func TestVerifySeesCommitsAndNotOlderEdits(t *testing.T) {
	e, bin := engine(t)
	dir := gitRepo(t)
	// Uncommitted before the pipeline starts: not the implementer's work.
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\n// old edit\n"), 0o644)
	p, _ := e.Start(Request{Kind: PlanImplementVerify, Dir: dir, Goal: "add Retry",
		Agents: map[string]string{"plan": "claude", "implement": "codex", "verify": "copilot"}})
	waitFor(t, e, p.ID, func(p Pipeline) bool { return p.Status == Waiting })
	// The implementer adds a file and commits it.
	os.WriteFile(filepath.Join(dir, "retry.go"), []byte("package a\n\nfunc Retry() {}\n"), 0o644)
	for _, args := range [][]string{{"add", "retry.go"}, {"commit", "-qm", "retry"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	e.Continue(p.ID)
	p = waitFor(t, e, p.ID, finished)
	got, _ := os.ReadFile(filepath.Join(bin, "copilot.last"))
	if !strings.Contains(string(got), "+func Retry() {}") {
		t.Errorf("verifier missed the committed work:\n%s", got)
	}
	if strings.Contains(string(got), "old edit") {
		t.Errorf("verifier was shown an edit made before the pipeline started:\n%s", got)
	}
}

func TestVerifyWithNoChangesFailsClearly(t *testing.T) {
	e, _ := engine(t)
	dir := gitRepo(t)
	p, _ := e.Start(Request{Kind: PlanImplementVerify, Dir: dir, Goal: "x",
		Agents: map[string]string{"plan": "claude", "implement": "codex", "verify": "copilot"}})
	waitFor(t, e, p.ID, func(p Pipeline) bool { return p.Status == Waiting })
	e.Continue(p.ID)
	p = waitFor(t, e, p.ID, finished)
	if p.Status != Failed || !strings.Contains(p.Note, "since the pipeline started") {
		t.Errorf("pipeline = %+v", p)
	}
}

func TestRestartFailsTheRunningStepToo(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "x"), 0o700)
	os.WriteFile(filepath.Join(root, "x", "pipeline.json"), []byte(`{"id":"x","kind":"second-opinion","status":"running",
		"steps":[{"name":"answer","agent":"claude","status":"running"},{"name":"review","agent":"codex","status":"pending"}]}`), 0o600)
	p, _ := (&Engine{Root: root}).Get("x")
	if p.Status != Failed || p.Steps[0].Status != Failed {
		t.Errorf("after restart: %+v", p)
	}
}

func TestSnapshotTouchesNothing(t *testing.T) {
	dir := gitRepo(t)
	os.WriteFile(filepath.Join(dir, "a.go"), []byte("package a\n\n// wip\n"), 0o644)
	before, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if snapshot(dir) == "" {
		t.Fatal("no snapshot of a dirty tree")
	}
	after, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	stash, _ := exec.Command("git", "-C", dir, "stash", "list").Output()
	if string(before) != string(after) || len(stash) != 0 {
		t.Errorf("snapshot changed the repo: status %q -> %q, stash %q", before, after, stash)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.go")); !strings.Contains(string(b), "wip") {
		t.Error("the uncommitted edit is gone")
	}
}

func TestHandoffsAreParsedAndHandedOn(t *testing.T) {
	e, bin := engine(t)
	os.WriteFile(filepath.Join(bin, "codex"), []byte(`#!/bin/sh
printf '%s\n' "$@" > "`+bin+`/codex.last"
cat <<'X'
The loop retries forever.

## Handoff
### Goal
Check the retry loop
### Done
Read retry.go
### Verified
none
### Open questions
Should it give up after five tries?
### Files touched
- retry.go
### Commands run
none
X
`), 0o755)
	p, err := e.Start(Request{Kind: SecondOpinion, Dir: t.TempDir(), Goal: "is the retry loop safe?",
		Agents: map[string]string{"answer": "codex", "review": "copilot"}})
	if err != nil {
		t.Fatal(err)
	}
	p = waitFor(t, e, p.ID, finished)
	asked, _ := os.ReadFile(filepath.Join(bin, "codex.last"))
	if !strings.Contains(string(asked), "## Handoff\n### Goal") {
		t.Errorf("the step was not asked for the form:\n%s", asked)
	}
	r := p.Steps[0].Report
	if r == nil || r.Body != "The loop retries forever." || r.Open != "Should it give up after five tries?" || len(r.Files) != 1 {
		t.Fatalf("report = %+v", r)
	}
	got, _ := os.ReadFile(filepath.Join(bin, "copilot.last"))
	for _, want := range []string{"The loop retries forever.", "### Their handoff", "#### Open questions\n\nShould it give up after five tries?",
		"#### Files touched\n\n- retry.go", "---\n\n## How to end your answer"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the reviewer's prompt lacks %q:\n%s", want, got)
		}
	}
	// The echoing fake ignored the form: no report, its text is kept.
	if p.Steps[1].Report != nil || p.Steps[1].Output == "" {
		t.Errorf("free text step = %+v", p.Steps[1])
	}
}

func TestALongAnswerNeverCutsTheHandoff(t *testing.T) {
	p := Pipeline{Kind: SecondOpinion, Goal: "q", Steps: []Step{
		{Name: "answer", Report: &handoff.Handoff{Body: strings.Repeat("x", 2*maxInline), Open: "the open question"}},
		{Name: "review"}}}
	got, err := (&Engine{}).prompt(p, 1)
	if err != nil || !strings.Contains(got, "the open question") || len(got) > maxInline+1024 {
		t.Errorf("len %d, err %v, has handoff %v", len(got), err, strings.Contains(got, "the open question"))
	}
	// An answer cut inside a code block: the handoff after it is not in it.
	p.Steps[0].Report.Body = "```go\n" + strings.Repeat("x\n", maxInline)
	got, _ = (&Engine{}).prompt(p, 1)
	before, _, _ := strings.Cut(got, "### Their handoff")
	if n := strings.Count(before, "```"); n%2 != 0 {
		t.Errorf("%d fences before the handoff: it would read as code", n)
	}
	for _, n := range []int{10, 100, maxInline} {
		if c := cut(strings.Repeat("y", 2*maxInline), n); len(c) > max(n, len(cutNote)) {
			t.Errorf("cut to %d is %d long", n, len(c))
		}
	}
}

func TestOldPipelinesWithoutAReportStillLoad(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "old-1"), 0o700)
	os.WriteFile(filepath.Join(root, "old-1", "pipeline.json"), []byte(`{"id":"old-1","kind":"review-diff","dir":"/x","status":"done",
		"steps":[{"name":"review","agent":"codex","status":"done","output":"free text","handoff":"/x/01-review.md"}]}`), 0o600)
	p, ok := (&Engine{Root: root}).Get("old-1")
	if !ok || p.Steps[0].Report != nil || p.Steps[0].Output != "free text" {
		t.Errorf("= %+v", p)
	}
}

// Antigravity has no headless run: a pipeline naming it for any role is
// refused before a step starts.
func TestPipelineRefusesAgentWithoutHeadlessRun(t *testing.T) {
	e, _ := engine(t)
	_, err := e.Start(Request{Kind: SecondOpinion, Dir: t.TempDir(), Goal: "q",
		Agents: map[string]string{"answer": "gemini", "review": "codex"}})
	if err == nil {
		t.Fatal("antigravity accepted for a pipeline step")
	}
	if runs := e.Runner.List(10); len(runs) != 0 {
		t.Fatalf("a run started: %+v", runs)
	}
}
