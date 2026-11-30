package sweep

import (
	"strings"
	"testing"
	"time"
)

func TestNoteText(t *testing.T) {
	c := &Candidate{Session: "0123abcd-0000-0000-0000-000000000000", Slug: "rerun-ci", Type: "feedback", Topic: "ci",
		Folder: "projects/repo-x", Description: "Rerun: CI races", Body: "Rerun the failed job.", Why: "It is a race.", How: "Tag on green."}
	got := NoteText(c, time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC), []string{"flaky"})
	for _, want := range []string{"---\nname: rerun-ci\n", "description: 'Rerun: CI races'\n", "tags:\n- memory\n- 'ci'\n", "  topic: 'ci'\n",
		"  node_type: memory\n", "  type: feedback\n", "  originSessionId: 0123abcd-0000-0000-0000-000000000000\n",
		"  created: '2026-10-07'\n", "Rerun the failed job.\n\n**Why:** It is a race.\n\n**How to apply:** Tag on green.\n", "[[flaky]]"} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q in\n%s", want, got)
		}
	}
	if NotePath(c) != "projects/repo-x/rerun-ci.md" || NotePath(&Candidate{Slug: "a"}) != "a.md" {
		t.Fatal("NotePath")
	}
}

// A converted candidate adds to the note: its body as it is, a blank line,
// then the new fact.
func TestAppendBody(t *testing.T) {
	c := &Candidate{Body: "New fact.", Why: "w"}
	if got := AppendBody("Old line.\n\nMore.\n\n", c); got != "Old line.\n\nMore.\n\nNew fact.\n\n**Why:** w\n" {
		t.Fatalf("%q", got)
	}
	if got := AppendBody("", c); got != UpdateBody(c) {
		t.Fatalf("%q", got)
	}
}

func TestUpdateBody(t *testing.T) {
	if b := UpdateBody(&Candidate{Body: "x", Why: "y"}); !strings.Contains(b, "**Why:** y") {
		t.Fatalf("%q", b)
	}
}
