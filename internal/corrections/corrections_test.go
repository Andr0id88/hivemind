package corrections

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/store"
)

var t0 = time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)

// session is a session's prompts in order: the first is the task, the rest
// come after the agent has acted.
func session(agent, id string, day int, texts ...string) []store.PromptRow {
	var out []store.PromptRow
	for i, t := range texts {
		out = append(out, store.PromptRow{Agent: agent, Session: id, Project: "/p", Text: t, At: t0.AddDate(0, 0, day).Add(time.Duration(i) * time.Minute)})
	}
	return out
}

func corpus() []store.PromptRow {
	var ps []store.PromptRow
	ps = append(ps, session("claude", "a", 0, "deploy the operator to staging", "no, don't run kubectl apply on the prod cluster, it is read-only")...)
	ps = append(ps, session("codex", "b", 3, "check the pods", "stop running kubectl apply against prod, I said read-only")...)
	ps = append(ps, session("claude", "c", 9, "fix the reconcile loop", "never kubectl apply on prod clusters")...)
	ps = append(ps, session("claude", "d", 4, "write the commit", "don't add a Co-Authored-By trailer to commits", "looks good")...)
	ps = append(ps, session("copilot", "e", 6, "commit it", "no Co-Authored-By trailer in the commit please")...)
	// Not corrections: first prompts, and ordinary follow-ups.
	ps = append(ps, session("claude", "f", 2, "don't worry about the tests for now, just sketch it")...)
	ps = append(ps, session("claude", "g", 5, "add a flag", "now run the tests", "also update the README")...)
	// One correction once: not a pattern.
	ps = append(ps, session("codex", "h", 7, "rename it", "no, don't use tabs here")...)
	return ps
}

func TestFindsRepeatedCorrections(t *testing.T) {
	got := Find(corpus(), nil)
	if len(got) != 2 {
		for _, p := range got {
			t.Logf("%s %q %d", p.ID, p.Rule, p.Sessions)
		}
		t.Fatalf("%d proposals, want 2", len(got))
	}
	k := got[0]
	if k.Sessions != 3 || !strings.Contains(strings.ToLower(k.Rule), "kubectl apply") || strings.Join(k.Agents, ",") != "claude,codex" {
		t.Errorf("first = %+v", k)
	}
	if len(k.Evidence) != 3 || k.First.After(k.Last) || !k.Last.Equal(t0.AddDate(0, 0, 9).Add(time.Minute)) {
		t.Errorf("evidence = %+v, %v..%v", k.Evidence, k.First, k.Last)
	}
	c := got[1]
	if c.Sessions != 2 || !strings.Contains(strings.ToLower(c.Rule), "co-authored-by") {
		t.Errorf("second = %+v", c)
	}
	for _, p := range got {
		if !strings.HasPrefix(p.Rule, "- ") || strings.HasPrefix(strings.ToLower(p.Rule), "- no,") || strings.HasPrefix(strings.ToLower(p.Rule), "- stop") {
			t.Errorf("rule %q is not an instruction", p.Rule)
		}
		for _, e := range p.Evidence {
			if len(e.Excerpt) > maxExcerpt+3 {
				t.Errorf("excerpt too long: %d", len(e.Excerpt))
			}
		}
	}
}

func TestDeterministicAndDismissed(t *testing.T) {
	a, b := Find(corpus(), nil), Find(corpus(), nil)
	if fmt.Sprint(a) != fmt.Sprint(b) {
		t.Error("two runs differ")
	}
	left := Find(corpus(), map[string]bool{a[0].ID: true})
	if len(left) != 1 || left[0].ID != a[1].ID {
		t.Errorf("after dismissing %s: %+v", a[0].ID, left)
	}
}

func TestIsCorrection(t *testing.T) {
	for _, s := range []string{"no, don't do that", "No. Use the other one", "stop running X", "I said read-only", "why did you delete that?", "you keep adding comments", "dont touch main", "never push to main", "that's wrong, revert it", "not like that"} {
		if !isCorrection(s) {
			t.Errorf("%q is a correction", s)
		}
	}
	for _, s := range []string{"now run the tests", "nothing else to do?", "notice the log line", "stopwatch is fine", "know what? ship it", strings.Repeat("no don't ", 200)} {
		if isCorrection(s) {
			t.Errorf("%q is not a correction", s)
		}
	}
}

