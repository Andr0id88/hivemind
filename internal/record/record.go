// Package record is each agent's track record: how its tasks ended (merged
// or discarded), by kind of work and language. The router weighs it next to
// quota once there is enough of it.
package record

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/tasks"
)

// Min is how many ended tasks of a kind an agent needs before its record
// counts: fewer is chance.
const Min = 5

// Kinds are told apart by the words of the prompt's first lines, in their
// own case and endings ("Fixed", "refactoring", "gjennomgå"): first by the
// verb it opens with, then by any word in it.
var opens = []struct {
	kind  string
	words []string
}{
	{"test", []string{"write tests", "add tests", "add a test", "test", "tests", "cover", "skriv tester"}},
	{"fix", []string{"fix", "fixed", "fixing", "fixes", "bugfix", "hotfix", "debug", "repair", "resolve", "address", "fiks", "rett", "reparer"}},
	{"refactor", []string{"refactor", "refactoring", "restructure", "clean up", "cleanup", "rename", "simplify", "extract", "move", "rydd", "omstrukturer"}},
	{"docs", []string{"document", "write docs", "update the readme", "update readme", "dokumenter"}},
	{"review", []string{"review", "reviewing", "audit", "look over", "gjennomgå", "se over"}},
	{"feature", []string{"add", "implement", "support", "build", "create", "introduce", "make", "allow", "lag", "legg til", "innfør"}},
}

var mentions = []struct {
	kind  string
	words []string
}{
	{"fix", []string{"fix", "fixed", "fixes", "bug", "bugs", "broken", "crash", "crashes", "fails", "failing", "failure", "regression", "flaky", "feil", "feilen"}},
	{"test", []string{"test", "tests", "testing", "coverage", "fixtures", "tester"}},
	{"refactor", []string{"refactor", "refactoring", "cleanup"}},
	{"docs", []string{"docs", "documentation", "readme", "changelog", "dokumentasjon"}},
	{"review", []string{"review", "audit"}},
	{"feature", []string{"feature", "new", "funksjon"}},
}

var word = regexp.MustCompile(`[\p{L}\p{N}]+`)

// words are a line's words, lower case.
func words(line string) []string { return word.FindAllString(strings.ToLower(line), -1) }

// startsWith is whether ws begins with the phrase's words.
func startsWith(ws []string, phrase string) bool {
	p := strings.Fields(phrase)
	if len(ws) < len(p) {
		return false
	}
	for i := range p {
		if ws[i] != p[i] {
			return false
		}
	}
	return true
}

// Kind is the kind of work a prompt asks for: fix, feature, review,
// refactor, test, docs, or other. A preamble ("Issue #28: …", "Work this
// issue.") is read past: up to three lines.
func Kind(prompt string) string {
	var lines [][]string
	for _, l := range strings.Split(prompt, "\n") {
		if ws := words(l); len(ws) > 0 {
			lines = append(lines, ws)
		}
		if len(lines) == 3 {
			break
		}
	}
	for _, ws := range lines {
		// "Issue 28:" and the like open a title: the words after it.
		if len(ws) > 2 && (ws[0] == "issue" || ws[0] == "task" || ws[0] == "oppgave") {
			ws = ws[2:]
		}
		for _, o := range opens {
			for _, w := range o.words {
				if startsWith(ws, w) {
					return o.kind
				}
			}
		}
	}
	for _, m := range mentions {
		for _, ws := range lines {
			for _, w := range ws {
				for _, k := range m.words {
					if w == k {
						return m.kind
					}
				}
			}
		}
	}
	return "other"
}

// Outcome is one ended task. Lang is the work's language (the repository's
// when it started); Langs those of the files it changed, for tasks from
// before Lang was kept.
type Outcome struct {
	Agent  string    `json:"agent"`
	Kind   string    `json:"kind"`
	Lang   string    `json:"lang"`
	Langs  []string  `json:"langs"`
	Merged bool      `json:"merged"`
	At     time.Time `json:"at"`
}

func (o Outcome) in(lang string) bool {
	if lang == "" {
		return true
	}
	if o.Lang != "" {
		return o.Lang == lang
	}
	return contains(o.Langs, lang)
}

// lang is the language an outcome is listed under.
func (o Outcome) lang() string {
	if o.Lang != "" {
		return o.Lang
	}
	if len(o.Langs) > 0 {
		return o.Langs[0]
	}
	return ""
}

// Record is the outcomes since a reset.
type Record struct {
	Since    time.Time `json:"since"`
	Outcomes []Outcome `json:"outcomes"`
}

// FromTasks is the record of the tasks that ended after since.
func FromTasks(ts []tasks.Task, since time.Time) Record {
	r := Record{Since: since}
	for _, t := range ts {
		if t.State != tasks.Merged && t.State != tasks.Discarded {
			continue
		}
		if !since.IsZero() && !t.Ended.After(since) {
			continue
		}
		p := t.Prompt
		if p == "" {
			p = t.Title
		}
		r.Outcomes = append(r.Outcomes, Outcome{Agent: t.Agent, Kind: Kind(p), Lang: t.Lang, Langs: t.Langs, Merged: t.State == tasks.Merged, At: t.Ended})
	}
	return r
}

// For is how many of an agent's tasks of a kind (in a language, "" for any)
// were merged, of how many that ended.
func (r Record) For(agent, kind, lang string) (merged, total int) {
	for _, o := range r.Outcomes {
		if o.Agent != agent || o.Kind != kind || !o.in(lang) {
			continue
		}
		total++
		if o.Merged {
			merged++
		}
	}
	return merged, total
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

// Describe says a record in words: "8 of 9 Go fix tasks merged".
func Describe(merged, total int, kind, lang string) string {
	what := kind
	if lang != "" {
		what = lang + " " + kind
	}
	return fmt.Sprintf("%d of %d %s tasks merged", merged, total, what)
}

// Row is one agent's record for one kind of work, in one language or in
// any (Lang ""), with the same counts the router quotes.
type Row struct {
	Agent   string `json:"agent"`
	Kind    string `json:"kind"`
	Lang    string `json:"lang"`
	Merged  int    `json:"merged"`
	Total   int    `json:"total"`
	Counted bool   `json:"counted"` // enough of it for the router to weigh
}

// Rows are the record as the router reads it: per agent and kind (not
// "other", which it never weighs), every language and any language.
func (r Record) Rows() []Row {
	type key struct{ agent, kind, lang string }
	seen := map[key]bool{}
	var keys []key
	for _, o := range r.Outcomes {
		if o.Kind == "other" {
			continue
		}
		for _, k := range []key{{o.Agent, o.Kind, ""}, {o.Agent, o.Kind, o.lang()}} {
			if k.lang == "" && k != (key{o.Agent, o.Kind, ""}) {
				continue
			}
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	out := make([]Row, 0, len(keys))
	for _, k := range keys {
		m, n := r.For(k.agent, k.kind, k.lang)
		out = append(out, Row{Agent: k.agent, Kind: k.kind, Lang: k.lang, Merged: m, Total: n, Counted: n >= Min})
	}
	return out
}

// RepoLang is the repository's main language (see tasks.RepoLang).
func RepoLang(dir string) string { return tasks.RepoLang(dir) }
