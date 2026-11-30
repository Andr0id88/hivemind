package sweep

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/store"
)

type fakeStore struct {
	ss    []store.SessionInfo
	files map[string]string
}

func (f *fakeStore) Sessions(string, int) ([]store.SessionInfo, error) { return f.ss, nil }
func (f *fakeStore) SessionFile(a, id string) string                   { return f.files[a+"/"+id] }

type fakeRunner struct {
	calls   int
	prompts []string
	answer  string
	err     error
}

func (f *fakeRunner) Run(_ context.Context, p string) (Answer, error) {
	f.calls++
	f.prompts = append(f.prompts, p)
	return Answer{JSON: []byte(f.answer), CostUSD: 0.02}, f.err
}

var now = time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)

func setup(t *testing.T, answer string) (*Sweeper, *fakeStore, *fakeRunner) {
	dir := t.TempDir()
	vdir := filepath.Join(dir, "vault")
	os.MkdirAll(vdir, 0o755)
	os.WriteFile(filepath.Join(vdir, "MEMORY.md"), []byte("- [Flaky](flaky.md)\n"), 0o644)
	os.WriteFile(filepath.Join(vdir, ".vaultupdate-state.json"), []byte(`{"last_sweep":"2026-09-29"}`), 0o644)
	whole, _ := os.ReadFile("testdata/claude.jsonl")
	tr := filepath.Join(dir, "s1.jsonl")
	os.WriteFile(tr, whole, 0o600)
	st := &fakeStore{files: map[string]string{"claude/s1": tr}, ss: []store.SessionInfo{
		{Agent: "claude", ID: "s1", Project: "/home/u/repo", Last: now.Add(-5 * time.Hour)},
	}}
	r := &fakeRunner{answer: answer}
	s := &Sweeper{
		State: &File{Path: filepath.Join(dir, "brain-sweep.json")}, Store: st, Runner: r,
		Vault:  func() (*brain.Vault, error) { return brain.Open(vdir) },
		Folder: func(*brain.Vault, string) (string, bool) { return "", true },
		Settings: func() Settings {
			return Settings{On: true, Idle: 3 * time.Hour, PerHour: 2, Retention: 60 * 24 * time.Hour}
		},
		Now: func() time.Time { return now },
	}
	return s, st, r
}