// A dismissal is the prompts behind it: as more come in, they never make a
// proposal again under a broader word.
func TestDismissedEvidenceStaysDismissed(t *testing.T) {
	var ps []store.PromptRow
	ps = append(ps, session("claude", "a", 0, "deploy", "don't run kubectl apply on the prod cluster")...)
	ps = append(ps, session("claude", "b", 1, "check", "never kubectl apply on prod")...)
	first := Find(ps, nil)
	if len(first) != 1 {
		t.Fatalf("proposals = %+v", first)
	}
	gone := map[string]bool{}
	for _, h := range first[0].hits {
		gone[h] = true
	}
	ps = append(ps, session("claude", "c", 2, "x", "don't touch prod")...)
	ps = append(ps, session("codex", "d", 3, "y", "stop, prod is read-only")...)
	for _, p := range Find(ps, gone) {
		for _, h := range p.hits {
			if gone[h] {
				t.Errorf("proposal %q reuses dismissed evidence", p.Key)
			}
		}
	}
}

func TestNorwegian(t *testing.T) {
	for _, s := range []string{"nei, ikke kjør kubectl apply", "jeg sa read-only", "slutt å legge til kommentarer", "ikke gjør det", "aldri push til main", "hvorfor gjorde du det?", "stopp, det er feil"} {
		if !isCorrection(s) {
			t.Errorf("%q is a correction", s)
		}
	}
	var ps []store.PromptRow
	ps = append(ps, session("claude", "a", 0, "fiks testen", "nei, ikke kjør kubectl apply mot prod")...)
	ps = append(ps, session("codex", "b", 1, "sjekk podene", "jeg sa ikke kubectl apply mot prod")...)
	got := Find(ps, nil)
	if len(got) != 1 || !strings.Contains(got[0].Key, "kubectl") || strings.HasPrefix(strings.ToLower(got[0].Rule), "- nei") {
		t.Errorf("= %+v", got)
	}
}

func TestNotCorrections(t *testing.T) {
	for _, s := range []string{"no worries, thanks", "wait for the pipeline then tag it", "stop the server and restart", "never mind, ship it",
		"No problem. Now add the tests", "add a check so we don't crash on nil", "func f() { // never returns }",
		"fix this:\nError: don't know how to make target", "here is the log\n```\nno, don't\n```"} {
		if isCorrection(s) {
			t.Errorf("%q is not a correction", s)
		}
	}
	for _, s := range []string{"stop running the tests", "stop, that's wrong", "wait, no", "no Co-Authored-By trailer"} {
		if !isCorrection(s) {
			t.Errorf("%q is a correction", s)
		}
	}
}

func TestRuleWording(t *testing.T) {
	for in, want := range map[string]string{
		"STOP RUNNING tests":            "- Don't run tests.",
		"stop making new files":         "- Don't make new files.",
		"nei, slutt å legge til emojis": "- Ikke legg til emojis.",
	} {
		if got := rule(in); got != want {
			t.Errorf("rule(%q) = %q, want %q", in, got, want)
		}
	}
}

func manyPrompts() []store.PromptRow {
	var ps []store.PromptRow
	for i := 0; i < 20000; i++ {
		ps = append(ps, session("claude", fmt.Sprint("s", i), i%300, fmt.Sprint("task ", i), fmt.Sprintf("no, don't touch file%d or module%d please", i%97, i%89))...)
	}
	return ps
}

func TestManyPrompts(t *testing.T) {
	got := Find(manyPrompts(), nil)
	if len(got) == 0 {
		t.Fatal("no proposals")
	}
	if len(got) > maxProposals {
		t.Errorf("%d proposals", len(got))
	}
	for i := 1; i < len(got); i++ {
		if got[i].Sessions > got[i-1].Sessions {
			t.Error("not most sessions first")
		}
	}
}

func TestEachAndFindAgreeOnPromptOrder(t *testing.T) {
	var prompts []store.PromptRow
	for _, agent := range []string{"codex", "claude"} {
		ps := session(agent, "common", 0, "a task", "never rewrite the changelog")
		ps[1].At = ps[0].At
		prompts = append(prompts, ps[1], ps[0])
	}
	rows := Each(prompts)
	if len(rows) != 2 || rows[0].Agent != "claude" || rows[1].Agent != "codex" {
		t.Fatalf("unordered correction rows: %+v", rows)
	}
	got := Find(prompts, nil)
	if len(got) != 1 || got[0].Sessions != 2 || got[0].Evidence[0].Agent != rows[0].Agent {
		t.Fatalf("mismatched proposals: %+v", got)
	}
}
