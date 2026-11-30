// Package handoff is the fixed form one agent hands its work to the next
// in: what the goal was, what was done, what was verified and how, what is
// still open, and which files and commands were touched. An agent that
// ignores the form leaves free text, which is handed on as it is.
package handoff

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Handoff is one parsed handoff.
type Handoff struct {
	Body     string   `json:"body"` // the answer itself, before the handoff
	Goal     string   `json:"goal"`
	Done     string   `json:"done"`
	Verified string   `json:"verified"`
	Open     string   `json:"open"`
	Files    []string `json:"files"`
	Commands []string `json:"commands"`
}

// Ask ends a step's prompt: the form to answer in.
const Ask = `End your answer with a handoff for the next agent, in exactly this form. Under each heading write one or more lines, or "none"; ` +
	`under Verified say what you checked and how; list one file or command per line.

## Handoff
### Goal
### Done
### Verified
### Open questions
### Files touched
### Commands run`

type field int

const (
	goal field = iota
	done
	verified
	open
	files
	commands
	nfields
)

var titles = [nfields]string{"Goal", "Done", "Verified", "Open questions", "Files touched", "Commands run"}

// aliases are the names a field heading may have, longest first so a
// prefix match takes the most specific.
var aliases = []struct {
	name string
	f    field
}{
	{"what was verified and how", verified}, {"what was verified", verified}, {"what was done", done},
	{"open questions", open}, {"files touched", files}, {"files changed", files}, {"commands run", commands},
	{"verification", verified}, {"what i did", done}, {"the goal", goal}, {"commands", commands},
	{"verified", verified}, {"files", files}, {"goal", goal}, {"done", done}, {"open", open},
}

var (
	heading  = regexp.MustCompile(`^#{1,6}\s+(.+?)\s*#*$`)
	bold     = regexp.MustCompile(`^(?:\*\*|__)([^*_]+?)(?:\*\*|__)\s*(.*)$`)
	number   = regexp.MustCompile(`^\d+[.)]\s*`)
	rule     = regexp.MustCompile(`^(?:-{3,}|\*{3,}|_{3,})$`)
	fenceTag = regexp.MustCompile("^(```|~~~)")
	item     = regexp.MustCompile("^(?:[-*+] |\\d+[.)] |`|\\$ )")
)

// placeholder is the old form's hint, which an agent may copy back.
const placeholder = "(what you checked, and how)"

// line is one output line, classified outside code fences.
type line struct {
	text    string
	head    bool   // a markdown heading, or a bold label
	label   bool   // the heading was a bold label
	marker  bool   // the Handoff heading
	f       field  // the field it names, or -1
	rest    string // text after "Goal:" on the heading's own line
	rule    bool
	inFence bool // inside a code fence, or a fence's delimiter
}

// fieldOf is the field a heading's title names, and the text after it.
func fieldOf(t string) (field, string) {
	t = strings.TrimSpace(number.ReplaceAllString(strings.TrimSpace(t), ""))
	head, rest, _ := strings.Cut(t, ":")
	head = strings.ToLower(strings.Trim(head, "*_ "))
	rest = strings.TrimSpace(strings.TrimLeft(rest, "*_ "))
	for _, a := range aliases {
		if head == a.name {
			return a.f, rest
		}
		// "Open questions / risks", "Files touched (new and changed)"
		if r, ok := strings.CutPrefix(head, a.name); ok && r != "" && !isLetter(r[0]) {
			return a.f, rest
		}
	}
	return -1, ""
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= '0' && c <= '9' }

func classify(out string) []line {
	raw := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	ls := make([]line, len(raw))
	inFence := false
	for i, t := range raw {
		l := line{text: t, f: -1}
		tt := strings.TrimSpace(t)
		if fenceTag.MatchString(tt) {
			inFence = !inFence
			l.inFence = true
			ls[i] = l
			continue
		}
		if inFence {
			l.inFence = true
			ls[i] = l
			continue
		}
		var title, after string
		if m := heading.FindStringSubmatch(tt); m != nil {
			l.head, title = true, m[1]
		} else if m := bold.FindStringSubmatch(tt); m != nil {
			l.head, l.label, title, after = true, true, m[1], m[2]
		}
		if l.head {
			if strings.EqualFold(strings.Trim(title, "*_: "), "handoff") {
				l.marker = true
			} else {
				l.f, l.rest = fieldOf(title)
				if l.label {
					l.rest = strings.TrimSpace(strings.TrimLeft(l.rest+" "+after, ": "))
				}
			}
		}
		l.rule = rule.MatchString(tt)
		ls[i] = l
	}
	return ls
}

