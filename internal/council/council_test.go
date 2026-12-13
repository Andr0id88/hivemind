package council

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/hive"
)

// fakes are agents that answer with their name and the prompt's first line,
// and keep the last prompt they got. No real agent runs.
func fakes(t *testing.T, slow string) (*Councils, string) {
	t.Helper()
	bin := t.TempDir()
	for _, n := range []string{"claude", "codex", "copilot"} {
		body := "#!/bin/sh\nfor a; do case \"$a\" in --prompt=*) last=${a#--prompt=}; break;; esac; last=$a; done\nprintf '%s\\n' \"$last\" > \"" + bin + "/" + n + ".last\"\n"
		if n == slow {
			body += "sleep 30\n"
		}
		out := "echo \"" + strings.ToUpper(n) + " SAYS: $(printf '%s' \"$last\" | head -1)\"\n"
		if n == "claude" {
			out = "printf '{\"result\":\"CLAUDE SAYS: %s\"}\\n' \"$(printf '%s' \"$last\" | head -1 | tr '\"' ' ')\"\n"
		}
		os.WriteFile(filepath.Join(bin, n), []byte(body+out), 0o755)
	}
	r := &hive.Runner{Store: t.TempDir(), Bin: map[string]string{
		"claude": filepath.Join(bin, "claude"), "codex": filepath.Join(bin, "codex"), "copilot": filepath.Join(bin, "copilot")}}
	return New(r, t.TempDir()), bin
}

func TestAllAnswerThenOneSynthesizes(t *testing.T) {
	s, bin := fakes(t, "")
	c, err := s.Start(Request{Question: "why is the store slow?", Dir: t.TempDir(), Agents: []string{"claude", "codex", "copilot"}, Synth: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Answers) != 3 || Runs([]string{"claude", "codex", "copilot"}) != 4 {
		t.Fatalf("council = %+v", c)
	}
	v := s.Wait(c)
	if v.Status != "done" || len(v.Seats) != 3 {
		t.Fatalf("view = %+v", v)
	}
	for _, sv := range v.Seats {
		if sv.Status != "done" || !strings.Contains(sv.Output, "why is the store slow?") {
			t.Errorf("seat = %+v", sv)
		}
	}
	// The synthesizer saw every answer, labelled, and was asked for the three parts.
	got, _ := os.ReadFile(filepath.Join(bin, "codex.last"))
	for _, want := range []string{"what they agree on", "what would settle", "## Claude Code's answer", "CLAUDE SAYS", "## Codex's answer", "## Copilot CLI's answer", "COPILOT SAYS"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("synthesis prompt lacks %q", want)
		}
	}
	if v.Synthesis.Status != "done" || v.Synthesis.Agent != "codex" {
		t.Errorf("synthesis = %+v", v.Synthesis)
	}
	if l := s.List(10); len(l) != 1 || l[0].ID != c.ID || l[0].Status != "done" {
		t.Errorf("list = %+v", l)
	}
}

func TestCancelStopsEverythingAndNoSynthesis(t *testing.T) {
	s, bin := fakes(t, "copilot")
	c, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "codex", "copilot"}, Synth: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan View)
	go func() { done <- s.Wait(c) }()
	// Two answers come in; then the user cancels while the third runs.
	for i := 0; ; i++ {
		v, _ := s.Get(c.ID)
		if v.Seats[0].Status == "done" && v.Seats[1].Status == "done" {
			break
		}
		if i == 200 {
			t.Fatal("the two quick answers never came in")
		}
		<-timeAfter()
	}
	os.Remove(filepath.Join(bin, "claude.last"))
	if err := s.Cancel(c.ID); err != nil {
		t.Fatal(err)
	}
	v := <-done
	if v.Synth.RunID != "" || v.Note != "cancelled" || v.Status != "failed" {
		t.Errorf("after cancel = %+v", v)
	}
	if _, err := os.Stat(filepath.Join(bin, "claude.last")); err == nil {
		t.Error("the synthesis ran after a cancel")
	}
}