// tick runs one tick that must not error.
func tick(t *testing.T, s *Sweeper) bool {
	t.Helper()
	worked, err := s.Tick(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return worked
}

// lockRunner makes the state directory read-only while the model runs, so
// the outcome cannot be recorded.
type lockRunner struct {
	*fakeRunner
	dir string
}

func (l *lockRunner) Run(ctx context.Context, p string) (Answer, error) {
	os.Chmod(l.dir, 0o500)
	return l.fakeRunner.Run(ctx, p)
}

func TestTickThatCannotRecordIsNotWork(t *testing.T) {
	s, _, r := setup(t, oneCandidate)
	dir := filepath.Dir(s.State.Path)
	probe := filepath.Join(dir, "probe")
	os.Chmod(dir, 0o500)
	if f, err := os.Create(probe); err == nil {
		f.Close()
		os.Chmod(dir, 0o700)
		t.Skip("directory permissions are not enforced here (root?)")
	}
	os.Chmod(dir, 0o700)
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	s.Runner = &lockRunner{r, dir}
	worked, err := s.Tick(context.Background())
	if worked || err == nil || r.calls != 1 {
		t.Fatalf("worked=%v err=%v calls=%d: the loop must not go round again", worked, err, r.calls)
	}
}

// blockRunner waits for the app to stop, as a run in flight at quit does.
type blockRunner struct {
	calls int
	cost  float64
}

func (b *blockRunner) Run(ctx context.Context, _ string) (Answer, error) {
	b.calls++
	<-ctx.Done()
	return Answer{CostUSD: b.cost}, ctx.Err()
}

func TestTickStoppedByShutdownIsNoFailure(t *testing.T) {
	s, _, _ := setup(t, oneCandidate)
	b := &blockRunner{}
	s.Runner = b
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	worked, err := s.Tick(ctx)
	if worked || !errors.Is(err, context.Canceled) || b.calls != 1 {
		t.Fatalf("worked=%v err=%v calls=%d", worked, err, b.calls)
	}
	st, _ := s.State.Read()
	if ss := st.Sessions["claude/s1"]; ss != nil {
		t.Fatalf("an interrupted run records nothing: %+v", ss)
	}
	if n := s.ranLastHour(&st, now); n != 0 {
		t.Fatalf("throttle counts %d", n)
	}
	// Still due: the next tick runs it.
	s.Runner = &fakeRunner{answer: oneCandidate}
	if worked := tick(t, s); !worked {
		t.Fatal("the session stays due")
	}
}

func TestTickStoppedByShutdownKeepsStateAndCost(t *testing.T) {
	s, _, _ := setup(t, oneCandidate)
	s.State.Update(func(st *State) error {
		st.Sessions["claude/s1"] = &Session{Agent: "claude", ID: "s1", Status: "failed", Attempts: 1, NextTry: now.Add(-time.Minute), CostUSD: 0.1}
		return nil
	})
	s.Runner = &blockRunner{cost: 0.03}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if worked, err := s.Tick(ctx); worked || err == nil {
		t.Fatalf("worked=%v err=%v", worked, err)
	}
	st, _ := s.State.Read()
	ss := st.Sessions["claude/s1"]
	if ss.Status != "failed" || ss.Attempts != 1 || !ss.NextTry.Equal(now.Add(-time.Minute)) || ss.CostUSD < 0.129 || ss.CostUSD > 0.131 {
		t.Fatalf("%+v", ss)
	}
}

const oneCandidate = `{"candidates":[{"action":"new","slug":"rerun-ci","type":"feedback","topic":"ci","folder":"","description":"Rerun CI on races","body":"b","why":"w","how":"h","confidence":"high","evidence":"just rerun the job"}]}`

func TestTickSweepsAFinishedSession(t *testing.T) {
	s, _, r := setup(t, oneCandidate)
	worked, err := s.Tick(context.Background())
	if err != nil || !worked || r.calls != 1 {
		t.Fatalf("worked=%v err=%v calls=%d", worked, err, r.calls)
	}
	st, _ := s.State.Read()
	ss := st.Sessions["claude/s1"]
	if ss.Status != "done" || ss.Found != 1 || ss.Offset == 0 || ss.CostUSD != 0.02 || len(st.Candidates) != 1 {
		t.Fatalf("%+v %+v", ss, st.Candidates)
	}
	if !strings.Contains(r.prompts[0], "- [Flaky](flaky.md)") {
		t.Fatal("the root index goes in the prompt")
	}
	// Nothing new: the next tick does nothing.
	if worked := tick(t, s); worked {
		t.Fatal("a swept session that did not grow is not swept again")
	}
}

// A run whose proposals all failed the checks did not find nothing: it is
// "dropped", counted apart, with how many were dropped.
func TestTickAllDroppedIsNotNothing(t *testing.T) {
	s, _, _ := setup(t, `{"candidates":[{"action":"new","slug":"made-up","type":"user","topic":"","folder":"","description":"invented","body":"b","why":"","how":"","confidence":"high","evidence":"never said in the session"}]}`)
	tick(t, s)
	got, _ := s.State.Read()
	ss := got.Sessions["claude/s1"]
	if ss.Status != "dropped" || ss.Dropped != 1 || ss.Found != 0 {
		t.Fatalf("%+v", ss)
	}
	st, err := s.Status()
	if err != nil || st.Nothing != 0 || st.Dropped != 1 || st.DroppedSessions != 1 || st.Done != 0 {
		t.Fatalf("%+v %v", st, err)
	}
	if ss.DropReasons["evidence"] != 1 || st.DropReasons["evidence"] != 1 {
		t.Fatalf("the reason is kept: %v, %v", ss.DropReasons, st.DropReasons)
	}
}

func TestTickCountsDroppedBesideFound(t *testing.T) {
	s, _, _ := setup(t, `{"candidates":[`+
		`{"action":"new","slug":"rerun-ci","type":"feedback","topic":"ci","folder":"","description":"Rerun CI on races","body":"b","why":"w","how":"h","confidence":"high","evidence":"just rerun the job"},`+
		`{"action":"new","slug":"made-up","type":"user","topic":"","folder":"","description":"invented","body":"b","why":"","how":"","confidence":"high","evidence":"never said in the session"}]}`)
	tick(t, s)
	got, _ := s.State.Read()
	if ss := got.Sessions["claude/s1"]; ss.Status != "done" || ss.Found != 1 || ss.Dropped != 1 {
		t.Fatalf("%+v", ss)
	}
	if st, _ := s.Status(); st.Done != 1 || st.Dropped != 1 || st.DroppedSessions != 0 {
		t.Fatalf("%+v", st)
	}
}

func TestTickSkipsWhatItShould(t *testing.T) {
	s, st, r := setup(t, oneCandidate)
	st.ss = []store.SessionInfo{
		{Agent: "claude", ID: "busy", Last: now.Add(-1 * time.Hour)},                    // not finished
		{Agent: "claude", ID: "auto", Last: now.Add(-9 * time.Hour), Automated: true},   // the agent's own
		{Agent: "claude", ID: "old", Last: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)}, // before last_sweep
		{Agent: "claude", ID: "nofile", Last: now.Add(-9 * time.Hour)},                  // no transcript known
	}
	if worked := tick(t, s); worked || r.calls != 0 {
		t.Fatal("nothing here is due")
	}
	got, _ := s.State.Read()
	if got.Cutoff.Format("2006-01-02") != "2026-09-29" || !got.Started {
		t.Fatalf("the cutoff is read once from .vaultupdate-state.json: %+v", got)
	}
	if got.Sessions["claude/old"] == nil || got.Sessions["claude/old"].Status != "skipped" {
		t.Fatal("a session before the cutoff is marked skipped")
	}
}