// Parse reads a handoff from an agent's output. It is false when the
// output has none: no Handoff heading with a field under it, and, without
// that heading, fewer than four field headings ending the output (with
// Done or Open questions among them, so a plan with Goal, Files and
// Verification sections is not taken for one).
func Parse(out string) (Handoff, bool) {
	ls := classify(out)
	start, marked := -1, false
	for i, l := range ls {
		if l.marker {
			start, marked = i, true
		}
	}
	if !marked {
		var seen [nfields]bool
		n := 0
		for i, l := range ls {
			if !l.head || l.label {
				continue
			}
			if l.f < 0 {
				if start >= 0 {
					return Handoff{}, false // a section after the fields: not a handoff block
				}
				continue
			}
			if start < 0 {
				start = i
			}
			if !seen[l.f] {
				seen[l.f] = true
				n++
			}
		}
		if n < 4 || !(seen[done] || seen[open]) {
			return Handoff{}, false
		}
	}
	var text [nfields][]string
	var extra []string // under Handoff before the first field, and after the last
	cur, nseen := field(-1), 0
	// In a bulleted list, a blank line and then a line that is no item is
	// the agent talking again ("Let me know if…"), not a file or command.
	bulleted, blank := false, false
	from := start
	if marked {
		from++
	}
	for _, l := range ls[from:] {
		switch {
		case cur >= 0 && (cur == files || cur == commands) && bulleted && blank && !l.inFence && !l.head && !l.rule &&
			strings.TrimSpace(l.text) != "" && !item.MatchString(strings.TrimSpace(l.text)):
			cur = -1
			extra = append(extra, l.text)
		case l.head && !l.inFence && l.f >= 0:
			cur = l.f
			nseen++
			bulleted, blank = false, false
			if l.rest != "" {
				text[cur] = append(text[cur], l.rest)
			}
		case !l.inFence && !l.label && (l.head || l.rule):
			// An unknown section or a rule ends the handoff's last field.
			cur = -1
			extra = append(extra, l.text)
		case cur >= 0:
			text[cur] = append(text[cur], l.text)
			t := strings.TrimSpace(l.text)
			blank = t == ""
			bulleted = bulleted || item.MatchString(t)
		default:
			extra = append(extra, l.text)
		}
	}
	if nseen == 0 {
		return Handoff{}, false
	}
	body := strings.TrimSpace(strings.Join(texts(ls[:start]), "\n"))
	if x := strings.TrimSpace(strings.Join(extra, "\n")); x != "" {
		body = strings.TrimSpace(body + "\n\n" + x)
	}
	h := Handoff{Body: body}
	h.Goal, h.Done, h.Verified, h.Open = prose(text[goal]), prose(text[done]), prose(text[verified]), prose(text[open])
	h.Files, h.Commands = list(text[files]), list(text[commands])
	return h, true
}

func texts(ls []line) []string {
	out := make([]string, len(ls))
	for i, l := range ls {
		out[i] = l.text
	}
	return out
}

func none(s string) bool {
	s = strings.ToLower(strings.Trim(s, " .*_-"))
	return s == "none" || s == "n/a" || s == "nothing" || s == placeholder
}

// Empty is a handoff with nothing in any field.
func (h Handoff) Empty() bool {
	return h.Goal == "" && h.Done == "" && h.Verified == "" && h.Open == "" && len(h.Files) == 0 && len(h.Commands) == 0
}

func prose(ls []string) string {
	s := strings.TrimSpace(strings.Join(ls, "\n"))
	if none(s) {
		return ""
	}
	return s
}

// list is one item per line: fence lines, bullets, numbers and shell
// prompts gone, and the first `span` unwrapped.
func list(ls []string) []string {
	var out []string
	for _, l := range ls {
		l = strings.TrimSpace(l)
		if fenceTag.MatchString(l) {
			continue
		}
		for _, p := range []string{"- ", "* ", "+ "} {
			l = strings.TrimPrefix(l, p)
		}
		l = strings.TrimPrefix(number.ReplaceAllString(l, ""), "$ ")
		if strings.HasPrefix(l, "`") {
			if end := strings.Index(l[1:], "`"); end >= 0 {
				l = l[1:end+1] + l[end+2:]
			}
		}
		l = strings.TrimSpace(l)
		if l == "" || none(l) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// field caps: one long section never pushes the rest out of a prompt.
const (
	maxField = 4 << 10
	maxItems = 50
)

func capText(s string) string {
	if len(s) <= maxField {
		return s
	}
	n := maxField
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n] + " […]"
}

// Markdown is the handoff's fields as sections at the given heading level
// (3 is ###), each field capped.
func (h Handoff) Markdown(level int) string {
	hashes := strings.Repeat("#", level)
	var b strings.Builder
	sec := func(t, s string) {
		if s == "" {
			s = "none"
		}
		b.WriteString(hashes + " " + t + "\n\n" + s + "\n\n")
	}
	items := func(xs []string) string {
		if len(xs) == 0 {
			return ""
		}
		more := ""
		if len(xs) > maxItems {
			more = fmt.Sprintf("\n- … and %d more", len(xs)-maxItems)
			xs = xs[:maxItems]
		}
		for i := range xs {
			xs[i] = capText(xs[i])
		}
		return "- " + strings.Join(xs, "\n- ") + more
	}
	sec(titles[goal], capText(h.Goal))
	sec(titles[done], capText(h.Done))
	sec(titles[verified], capText(h.Verified))
	sec(titles[open], capText(h.Open))
	sec(titles[files], items(slices.Clone(h.Files)))
	sec(titles[commands], items(slices.Clone(h.Commands)))
	return strings.TrimSpace(b.String())
}
