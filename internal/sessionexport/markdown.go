// Package sessionexport renders a local, reviewable snapshot of one session.
package sessionexport

import (
	"fmt"
	"html"
	"slices"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/commands"
)

type Entry struct {
	At              time.Time
	Kind, Text      string
	Exit            *int
	Failed, Blocked bool
	Tool            string
}
type Session struct {
	Agent, ID, Title, Project string
	Entries                   []Entry
	Notes                     []string
}
type Preview struct {
	Markdown string `json:"markdown"`
	Masked   int    `json:"masked"`
}

// Render never emits raw session text outside a fenced block. Tool outputs
// are HTML escaped inside details so their content cannot close the fold.
func Render(s Session) (Preview, error) {
	var b strings.Builder
	b.WriteString("# Session export\n\n")
	field := func(name, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%s:\n\n%s\n", name, fence(commands.MaskForSharing(value)))
		}
	}
	field("Agent", s.Agent)
	field("Session", s.ID)
	field("Title", s.Title)
	field("Project", s.Project)
	b.WriteString("Masked spots are marked `[MASKED]`. Review before sharing. Full available prompt, final-answer, command and textual tool-output content is read from the session transcript. Private reasoning is excluded.\n\n")
	for _, n := range s.Notes {
		field("Export note", n)
	}
	slices.SortStableFunc(s.Entries, func(a, b Entry) int { return a.At.Compare(b.At) })
	for _, e := range s.Entries {
		if b.Len() > 8<<20 {
			return Preview{}, fmt.Errorf("session export exceeds 8 MiB; select a smaller session")
		}
		label := e.Kind
		switch e.Kind {
		case "prompt":
			label = "Prompt"
		case "answer":
			label = "Assistant message"
		case "command":
			label = "Command"
		case "tool":
			label = "Tool output"
		}
		fmt.Fprintf(&b, "## %s · %s\n\n", label, e.At.UTC().Format(time.RFC3339))
		if e.Kind == "command" {
			status := "Exit status unavailable"
			if e.Blocked {
				status = "Blocked before execution"
			} else if e.Exit != nil {
				status = fmt.Sprintf("Exit code: %d", *e.Exit)
			} else if e.Failed {
				status = "Failed; exit code unavailable"
			}
			b.WriteString(status + "\n\n")
		}
		text := commands.MaskForSharing(e.Text)
		if e.Kind == "tool" {
			fmt.Fprintf(&b, "<details>\n<summary>%s%s</summary>\n<pre>%s</pre>\n</details>\n\n", html.EscapeString(commands.MaskForSharing(e.Tool)), map[bool]string{true: " (failed)"}[e.Failed], html.EscapeString(text))
		} else {
			b.WriteString(fence(text) + "\n")
		}
	}
	if b.Len() > 8<<20 {
		return Preview{}, fmt.Errorf("session export exceeds 8 MiB; select a smaller session")
	}
	out := b.String()
	// Exclude the explanatory marker above from the count.
	return Preview{Markdown: out, Masked: strings.Count(out, commands.SharingMarker) - 1}, nil
}
func fence(s string) string {
	n, run := 3, 0
	for _, r := range s {
		if r == '`' {
			run++
			if run >= n {
				n = run + 1
			}
		} else {
			run = 0
		}
	}
	f := strings.Repeat("`", n)
	return f + "text\n" + s + "\n" + f + "\n"
}
