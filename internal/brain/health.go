package brain

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// Kinds of problem.
const (
	DeadLink         = "dead-link"
	IndexMissingFile = "index-missing-file"
	NotIndexed       = "not-indexed"
	NearDuplicate    = "near-duplicate"
	GoneInRepo       = "gone-in-repo"
	PastDate         = "past-date"
	IndexOverBudget  = "index-over-budget"
	MissingMemoryTag = "missing-memory-tag"
)

// Problem is one thing that makes the vault worse, with what to do. The
// vault is never changed here.
type Problem struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	Text string `json:"text"`
	Fix  string `json:"fix"`
}

// Index is a MEMORY.md, which Claude Code loads into every session in its
// project: what it costs, in lines and an estimate of tokens.
type Index struct {
	Path   string `json:"path"`
	Lines  int    `json:"lines"`
	Bytes  int64  `json:"bytes"`
	Tokens int    `json:"tokens"` // about 4 bytes a token
}

var (
	indexLine = regexp.MustCompile(`\]\(([^)\s]+?\.md)(?:#[^)\s]*)?\)`)
	backticks = regexp.MustCompile("`([^`\\s]+)`")
	// The markers are capitals, as whole words: "interactive" or "next week"
	// is no marker.
	dated = regexp.MustCompile(`(?:\b(?:ACTIVE|NEXT|TIME-BOXED|TODO|AGENDA)\b|⏰)[^\n]*?(\d{4}-\d{2}-\d{2})|(\d{4}-\d{2}-\d{2})[^\n]*?(?:\b(?:ACTIVE|NEXT|TIME-BOXED)\b|⏰)`)
)

// Indexes are the vault's MEMORY.md files.
func (v *Vault) Indexes() []Index {
	var out []Index
	for _, n := range v.Notes {
		if path.Base(n.Path) != "MEMORY.md" || !IsMemory(n.Path) {
			continue
		}
		lines := 0
		for _, l := range strings.Split(n.body, "\n") {
			if strings.TrimSpace(l) != "" {
				lines++
			}
		}
		out = append(out, Index{Path: n.Path, Lines: lines, Bytes: n.Size, Tokens: int((n.Size + 3) / 4)})
	}
	return out
}

