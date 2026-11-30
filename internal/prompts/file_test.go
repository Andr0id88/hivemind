package prompts

import (
	"strings"
	"testing"
)

func TestParseFrontMatterAndBody(t *testing.T) {
	p := Parse("review-branch", []byte("---\nname: Review a branch\ntarget: pane\nagent: codex\nfuture: ignored\n---\n\nReview {{branch=main}}.\n\n"))
	if p.Broken != "" || p.Name != "Review a branch" || p.Target != TargetPane || p.Agent != "codex" || p.Text != "Review {{branch=main}}." {
		t.Fatalf("parsed %+v", p)
	}
	if len(p.Blanks) != 1 || p.Blanks[0] != (Blank{"branch", "main"}) {
		t.Errorf("blanks %+v", p.Blanks)
	}
}

func TestParseDefaults(t *testing.T) {
	p := Parse("plain", []byte("Just text {{x}}\n"))
	if p.Name != "plain" || p.Target != TargetPaste || p.Text != "Just text {{x}}" || p.Broken != "" {
		t.Errorf("no front matter: %+v", p)
	}
	if p := Parse("t", []byte("---\ntarget: rocket\n---\nx")); p.Target != TargetPaste {
		t.Errorf("unknown target = %q", p.Target)
	}
}

func TestParseReportsBrokenFrontMatter(t *testing.T) {
	for name, src := range map[string]string{
		"no colon":   "---\nname Review\n---\nx",
		"not closed": "---\nname: Review\nx",
		"empty name": "---\nname:\n---\nx",
	} {
		if p := Parse("b", []byte(src)); p.Broken == "" {
			t.Errorf("%s: not broken: %+v", name, p)
		}
	}
}

func TestRenderRoundTrips(t *testing.T) {
	in := Prompt{ID: "x", Name: "Review: a branch", Target: TargetTask, Agent: "claude", Text: "Line one\n\n{{a=b}}"}
	out := Parse("x", Render(in))
	if out.Name != in.Name || out.Target != in.Target || out.Agent != in.Agent || out.Text != in.Text || out.Broken != "" {
		t.Errorf("round trip %+v -> %q -> %+v", in, Render(in), out)
	}
	if strings.Contains(string(Render(Prompt{Name: "n", Target: TargetPaste, Text: "t"})), "agent:") {
		t.Error("an empty agent is written")
	}
}
