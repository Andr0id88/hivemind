package promptimprove

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/hive"
)

type fakeRunner struct {
	mu        sync.Mutex
	spec      hive.Spec
	done      chan hive.Run
	cancelled bool
	cancelErr error
	startErr  error
	waitErr   error
}

func (f *fakeRunner) StartWhy(s hive.Spec, _ string) (hive.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.spec = s
	return hive.Run{ID: "fixture"}, f.startErr
}
func (f *fakeRunner) Wait(context.Context, string) (hive.Run, error) { return <-f.done, f.waitErr }
func (f *fakeRunner) Cancel(string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelled = true
	return f.cancelErr
}
func fixture(t *testing.T) (*Jobs, *fakeRunner, Request) {
	t.Helper()
	f := &fakeRunner{done: make(chan hive.Run, 1)}
	p := &Jobs{Runner: f, Available: func(string) bool { return true }}
	return p, f, Request{Agent: "codex", Model: "fixture-model", Text: "Review {{area=parser}}. Never publish.", Instruction: "Make this clearer without changing constraints"}
}
func wait(t *testing.T, p *Jobs, id string) Proposal {
	t.Helper()
	for range 1000 {
		j, err := p.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if j.Status != "running" {
			return j
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("did not finish")
	return Proposal{}
}
func output(text string) string {
	b, _ := json.Marshal(map[string]string{"text": text})
	return string(b)
}
func TestSelectedTextOnlyNeutralEphemeralRunAndDraftReview(t *testing.T) {
	p, f, q := fixture(t)
	j, err := p.Start(q)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	spec := f.spec
	f.mu.Unlock()
	if !spec.Ephemeral || spec.Model != q.Model || spec.Dir == "" {
		t.Fatalf("unsafe spec %+v", spec)
	}
	if entries, err := os.ReadDir(spec.Dir); err != nil || len(entries) != 0 {
		t.Fatal("non-neutral working directory")
	}
	if !strings.Contains(spec.Prompt, q.Text) || !strings.Contains(spec.Prompt, q.Instruction) {
		t.Fatal("missing explicit request")
	}
	if strings.Contains(spec.Prompt, "README") || strings.Contains(spec.Prompt, "project context") {
		t.Fatal("extra context")
	}
	f.done <- hive.Run{Status: hive.Done, Output: output("Never publish. Review {{area=parser}} carefully.")}
	j = wait(t, p, j.ID)
	if j.Status != "ready" {
		t.Fatal(j)
	}
	v, err := p.Review(j.ID, q.Text, j.Text)
	if err != nil || len(v.Errors) != 0 || v.Diff.Added == 0 {
		t.Fatalf("%+v %v", v, err)
	}
	if invalid, err := p.Review(j.ID, q.Text, "Review {{area=api}}."); err != nil || len(invalid.Errors) == 0 {
		t.Fatalf("changed default was not rejected: %+v %v", invalid, err)
	}
}
func TestPlaceholderNamesDefaultsMultiplicityAndLiteralForms(t *testing.T) {
	for _, c := range []struct {
		before, after string
		ok            bool
	}{
		{"Use {{name}} {{name=x}}", "Carefully use {{name=x}} and {{name}}", true},
		{"Use {{name=one}}", "Use {{name=two}}", false}, {"{{name}}", "{{other}}", false}, {"{{name}} {{name}}", "{{name}}", false},
		{"\\{{literal}} ${{var}} {{ name }}", "\\{{literal}} ${{var}} {{ name }} done", true},
		{"{{name=x}}", "{{name= x}}", false}, {"{{name}}", "{{name}} {{added}}", false}, {"${{expr}}", "{{expr}}", false},
		{"No placeholders.", "No {{unfinished placeholder.", false},
		{"Keep {{name}}", "Keep {{name}} and }}", false},
	} {
		if err := Preserved(c.before, c.after); (err == nil) != c.ok {
			t.Errorf("%q -> %q: %v", c.before, c.after, err)
		}
	}
}
func TestMalformedAndChangedPlaceholderOutputNeverReady(t *testing.T) {
	for _, raw := range []string{"not json", `{"text":"missing placeholder"}`, `{"text":"ok","extra":true}`, `{"text":"x"} {}`, `{"text":""}`} {
		p, f, q := fixture(t)
		j, err := p.Start(q)
		if err != nil {
			t.Fatal(err)
		}
		f.done <- hive.Run{Status: hive.Done, Output: raw}
		got := wait(t, p, j.ID)
		if got.Status != "failed" || got.Error == "" {
			t.Fatalf("accepted %q: %+v", raw, got)
		}
	}
}
func TestCancelWinsLateCompletionAndFailureDoesNotLoseProposal(t *testing.T) {
	p, f, q := fixture(t)
	j, _ := p.Start(q)
	f.cancelErr = errors.New("fixture cancel failed")
	if err := p.Cancel(j.ID); err == nil {
		t.Fatal("cancel failure hidden")
	}
	current, _ := p.Get(j.ID)
	if current.Status != "running" {
		t.Fatal("falsely cancelled")
	}
	f.cancelErr = nil
	if err := p.Cancel(j.ID); err != nil {
		t.Fatal(err)
	}
	f.done <- hive.Run{Status: hive.Done, Output: output(q.Text)}
	current = wait(t, p, j.ID)
	if current.Status != "cancelled" {
		t.Fatal(current)
	}
	if err := p.Forget(j.ID); err != nil {
		t.Fatal(err)
	}
}
func TestUnavailableAndInvalidRequestNeverLaunch(t *testing.T) {
	p, f, q := fixture(t)
	p.Available = func(string) bool { return false }
	if _, err := p.Start(q); err == nil {
		t.Fatal("unavailable launched")
	}
	p.Available = func(string) bool { return true }
	q.Model = "--bad"
	if _, err := p.Start(q); err == nil {
		t.Fatal("bad model launched")
	}
	q.Model = "fixture"
	q.Text = strings.Repeat("x", MaxText+1)
	if _, err := p.Start(q); err == nil {
		t.Fatal("oversized selection launched")
	}
	if f.spec.Prompt != "" {
		t.Fatal("runner was called")
	}
}

func TestConcurrentGenerationShutdownAndTemporaryDirectoryCleanup(t *testing.T) {
	p, f, q := fixture(t)
	j, err := p.Start(q)
	if err != nil {
		t.Fatal(err)
	}
	dir := f.spec.Dir
	if _, err := p.Start(q); err == nil {
		t.Fatal("second generation started while first was running")
	}
	if err := p.Forget(j.ID); err == nil {
		t.Fatal("running proposal forgotten")
	}
	if _, err := p.Review(j.ID, q.Text, q.Text); err == nil {
		t.Fatal("running proposal reviewed")
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if !f.cancelled {
		t.Fatal("shutdown did not cancel provider")
	}
	if _, err := p.Start(q); err == nil {
		t.Fatal("generation started after shutdown")
	}
	f.done <- hive.Run{Status: hive.Done, Output: output(q.Text)}
	for range 1000 {
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("temporary neutral workspace survived provider completion")
}

func TestFailedStartCleansTemporaryWorkspaceAndRetryRetainsOriginal(t *testing.T) {
	p, f, q := fixture(t)
	f.startErr = errors.New("fixture unavailable")
	if _, err := p.Start(q); err == nil {
		t.Fatal("start failure hidden")
	}
	if _, err := os.Stat(f.spec.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed start left its temporary workspace", err)
	}
	f.startErr = nil
	j, err := p.Start(q)
	if err != nil {
		t.Fatal(err)
	}
	f.done <- hive.Run{Status: hive.Failed, Error: "fixture process failed"}
	got := wait(t, p, j.ID)
	if got.Status != "failed" || got.Original != q.Text || got.Error != "fixture process failed" {
		t.Fatalf("failure lost original: %+v", got)
	}
	v, err := p.Review(j.ID, q.Text, "Never publish. Review {{area=parser}}.")
	if err != nil || len(v.Errors) > 0 {
		t.Fatalf("manual corrected proposal unavailable after failure: %+v %v", v, err)
	}
}

func TestFreshComparisonValidatesCurrentSelectionAndReviewLimits(t *testing.T) {
	p, f, q := fixture(t)
	j, err := p.Start(q)
	if err != nil {
		t.Fatal(err)
	}
	f.done <- hive.Run{Status: hive.Done, Output: output(q.Text)}
	wait(t, p, j.ID)
	// A user can explicitly reload a changed selection. The reviewed comparison
	// must validate that current text's placeholders, not the old generation's.
	current := "Review {{area=new}}. Never publish."
	v, err := p.Review(j.ID, current, q.Text)
	if err != nil || len(v.Errors) == 0 {
		t.Fatalf("stale placeholder accepted: %+v %v", v, err)
	}
	v, err = p.Review(j.ID, current, "Never publish. Carefully review {{area=new}}.")
	if err != nil || len(v.Errors) > 0 || v.Original != current {
		t.Fatalf("fresh comparison rejected: %+v %v", v, err)
	}
	v, err = p.Review(j.ID, current, strings.Repeat("x\n", 1202))
	if err != nil || len(v.Errors) == 0 {
		t.Fatalf("oversized review accepted: %+v %v", v, err)
	}
}

func TestAntigravityNeverLaunchesWordingRun(t *testing.T) {
	p, f, q := fixture(t)
	p.Available = func(string) bool { return true }
	q.Agent = "gemini"
	if _, err := p.Start(q); err == nil {
		t.Fatal("antigravity accepted for prompt improve")
	}
	if f.spec.Prompt != "" {
		t.Fatal("runner was called")
	}
}

func TestWaitErrorPreservesSelectionAndCleansWorkspace(t *testing.T) {
	p, f, q := fixture(t)
	q.Agent = "claude"
	f.waitErr = errors.New("lost run record")
	j, err := p.Start(q)
	if err != nil {
		t.Fatal(err)
	}
	if !f.spec.Stdin {
		t.Error("Claude wording should be sent on stdin")
	}
	f.done <- hive.Run{Status: hive.Done, Output: output(q.Text)}
	got := wait(t, p, j.ID)
	if got.Status != "failed" || got.Error != "lost run record" || got.Original != q.Text || got.Text != "" {
		t.Fatalf("accepted a result after Wait failed: %+v", got)
	}
	if _, err := os.Stat(f.spec.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary workspace survived failed wait: %v", err)
	}
}