func TestValidation(t *testing.T) {
	s, _ := fakes(t, "")
	for _, q := range []Request{
		{Question: " ", Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: "claude"},
		{Question: "q", Dir: t.TempDir(), Agents: []string{"claude"}, Synth: "claude"},
		{Question: "q", Dir: "relative", Agents: []string{"claude", "codex"}, Synth: "claude"},
		{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: ""},
	} {
		if _, err := s.Start(q); err == nil {
			t.Errorf("started %+v", q)
		}
	}
	if _, err := s.Get("../../etc/x"); err == nil {
		t.Error("read outside the councils")
	}
}

func TestOneAnswerIsNothingToCompare(t *testing.T) {
	s, _ := fakes(t, "")
	os.Remove(s.runner.Bin["codex"])
	os.WriteFile(s.runner.Bin["codex"], []byte("#!/bin/sh\nexit 3\n"), 0o755)
	c, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if v := s.Wait(c); v.Synth.RunID != "" || !strings.Contains(v.Note, "fewer than two") || v.Status != "failed" {
		t.Errorf("= %+v", v)
	}
}

func timeAfter() <-chan time.Time { return time.After(50 * time.Millisecond) }

// A cancel that lands while the synthesis is being started is not lost:
// the synthesis is stopped, and the record says cancelled.
func TestCancelWhileTheSynthesisStarts(t *testing.T) {
	// The synthesizer is slow: a fast one could end before the cancel that
	// waited for its start reaches it, and then ran to the end rightly.
	s, _ := fakes(t, "copilot")
	starting := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	s.runner.CopilotServers = func() []string { // runs inside StartWhy for copilot
		once.Do(func() { close(starting) })
		<-release
		return nil
	}
	c, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: "copilot"})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan View)
	go func() { done <- s.Wait(c) }()
	<-starting
	cancelled := make(chan error)
	go func() { cancelled <- s.Cancel(c.ID) }()
	time.Sleep(100 * time.Millisecond)
	close(release)
	if err := <-cancelled; err != nil {
		t.Fatal(err)
	}
	v := <-done
	if v.Note != "cancelled" || v.Status == "done" {
		t.Errorf("after a cancel during the start: %+v", v)
	}
	if v.Synth.RunID != "" && v.Synthesis.Status == "done" {
		t.Error("the synthesis ran to the end after a cancel")
	}
}