func TestTickPrefilterNeedsNoModel(t *testing.T) {
	s, st, r := setup(t, oneCandidate)
	tr := filepath.Join(t.TempDir(), "short.jsonl")
	os.WriteFile(tr, []byte(`{"type":"user","timestamp":"2026-10-07T01:00:00Z","message":{"role":"user","content":"hi"}}`+"\n"), 0o600)
	st.ss = []store.SessionInfo{{Agent: "claude", ID: "short", Last: now.Add(-5 * time.Hour)}}
	st.files["claude/short"] = tr
	tick(t, s)
	got, _ := s.State.Read()
	if r.calls != 0 || got.Sessions["claude/short"].Status != "nothing" {
		t.Fatalf("calls=%d %+v", r.calls, got.Sessions["claude/short"])
	}
}

func TestTickFailureBacksOffAndIsNeverNothing(t *testing.T) {
	s, _, r := setup(t, "Sure! Here you go.")
	tick(t, s)
	got, _ := s.State.Read()
	ss := got.Sessions["claude/s1"]
	if ss.Status != "failed" || ss.Reason == "" || ss.Attempts != 1 || ss.CostUSD != 0.02 || !ss.NextTry.Equal(now.Add(time.Hour)) {
		t.Fatalf("%+v", ss)
	}
	if worked := tick(t, s); worked {
		t.Fatal("not retried before NextTry")
	}
	r.err = errors.New("budget")
	for i, wait := range []time.Duration{6 * time.Hour, 24 * time.Hour} {
		s.Now = func() time.Time { return now.Add(time.Duration(i+1) * 30 * time.Hour) }
		tick(t, s)
		got, _ = s.State.Read()
		if ss := got.Sessions["claude/s1"]; !ss.NextTry.Equal(s.Now().Add(wait)) {
			t.Fatalf("attempt %d NextTry %v", ss.Attempts, ss.NextTry)
		}
	}
	s.Now = func() time.Time { return now.Add(200 * time.Hour) }
	tick(t, s)
	got, _ = s.State.Read()
	if ss := got.Sessions["claude/s1"]; ss.Attempts != 4 || !ss.NextTry.IsZero() {
		t.Fatalf("after three backoffs only Retry tries again: %+v", ss)
	}
	if err := s.Retry("claude", "s1"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.State.Read()
	if ss := got.Sessions["claude/s1"]; !ss.NextTry.Equal(s.Now()) {
		t.Fatal("Retry makes it due now")
	}
}

func TestThrottleAndOldestFirst(t *testing.T) {
	s, st, r := setup(t, `{"candidates":[]}`)
	whole, _ := os.ReadFile("testdata/claude.jsonl")
	st.ss = nil
	for i, id := range []string{"c", "a", "b"} {
		p := filepath.Join(t.TempDir(), id+".jsonl")
		os.WriteFile(p, whole, 0o600)
		st.files["claude/"+id] = p
		st.ss = append(st.ss, store.SessionInfo{Agent: "claude", ID: id, Last: now.Add(-time.Duration(10+i) * time.Hour)})
	}
	for i := 0; i < 5; i++ {
		tick(t, s)
	}
	if r.calls != 2 { // PerHour: 2
		t.Fatalf("calls = %d, want the hourly limit", r.calls)
	}
	got, _ := s.State.Read()
	if got.Sessions["claude/b"].Status != "nothing" || got.Sessions["claude/a"].Status != "nothing" || got.Sessions["claude/c"] != nil {
		t.Fatal("the oldest sessions go first")
	}
}

func TestOffSweepsNothing(t *testing.T) {
	s, _, r := setup(t, oneCandidate)
	s.Settings = func() Settings { return Settings{On: false} }
	if worked := tick(t, s); worked || r.calls != 0 {
		t.Fatal("off is off")
	}
}

func TestStatusCountsAtRisk(t *testing.T) {
	s, st, _ := setup(t, oneCandidate)
	st.ss = append(st.ss, store.SessionInfo{Agent: "claude", ID: "aging", Last: now.Add(-55 * 24 * time.Hour)})
	st.files["claude/aging"] = st.files["claude/s1"]
	s.State.Update(func(x *State) error { x.Started = true; x.Cutoff = now.Add(-90 * 24 * time.Hour); return nil })
	got, err := s.Status()
	if err != nil || got.AtRisk != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}

// v0.10.0 dropped nearly every proposal for its topic and never read those
// sessions again: once, each "dropped" session is forgotten, so it is due
// again and read from the start.
func TestDroppedSessionsAreSweptAgainOnce(t *testing.T) {
	s, _, r := setup(t, oneCandidate)
	s.State.Update(func(x *State) error {
		x.Sessions["claude/s1"] = &Session{Agent: "claude", ID: "s1", Status: "dropped", Offset: 2101, Size: 2216, Dropped: 3, Last: now.Add(-5 * time.Hour), Model: true}
		x.Sessions["claude/old"] = &Session{Agent: "claude", ID: "old", Status: "done", Found: 1}
		return nil
	})
	tick(t, s)
	got, _ := s.State.Read()
	if got.Version != 2 {
		t.Fatalf("version = %d, want 2", got.Version)
	}
	if r.calls != 1 || !strings.Contains(r.prompts[0], "just rerun the job") {
		t.Fatalf("the dropped session is read again from the start: %d calls", r.calls)
	}
	if ss := got.Sessions["claude/s1"]; ss == nil || ss.Status != "done" || ss.Dropped != 0 {
		t.Fatalf("swept again afresh: %+v", ss)
	}
	if got.Sessions["claude/old"] == nil {
		t.Fatal("a session that was not dropped is kept")
	}

	// Once only: a session dropped after it stays swept.
	s.State.Update(func(x *State) error {
		x.Sessions["claude/s1"].Status = "dropped"
		return nil
	})
	tick(t, s)
	got, _ = s.State.Read()
	if ss := got.Sessions["claude/s1"]; ss == nil || ss.Status != "dropped" || r.calls != 1 {
		t.Fatalf("not forgotten twice: %+v, %d calls", ss, r.calls)
	}
}

// With the vault root and projects/repo configured as catch-alls, a session
// there, or one whose directory maps to no folder, is offered the project
// folders Claude Code maps to a project that is there, with the project's
// path and its index's first line.
func TestContextOffersProjectFoldersOnlyInACatchAll(t *testing.T) {
	t.Setenv("HOME", "/nonexistent-home") // the temp projects are shown as they are
	s, _, _ := setup(t, `{"candidates":[]}`)
	v, _ := s.Vault()
	for _, f := range []string{"projects/hivemind", "projects/repo", "projects/gone", "_templates"} {
		os.MkdirAll(filepath.Join(v.Root, f), 0o755)
	}
	os.WriteFile(filepath.Join(v.Root, "projects/hivemind/MEMORY.md"), []byte("\n# Hivemind\n\n- [a](a.md) — Go/Wails app\n"), 0o644)
	os.WriteFile(filepath.Join(v.Root, "projects/repo/MEMORY.md"), []byte("- [b](b.md)\n"), 0o644)
	os.WriteFile(filepath.Join(v.Root, "projects/gone/MEMORY.md"), []byte("- [c](c.md)\n"), 0o644)
	os.WriteFile(filepath.Join(v.Root, "_templates/MEMORY.md"), []byte("- template\n"), 0o644)
	v, _ = s.Vault()
	hm, rp, tp := t.TempDir(), t.TempDir(), t.TempDir()
	s.Maps = func(*brain.Vault) []brain.Mapping {
		return []brain.Mapping{
			{Folder: "projects/hivemind", Project: hm},
			{Folder: "projects/repo", Project: rp},
			{Folder: "projects/gone", Project: filepath.Join(hm, "removed")}, // its project is gone
			{Folder: "projects/nomap"},                                       // no project known
			{Folder: "_templates", Project: tp},
			{Folder: ".", Project: tp},
		}
	}
	x := store.SessionInfo{Agent: "claude", ID: "s1", Project: "/home/u/repo"}
	cfg := Settings{CatchAll: []string{"", "projects/repo"}}
	hiv := Choice{Folder: "projects/hivemind", Project: hm, Hint: "- [a](a.md) — Go/Wails app"}
	rep := Choice{Folder: "projects/repo", Project: rp, Hint: "- [b](b.md)"}
	for _, tc := range []struct {
		folder string
		mapped bool
		want   []Choice
	}{
		{"", true, []Choice{hiv, rep}},
		{"projects/repo", true, []Choice{hiv}},
		{"projects/hivemind", true, nil},
		{"", false, []Choice{hiv, rep}}, // no folder: a catch-all whatever the setting
	} {
		s.Folder = func(*brain.Vault, string) (string, bool) { return tc.folder, tc.mapped }
		c, err := s.context(v, Settings{CatchAll: cfg.CatchAll[1:]}, x, Digest{})
		if tc.mapped {
			c, err = s.context(v, cfg, x, Digest{})
		}
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(c.Choices, tc.want) {
			t.Errorf("folder %q mapped %v: choices %+v, want %+v", tc.folder, tc.mapped, c.Choices, tc.want)
		}
	}
}

// At most 40 folders are offered.
func TestContextOffersAtMost40Folders(t *testing.T) {
	s, _, _ := setup(t, `{"candidates":[]}`)
	v, _ := s.Vault()
	var ms []brain.Mapping
	for i := range 50 {
		ms = append(ms, brain.Mapping{Folder: fmt.Sprintf("projects/p%02d", i), Project: t.TempDir()})
	}
	s.Maps = func(*brain.Vault) []brain.Mapping { return ms }
	c, err := s.context(v, Settings{CatchAll: []string{""}}, store.SessionInfo{}, Digest{})
	if err != nil || len(c.Choices) != 40 {
		t.Fatalf("%d choices, %v", len(c.Choices), err)
	}
}
