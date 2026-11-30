package sweep

import (
	"fmt"
	"path"
	"strings"
	"time"
)

func quoted(s string) string {
	return "'" + strings.ReplaceAll(strings.Join(strings.Fields(s), " "), "'", "''") + "'"
}

// UpdateBody is a candidate's text as the body of a note: the body, then
// the Why and How lines in the vault's form.
func UpdateBody(c *Candidate) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(c.Body) + "\n")
	if c.Why != "" {
		fmt.Fprintf(&b, "\n**Why:** %s\n", strings.TrimSpace(c.Why))
	}
	if c.How != "" {
		fmt.Fprintf(&b, "\n**How to apply:** %s\n", strings.TrimSpace(c.How))
	}
	return b.String()
}

// AppendBody is a converted candidate's text as the body of its target:
// the target's body as it is, a blank line, then the candidate's. The
// update then only adds lines.
func AppendBody(existing string, c *Candidate) string {
	// The blank line under the frontmatter is the frontmatter's
	// (PreviewUpdate keeps it there).
	existing = strings.TrimLeft(strings.TrimRight(existing, " \t\n"), "\n")
	if existing == "" {
		return UpdateBody(c)
	}
	return existing + "\n\n" + UpdateBody(c)
}

// NoteText is a candidate as a new note in the vault's own form; the tags
// list is what the vault's Dataview home page reads.
func NoteText(c *Candidate, day time.Time, related []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\ntags:\n- memory\n", c.Slug, quoted(c.Description))
	if c.Topic != "" {
		fmt.Fprintf(&b, "- %s\n", quoted(c.Topic))
	}
	fmt.Fprintf(&b, "metadata:\n  node_type: memory\n  type: %s\n", c.Type)
	if c.Topic != "" {
		fmt.Fprintf(&b, "  topic: %s\n", quoted(c.Topic))
	}
	fmt.Fprintf(&b, "  originSessionId: %s\n  created: '%s'\n---\n\n", c.Session, day.Format("2006-01-02"))
	b.WriteString(UpdateBody(c))
	if len(related) > 0 {
		b.WriteString("\nRelated: ")
		for i, r := range related {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("[[" + r + "]]")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// NotePath is where a candidate's note goes in the vault.
func NotePath(c *Candidate) string { return path.Join(c.Folder, c.Slug+".md") }
