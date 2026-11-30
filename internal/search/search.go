// Package search is the prompt search behind Ctrl F: fzf's extended syntax
// over every prompt, title and project, held in memory.
//
// A query is space-separated terms that must all match. A plain term is fuzzy
// (its letters in order, not necessarily together); 'term is an exact
// substring, ^term a prefix, !term excludes. Smart case: a term with an upper
// case letter matches case, otherwise case is ignored. Equal scores go to the
// newer prompt, as fzf's history scheme does.
package search

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Item is one searchable prompt.
type Item struct {
	Agent, Session, Project, Title, Text string
	Kind, Prompt                         string
	At                                   time.Time
}

// Hit is a matching item and its score.
type Hit struct {
	Item  Item
	Score int
}

// Index holds the items, newest first.
type Index struct {
	items []Item
	hay   []string // text, title and project name, for matching
	lower []string
}

// New indexes items, which must be newest first.
func New(items []Item) *Index {
	ix := &Index{items: items, hay: make([]string, len(items)), lower: make([]string, len(items))}
	for i, it := range items {
		h := it.Text + "\n" + it.Title + "\n" + filepath.Base(it.Project)
		ix.hay[i] = h
		ix.lower[i] = strings.ToLower(h)
	}
	return ix
}

func (ix *Index) Len() int { return len(ix.items) }

type kind int

const (
	fuzzy kind = iota
	exact
	prefix
)

type term struct {
	text   string
	kind   kind
	negate bool
	cased  bool
}

func parse(q string) []term {
	var out []term
	for _, f := range strings.Fields(q) {
		t := term{}
		if strings.HasPrefix(f, "!") {
			t.negate, f = true, f[1:]
			t.kind = exact // fzf: a negated term is an exact match
		}
		switch {
		case strings.HasPrefix(f, "'"):
			t.kind, f = exact, f[1:]
		case strings.HasPrefix(f, "^"):
			t.kind, f = prefix, f[1:]
		}
		if f == "" {
			continue
		}
		t.cased = strings.IndexFunc(f, unicode.IsUpper) >= 0
		if !t.cased {
			f = strings.ToLower(f)
		}
		t.text = f
		out = append(out, t)
	}
	return out
}

// Search returns up to limit hits, best first.
func (ix *Index) Search(q string, limit int) []Hit {
	return ix.SearchWhere(q, limit, nil)
}

// SearchWhere filters before ranking and limiting, so scoped results are complete.
func (ix *Index) SearchWhere(q string, limit int, include func(Item) bool) []Hit {
	terms := parse(q)
	var hits []Hit
	for i := range ix.items {
		if include != nil && !include(ix.items[i]) {
			continue
		}
		score, ok := 0, true
		for _, t := range terms {
			hay := ix.lower[i]
			if t.cased {
				hay = ix.hay[i]
			}
			s, m := match(t, hay)
			if m == t.negate {
				ok = false
				break
			}
			score += s
		}
		if ok {
			hits = append(hits, Hit{Item: ix.items[i], Score: score})
		}
	}
	// Stable: items are newest first, so equal scores keep recency order.
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].Score > hits[b].Score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func match(t term, hay string) (int, bool) {
	switch t.kind {
	case exact:
		i := strings.Index(hay, t.text)
		if i < 0 {
			return 0, false
		}
		return scoreSpan(hay, t.text, i, i+len(t.text)), true
	case prefix:
		// The prompt's start, not the title's or the project's.
		if !strings.HasPrefix(hay, t.text) {
			return 0, false
		}
		return scoreSpan(hay, t.text, 0, len(t.text)), true
	}
	start, end, ok := compactSpan(hay, t.text, maxSpread(len(t.text)))
	if !ok {
		return 0, false
	}
	return scoreSpan(hay, t.text, start, end), true
}

// compactSpan finds the first place the pattern's letters occur in order
// within limit bytes. Each start is the pattern's first letter and each look
// ahead is bounded, so the cost is linear in the text: a spread-out first
// match does not hide a compact one later.
func compactSpan(hay, pat string, limit int) (int, int, bool) {
	for i := 0; i+len(pat) <= len(hay); i++ {
		if hay[i] != pat[0] {
			continue
		}
		pi, stop := 1, min(len(hay), i+limit)
		j := i + 1
		for ; j < stop && pi < len(pat); j++ {
			if hay[j] == pat[pi] {
				pi++
			}
		}
		if pi == len(pat) {
			// Tighten from the end, as fzf does.
			s, e, _ := fuzzySpan(hay[i:j], pat)
			return i + s, i + e, true
		}
	}
	return 0, 0, false
}

// maxSpread bounds how far a fuzzy term's letters may be spread. fzf does
// without one because it matches lines; prompts are paragraphs, where almost
// any short word's letters occur in order somewhere.
func maxSpread(n int) int {
	return max(3*n, n+6)
}

// fuzzySpan finds the pattern's letters in order: forward to the first place
// the whole pattern fits, then backward from there to the latest start, which
// gives the tightest span ending at that point (fzf's v1 algorithm).
func fuzzySpan(hay, pat string) (int, int, bool) {
	if len(pat) == 1 {
		i := strings.IndexByte(hay, pat[0])
		return i, i + 1, i >= 0
	}
	pi, end := 0, -1
	for i := 0; i < len(hay); i++ {
		if hay[i] == pat[pi] {
			pi++
			if pi == len(pat) {
				end = i + 1
				break
			}
		}
	}
	if end < 0 {
		return 0, 0, false
	}
	pi = len(pat) - 1
	start := end - 1
	for i := end - 1; i >= 0; i-- {
		if hay[i] == pat[pi] {
			pi--
			if pi < 0 {
				start = i
				break
			}
		}
	}
	return start, end, true
}

// Weights after fzf's: opening a gap costs more than extending one, and a
// run of adjacent letters is worth more than letters that each start a word,
// so "run the test" beats "t e s t" for "test".
const (
	scoreChar     = 16
	bonusBoundary = 8 // the term's first letter at a word start
	bonusLater    = 2 // a later letter at a word start
	bonusRun      = 8
	penaltyOpen   = 3
	penaltyExtend = 1
)

func scoreSpan(hay, pat string, start, end int) int {
	score, pi, prev := 0, 0, -2
	inGap := false
	for i := start; i < end && pi < len(pat); i++ {
		if hay[i] != pat[pi] {
			if inGap {
				score -= penaltyExtend
			} else {
				score -= penaltyOpen
				inGap = true
			}
			continue
		}
		inGap = false
		score += scoreChar
		if i == 0 || !isWord(hay[i-1]) {
			if pi == 0 {
				score += bonusBoundary
			} else {
				score += bonusLater
			}
		}
		if prev == i-1 {
			score += bonusRun
		}
		prev = i
		pi++
	}
	return score
}

func isWord(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b >= 0x80
}
