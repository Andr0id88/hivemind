package handoff

import (
	"strings"
	"testing"
)

const full = `Here is the plan.

1. Change store.go.

## Handoff

### Goal
Make the store faster.

### Done
- Read store.go
- Wrote the plan above

### Verified
Nothing run; read-only.

### Open questions
None

### Files touched
- ` + "`internal/store/store.go`" + `
- docs/plan.md

### Commands run
none
`

func TestParseTheForm(t *testing.T) {
	h, ok := Parse(full)
	if !ok {
		t.Fatal("not parsed")
	}
	if h.Body != "Here is the plan.\n\n1. Change store.go." {
		t.Errorf("body = %q", h.Body)
	}
	if h.Goal != "Make the store faster." || !strings.Contains(h.Done, "Wrote the plan") || h.Verified != "Nothing run; read-only." {
		t.Errorf("fields = %+v", h)
	}
	if h.Open != "" || len(h.Commands) != 0 {
		t.Errorf("none should be empty: %q %q", h.Open, h.Commands)
	}
	if len(h.Files) != 2 || h.Files[0] != "internal/store/store.go" || h.Files[1] != "docs/plan.md" {
		t.Errorf("files = %q", h.Files)
	}
}

func TestLooseHeadingsAndAliases(t *testing.T) {
	out := "Answer.\n\n# Goal\nx\n## What was done\ny\n## Files\n* a.go\n## Commands\n$ go test ./...\n"
	h, ok := Parse(out)
	if !ok || h.Goal != "x" || h.Done != "y" || len(h.Files) != 1 || h.Commands[0] != "go test ./..." {
		t.Errorf("no Handoff heading but four fields = %+v, %v", h, ok)
	}
	if h.Body != "Answer." {
		t.Errorf("body = %q", h.Body)
	}
}

func TestFreeTextIsNotAHandoff(t *testing.T) {
	for _, s := range []string{"", "Just an answer.\n\n## Goal\nonly one heading", "## Summary\nx\n## Details\ny"} {
		if h, ok := Parse(s); ok {
			t.Errorf("%q parsed as %+v", s, h)
		}
	}
}

func TestTheLastHandoffCounts(t *testing.T) {
	out := "Quoting the format:\n## Handoff\n### Goal\nexample\n\nMy answer.\n## Handoff\n### Goal\nreal\n"
	h, ok := Parse(out)
	if !ok || h.Goal != "real" || !strings.Contains(h.Body, "My answer.") {
		t.Errorf("= %+v", h)
	}
}

func TestMarkdownRoundTrips(t *testing.T) {
	h, _ := Parse(full)
	md := h.Markdown(3)
	for _, want := range []string{"### Goal\n\nMake the store faster.", "### Files touched\n\n- internal/store/store.go", "### Open questions\n\nnone"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %q:\n%s", want, md)
		}
	}
	back, ok := Parse("## Handoff\n" + md)
	if !ok || back.Goal != h.Goal || len(back.Files) != 2 {
		t.Errorf("round trip = %+v", back)
	}
}

func TestTrailingTextEndsTheLastField(t *testing.T) {
	h, ok := Parse("Answer.\n## Handoff\n### Goal\ng\n### Commands run\n- go test ./...\n\n---\n\n## Summary\nAll good.\n")
	if !ok || len(h.Commands) != 1 || h.Commands[0] != "go test ./..." {
		t.Fatalf("commands = %q", h.Commands)
	}
	if !strings.Contains(h.Body, "All good.") {
		t.Errorf("trailing text dropped: body = %q", h.Body)
	}
	h, _ = Parse("## Handoff\n### Goal\ng\n### Commands run\n- go test\n\nLet me know if you want me to proceed.")
	if len(h.Commands) != 1 || !strings.Contains(h.Body, "Let me know") {
		t.Errorf("a closing line is not a command: %q / %q", h.Commands, h.Body)
	}
}

func TestVariantHeadings(t *testing.T) {
	h, ok := Parse("A\n## Handoff\nImportant context.\n### 1. Goal: speed up store\n### Done: read store.go\n**Verified:** ran go test\n### Open Questions / Risks\nrisk!\n### Files touched\n- `a.go` (new)\n1. b.go\n")
	if !ok {
		t.Fatal("not parsed")
	}
	if h.Goal != "speed up store" || h.Done != "read store.go" || h.Verified != "ran go test" || h.Open != "risk!" {
		t.Errorf("fields = %+v", h)
	}
	if len(h.Files) != 2 || h.Files[0] != "a.go (new)" || h.Files[1] != "b.go" {
		t.Errorf("files = %q", h.Files)
	}
	if !strings.Contains(h.Body, "Important context.") {
		t.Errorf("text between Handoff and the first field dropped: %q", h.Body)
	}
}

func TestFencesAreNeverHeadings(t *testing.T) {
	h, _ := Parse("## Handoff\n### Goal\ng\n### Commands run\n```bash\n# files\ngo test ./...\n```\n### Files touched\n- a.go\n")
	if len(h.Commands) != 2 || h.Commands[1] != "go test ./..." || len(h.Files) != 1 {
		t.Errorf("commands %q files %q", h.Commands, h.Files)
	}
	h, ok := Parse("Answer.\n## Handoff\n### Goal\nreal\n### Done\nd\n\nThe form was:\n```\n## Handoff\n### Goal\n```\n")
	if !ok || h.Goal != "real" {
		t.Errorf("an echoed form in a fence won: %+v", h)
	}
	if _, ok := Parse("Plan:\n```sh\n# Goal\n# Done\n# Files\n# Commands\n```\n"); ok {
		t.Error("headings inside a fence made a handoff")
	}
}

func TestAPlanIsNotAHandoff(t *testing.T) {
	plan := "## Goal\nMake it fast\n## Steps\n1. edit store.go\n2. add cache\n## Files\n- store.go\n## Verification\nrun go test\n## Commands\ngo test ./..."
	if h, ok := Parse(plan); ok {
		t.Errorf("a plan parsed as %+v", h)
	}
}

func TestCRLFAndPlaceholder(t *testing.T) {
	h, ok := Parse("x\r\n## Handoff\r\n### Goal\r\ng\r\n### Verified\r\n(what you checked, and how)\r\n")
	if !ok || h.Goal != "g" || h.Verified != "" {
		t.Errorf("= %+v", h)
	}
}

func TestEmpty(t *testing.T) {
	h, _ := Parse("## Handoff\n### Goal\nnone\n### Done\nN/A\n")
	if !h.Empty() {
		t.Errorf("%+v is not empty", h)
	}
}