// Health is what makes the vault worse: dead links, MEMORY.md lines with
// no file and files missing from it, near-duplicate notes, paths a note
// names that are gone from its repository, and dated ACTIVE or NEXT notes
// long past. repos maps a project folder (relative to the vault) to the
// repository it is about.
func (v *Vault) Health(repos map[string]string, now time.Time) []Problem {
	var out []Problem
	seen := map[Problem]bool{}
	add := func(kind, p, text, fix string) {
		pr := Problem{kind, p, text, fix}
		if !seen[pr] { // a path named twice is one problem
			seen[pr] = true
			out = append(out, pr)
		}
	}
	notes := v.Memories()
	for _, n := range notes {
		for _, l := range n.Links {
			if v.Resolve(n, l) == nil {
				add(DeadLink, n.Path, fmt.Sprintf("links to [[%s]], which is no note", l), "Write the note, or change the link to one that exists.")
			}
		}
	}
	// MEMORY.md against its folder.
	for _, idx := range v.Indexes() {
		n := v.byRel[idx.Path]
		dir := path.Dir(idx.Path)
		listed := map[string]bool{}
		for _, l := range n.Links { // a line can name its note as [[name]] too
			if t := v.Resolve(n, l); t != nil {
				listed[t.Path] = true
			}
		}
		for _, m := range indexLine.FindAllStringSubmatch(n.body, -1) {
			file := m[1]
			if u, err := url.PathUnescape(file); err == nil {
				file = u
			}
			target := path.Join(dir, file)
			listed[target] = true
			if v.byRel[target] == nil {
				add(IndexMissingFile, idx.Path, fmt.Sprintf("lists %s, which is not there", m[1]), "Take the line out, or bring the note back.")
			}
		}
		fix := "Add a line for it to MEMORY.md, or move it out of the folder."
		if text, err := os.ReadFile(filepath.Join(v.Root, filepath.FromSlash(idx.Path))); err == nil && !IndexHasRoom(string(text), "") {
			fix = "Tidy MEMORY.md first, merging or moving notes: it is at its budget, so a line added would not be loaded."
		}
		for _, other := range notes {
			if path.Dir(other.Path) == dir && other.Path != idx.Path && !listed[other.Path] {
				add(NotIndexed, other.Path, "is not in "+path.Join(dir, "MEMORY.md")+", so a session never learns it is there", fix)
			}
		}
	}
	// Near duplicates, by the words of their descriptions (or titles).
	for i, a := range notes {
		for _, b := range notes[i+1:] {
			if path.Base(a.Path) == "MEMORY.md" || path.Base(b.Path) == "MEMORY.md" {
				continue
			}
			if jaccard(words(a.Description+" "+a.Title), words(b.Description+" "+b.Title)) >= 0.75 {
				add(NearDuplicate, b.Path, fmt.Sprintf("says nearly what %s (%s) says", a.Name, a.Path), "Merge the two into one note, and link the other name to it.")
			}
		}
	}
	// Paths a note names that are gone from the repository it is about.
	for folder, repo := range repos {
		for _, n := range notes {
			if !strings.HasPrefix(n.Path, folder+"/") {
				continue
			}
			for _, m := range backticks.FindAllStringSubmatch(n.body, -1) {
				p := strings.TrimSuffix(m[1], ":")
				if !strings.Contains(p, "/") || !strings.Contains(path.Base(p), ".") || strings.Contains(p, "://") || strings.HasPrefix(p, "~") || filepath.IsAbs(p) {
					continue
				}
				if _, err := os.Stat(filepath.Join(repo, filepath.FromSlash(p))); err != nil {
					add(GoneInRepo, n.Path, fmt.Sprintf("names %s, which is gone from %s", p, repo), "Update the note to where it is now, or take it out.")
				}
			}
		}
	}
	// Dated ACTIVE or NEXT lines whose date has passed.
	y, mo, d := now.Local().Date()
	day := time.Date(y, mo, d, 0, 0, 0, 0, time.UTC) // today, in my day, as the dates are written
	for _, n := range notes {
		for _, m := range dated.FindAllStringSubmatch(n.body, -1) {
			d := m[1]
			if d == "" {
				d = m[2]
			}
			if t, err := time.Parse("2006-01-02", d); err == nil && t.Before(day) {
				add(PastDate, n.Path, fmt.Sprintf("is marked current for %s, %d days ago", d, int(day.Sub(t).Hours()/24)), "Mark it done, or move its date: a note that says ACTIVE is read as current.")
				break
			}
		}
	}
	// MEMORY.md files near or past what Claude Code loads of them.
	for _, n := range notes {
		if path.Base(n.Path) != "MEMORY.md" {
			continue
		}
		text := n.body // an index has no frontmatter; with one, Claude reads the whole file
		if b, err := os.ReadFile(filepath.Join(v.Root, filepath.FromSlash(n.Path))); err == nil {
			text = string(b)
		}
		l, b := IndexSize(text)
		size := fmt.Sprintf("is at %d lines / %.1f KB", l, float64(b)/1000)
		switch {
		case l > IndexLoadLines || b > IndexLoadBytes:
			add(IndexOverBudget, n.Path, size+fmt.Sprintf(", truncated: Claude does not load the end (past %d lines / %d KB)", IndexLoadLines, IndexLoadBytes/1000), "Tidy it: merge or move notes.")
		case !IndexHasRoom(text, ""):
			add(IndexOverBudget, n.Path, size+fmt.Sprintf(", at or over the budget of %d lines / %d KB: the sweep adds no more lines to it", IndexBudgetLines, IndexBudgetBytes/1000), "Tidy it: merge or move notes.")
		}
	}
	// Notes the vault's home page does not list as memories.
	for _, n := range notes {
		if path.Base(n.Path) != "MEMORY.md" && !slices.Contains(n.Tags, "memory") {
			add(MissingMemoryTag, n.Path, "has no memory tag in its frontmatter, so the vault's home page does not list it", "Add memory to its tags.")
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Path < out[j].Path
	})
	return out
}

func jaccard(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	sa, sb := map[string]bool{}, map[string]bool{}
	for _, w := range a {
		sa[w] = true
	}
	for _, w := range b {
		sb[w] = true
	}
	in := 0
	for w := range sa {
		if sb[w] {
			in++
		}
	}
	return float64(in) / float64(len(sa)+len(sb)-in)
}

// What of a MEMORY.md Claude Code loads, and the budget the vault keeps
// its indexes to, below that, so a line added never falls off the end.
const (
	IndexLoadLines   = 200
	IndexLoadBytes   = 25_000
	IndexBudgetLines = 150
	IndexBudgetBytes = 22_000
)

// IndexSize is a MEMORY.md's size as Claude Code counts it: lines, blank
// ones too, and bytes.
func IndexSize(text string) (lines, bytes int) {
	lines = strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines, len(text)
}

// IndexHasRoom is whether line can go at the end of a MEMORY.md and leave
// it within the budget.
func IndexHasRoom(text, line string) bool {
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	l, b := IndexSize(text + line + "\n")
	return l <= IndexBudgetLines && b <= IndexBudgetBytes
}

// Memories are the vault's notes that are memories (see IsMemory).
func (v *Vault) Memories() []*Note {
	var out []*Note
	for _, n := range v.Notes {
		if IsMemory(n.Path) {
			out = append(out, n)
		}
	}
	return out
}