// A council whose owner is gone (the app or hive stopped) is failed, not
// synthesizing forever, and its runs are not shown as still going.
func TestAnOwnerGoneIsFailed(t *testing.T) {
	s, _ := fakes(t, "")
	c, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range c.Answers { // let the answers end, but never Wait
		for i := 0; i < 100; i++ {
			if r, _ := s.runner.Get(a.RunID); r.Status != hive.Running {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	if v, _ := s.Get(c.ID); v.Status != "synthesizing" {
		t.Errorf("owner alive, between answers and synthesis: %s", v.Status)
	}
	c.Owner = Owner{PID: 1 << 30, Start: "1"} // no such process
	s.put(c)
	if v, _ := s.Get(c.ID); v.Status != "failed" || !strings.Contains(v.Note, "stopped") {
		t.Errorf("owner gone: %s %q", v.Status, v.Note)
	}
	if !self().alive() {
		t.Error("this process is not alive to itself")
	}
}

func TestStartIsAllOrNothing(t *testing.T) {
	s, _ := fakes(t, "claude") // claude starts and sleeps
	// The second cannot start (the runner refuses an unknown agent before
	// it looks for any binary): the first is stopped again.
	if _, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "not-an-agent"}, Synth: "claude"}); err == nil {
		t.Fatal("started with an agent that cannot run")
	}
	for i := 0; ; i++ {
		running := 0
		for _, r := range s.runner.List(10) {
			// A stopped run says so at once and saves its output a moment
			// later, into the test's temporary directory: wait for both.
			if r.Status == hive.Running || r.Ended.IsZero() {
				running++
			}
		}
		if running == 0 {
			break
		}
		if i == 100 {
			t.Fatal("claude still running after a failed start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if _, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "claude"}, Synth: "claude"}); err == nil {
		t.Error("the same agent twice")
	}
	if _, err := s.Start(Request{Question: strings.Repeat("q", maxQuestion+1), Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: "claude"}); err == nil {
		t.Error("a question too long to pass on")
	}
}

func TestThePromptFitsOneArgument(t *testing.T) {
	c := Council{Question: strings.Repeat("q", maxQuestion), Answers: []Seat{{Agent: "claude"}, {Agent: "codex"}, {Agent: "copilot"}}}
	big := []hive.Run{{Output: strings.Repeat("`", 50<<10)}, {Output: strings.Repeat("x`````", 20<<10)}, {Output: strings.Repeat("y", 90<<10)}}
	p := Prompt(c, big, []int{0, 1, 2})
	if len(p) > maxPrompt {
		t.Errorf("prompt is %d bytes", len(p))
	}
	if !strings.Contains(p, "## Copilot CLI's answer") || !strings.HasSuffix(strings.TrimSpace(p), "three-part synthesis.") {
		t.Error("an answer or the closing line is missing")
	}
}

func TestPlanPicksTheSynthesizerAmongTheAnswerers(t *testing.T) {
	ask, synth, _ := Plan(nil, func(a string) bool { return a != "copilot" }, nil, nil)
	if strings.Join(ask, ",") != "claude,codex" || (synth != "claude" && synth != "codex") {
		t.Errorf("ask %v synth %q", ask, synth)
	}
}

func TestPlanLeavesOutWhoTheSettingsSay(t *testing.T) {
	ask, synth, _ := Plan(nil, func(string) bool { return true }, []string{"copilot"}, nil)
	if strings.Join(ask, ",") != "claude,codex" || synth == "copilot" {
		t.Errorf("ask %v synth %q; want copilot left out of both", ask, synth)
	}
}

// A manual agent is never added to a council on its own; every other agent
// is, as before.
func TestCouncilLeavesOutManualByDefault(t *testing.T) {
	if joins("opencode", nil, nil) {
		t.Fatal("the manual agent joins without being listed in council.include")
	}
	for _, id := range []string{"claude", "codex", "copilot"} {
		if !joins(id, nil, nil) {
			t.Errorf("%s left out by default", id)
		}
		if joins(id, []string{id}, nil) {
			t.Errorf("%s joins although council.leave_out lists it", id)
		}
	}
	ask, synth, _ := Plan(nil, func(string) bool { return true }, nil, nil)
	if slices.Contains(ask, "opencode") || synth == "opencode" {
		t.Fatalf("ask %v synth %q; the manual agent is in by default", ask, synth)
	}
}

// council.include brings a manual agent in; council.leave_out still wins.
func TestCouncilIncludesManualWhenListed(t *testing.T) {
	if !joins("opencode", nil, []string{"opencode"}) {
		t.Fatal("the manual agent stays out although council.include lists it")
	}
	if joins("opencode", []string{"opencode"}, []string{"opencode"}) {
		t.Fatal("council.leave_out must win over council.include")
	}
	// It is asked only with a headless run, like every member, and never
	// writes the synthesis: the router does not pick it.
	ask, synth, _ := Plan(nil, func(string) bool { return true }, nil, []string{"opencode"})
	if !slices.Contains(ask, "opencode") {
		t.Fatalf("ask %v; listed, it joins exactly when it has a headless run", ask)
	}
	if synth == "opencode" {
		t.Fatalf("synth %q; the router never picks a manual agent", synth)
	}
}

// A synthesizer without a headless run is refused before any seat starts:
// otherwise every answer would spend quota for a synthesis that cannot run.
func TestUnsupportedSynthStartsNoSeat(t *testing.T) {
	s, _ := fakes(t, "")
	for _, synth := range []string{"gemini", "not-an-agent"} {
		if _, err := s.Start(Request{Question: "q", Dir: t.TempDir(), Agents: []string{"claude", "codex"}, Synth: synth}); err == nil {
			t.Fatalf("%s accepted as synthesizer", synth)
		}
	}
	if runs := s.runner.List(10); len(runs) != 0 {
		t.Fatalf("seats started for a synthesis that cannot run: %+v", runs)
	}
}
