package prompts

import (
	"fmt"
	"strings"
)

const (
	TargetPaste = "paste"
	TargetPane  = "pane"
	TargetTask  = "task"
	TargetBoard = "board"
)

// Stamp is a file as it was read; a write over it must find it unchanged.
type Stamp struct {
	ModTime int64 `json:"modTime"` // microseconds: a JavaScript number holds it exactly
	Size    int64 `json:"size"`
}

// Prompt is one saved prompt. ID is the file name without .md. Broken says
// why the file could not be read as a prompt; it is listed anyway.
type Prompt struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Target string  `json:"target"`
	Agent  string  `json:"agent"`
	Text   string  `json:"text"`
	Blanks []Blank `json:"blanks"`
	Broken string  `json:"broken"`
	Stamp  Stamp   `json:"stamp"`
}

func validTarget(t string) string {
	switch t {
	case TargetPane, TargetTask, TargetBoard:
		return t
	}
	return TargetPaste
}

// Parse reads a prompt file. It does not fail: a file it cannot read as a
// prompt comes back with Broken set, so the window can say what is wrong.
func Parse(id string, b []byte) Prompt {
	p := Prompt{ID: id, Name: id, Target: TargetPaste, Blanks: []Blank{}}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		head, body, found := strings.Cut(rest, "\n---\n")
		if !found {
			if h, ok := strings.CutSuffix(rest, "\n---"); ok {
				head, body, found = h, "", true
			}
		}
		if !found {
			p.Broken = "the front matter has no closing ---"
			return p
		}
		for i, line := range strings.Split(head, "\n") {
			if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				p.Broken = fmt.Sprintf("front matter line %d is not key: value", i+2)
				return p
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "name":
				if v == "" {
					p.Broken = "name is empty"
					return p
				}
				p.Name = v
			case "target":
				p.Target = validTarget(v)
			case "agent":
				p.Agent = v
			}
		}
		s = body
	}
	p.Text = strings.Trim(s, "\n")
	p.Blanks = Blanks(p.Text)
	return p
}

// Render is the file for p.
func Render(p Prompt) []byte {
	var b strings.Builder
	b.WriteString("---\nname: " + oneLine(p.Name) + "\ntarget: " + validTarget(p.Target) + "\n")
	if a := oneLine(p.Agent); a != "" {
		b.WriteString("agent: " + a + "\n")
	}
	b.WriteString("---\n" + strings.Trim(p.Text, "\n") + "\n")
	return []byte(b.String())
}

func oneLine(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\n", " ")) }
