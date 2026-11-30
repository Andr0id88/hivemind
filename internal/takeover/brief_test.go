package takeover

import (
	"strings"
	"testing"
)

func sample() Summary {
	return Summary{From: "claude", Session: "s1", Dir: "/home/u/repo/x",
		Prompts: []string{"refactor the store", "now add a cache", "is the cache safe under load?"},
		Files:   []string{"internal/store/store.go", "internal/store/cache.go"},
		Plan:    "- [x] split reads\n- [ ] add cache",
		Last:    "Yes: it locks per key and evicts by size."}
}

func TestSecondOpinionBrief(t *testing.T) {
	b, err := sample().Brief(Opinion, "codex")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Claude Code", "refactor the store", "is the cache safe under load?", "Yes: it locks per key", "internal/store/cache.go", "differently", "Do not change any files unless I ask"} {
		if !strings.Contains(b, want) {
			t.Errorf("opinion brief lacks %q:\n%s", want, b)
		}
	}
	if strings.Contains(b, "now add a cache") {
		t.Error("the opinion brief is about the task and the last question, not every prompt")
	}
}

func TestReviewBriefSaysToRunGitDiffAndHoldsNoDiff(t *testing.T) {
	b, err := sample().Brief(Review, "codex")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"git status", "git diff", "refactor the store", "add cache", "internal/store/store.go", "Do not change any files unless I ask"} {
		if !strings.Contains(b, want) {
			t.Errorf("review brief lacks %q:\n%s", want, b)
		}
	}
}

func TestPairBriefIsTheHandoffPlusWorkingAlongside(t *testing.T) {
	b, err := sample().Brief(Pair, "codex")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"still working on this in the pane next to you", "now add a cache", "Its last message", "Do not change any files unless I ask"} {
		if !strings.Contains(b, want) {
			t.Errorf("pair brief lacks %q:\n%s", want, b)
		}
	}
	empty := Summary{From: "claude", Dir: "/d"}
	if b, err := empty.Brief(Pair, "codex"); err != nil || !strings.Contains(b, "has not started") {
		t.Errorf("pair with no prompt yet: %q, %v", b, err)
	}
}

func TestBriefsAreBoundedAndActionsKnown(t *testing.T) {
	s := sample()
	s.Prompts = []string{strings.Repeat("x", 200<<10), "q"}
	for _, a := range []string{Opinion, Review, Pair} {
		if b, _ := s.Brief(a, "codex"); len(b) > Max {
			t.Errorf("%s brief is %d bytes, over %d", a, len(b), Max)
		}
	}
	if _, err := s.Brief("deploy", "codex"); err == nil {
		t.Error("an unknown action accepted")
	}
}

func TestCouncilQuestionIsTheLastPromptWithTheTask(t *testing.T) {
	q := sample().Question()
	if !strings.Contains(q, "is the cache safe under load?") || !strings.Contains(q, "refactor the store") {
		t.Errorf("question = %q", q)
	}
	if (Summary{}).Question() != "" {
		t.Error("no prompts, no question")
	}
}
