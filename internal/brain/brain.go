// Package brain reads an Obsidian vault, the hive's shared memory: notes
// with frontmatter (name, description, type), [[links]] and their
// backlinks, the MEMORY.md indexes Claude Code loads, and what makes the
// vault worse over time. It only reads: a note is written by the app after
// the user confirms a preview of it, never here.
package brain

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Note is one Markdown file in the vault.
type Note struct {
	Path        string    `json:"path"` // relative to the vault, with /
	Name        string    `json:"name"` // the frontmatter name, else the file's stem
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Type        string    `json:"type"` // user, feedback, project, reference, or ""
	Tags        []string  `json:"tags"` // the frontmatter's tags
	Links       []string  `json:"links"`
	Modified    time.Time `json:"modified"`
	Size        int64     `json:"size"`
	body        string
}

// Vault is the notes of one vault.
type Vault struct {
	Root  string
	Notes []*Note
	byRel map[string]*Note
	byKey map[string][]*Note // a link's target: a name or a file's stem, lower case
}

// skipped are Obsidian's own folders.
var skipped = map[string]bool{".obsidian": true, ".trash": true, ".git": true}

const maxNote = 1 << 20 // a note longer than this is read for its start only

// Open reads every note in the vault.
func Open(root string) (*Vault, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	v := &Vault{Root: root, byRel: map[string]*Note{}, byKey: map[string][]*Note{}}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipped[d.Name()] || strings.HasPrefix(d.Name(), ".") && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		// A link is no note: what it points at may be outside the vault.
		if !d.Type().IsRegular() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		n, err := read(p, filepath.ToSlash(rel))
		if err != nil {
			return nil
		}
		v.Notes = append(v.Notes, n)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(v.Notes, func(i, j int) bool { return v.Notes[i].Path < v.Notes[j].Path })
	for _, n := range v.Notes {
		v.byRel[n.Path] = n
		stem := strings.TrimSuffix(path.Base(n.Path), path.Ext(n.Path))
		for _, k := range []string{strings.ToLower(n.Name), strings.ToLower(stem)} {
			if k != "" && !contains(v.byKey[k], n) {
				v.byKey[k] = append(v.byKey[k], n)
			}
		}
	}
	return v, nil
}

func contains(ns []*Note, n *Note) bool {
	for _, x := range ns {
		if x == n {
			return true
		}
	}
	return false
}

var (
	linkRe  = regexp.MustCompile(`\[\[([^\]\|#\n]+)(?:#[^\]\|\n]*)?(?:\|[^\]\n]*)?\]\]`)
	heading = regexp.MustCompile(`(?m)^#\s+(.+)$`)
)

func read(full, rel string) (*Note, error) {
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, _ := f.Stat()
	b := make([]byte, min(st.Size(), maxNote))
	n, _ := io.ReadFull(f, b)
	text := string(b[:n])
	note := &Note{Path: rel, Modified: st.ModTime(), Size: st.Size()}
	body := text
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			front(note, text[4:4+end])
			body = strings.TrimPrefix(text[4+end+4:], "\n")
		}
	}
	note.body = body
	if note.Name == "" {
		note.Name = strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	}
	if m := heading.FindStringSubmatch(body); m != nil {
		note.Title = strings.TrimSpace(m[1])
	} else {
		note.Title = note.Name
	}
	seen := map[string]bool{}
	for _, m := range linkRe.FindAllStringSubmatch(body, -1) {
		t := strings.TrimSpace(m[1])
		if t != "" && !seen[strings.ToLower(t)] {
			seen[strings.ToLower(t)] = true
			note.Links = append(note.Links, t)
		}
	}
	return note, nil
}

// front reads the frontmatter's few fields that matter here: name,
// description, and type (top level, or under metadata:).
// scalar is a one-line YAML value without its quotes: 'it”s' is it's.
func scalar(v string) string {
	switch {
	case len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'':
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	case len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"':
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return v[1 : len(v)-1]
	}
	return v
}

func front(n *Note, fm string) {
	sc := bufio.NewScanner(strings.NewReader(fm))
	inTags := false // under a top-level "tags:", reading its "- item" lines
	for sc.Scan() {
		line := sc.Text()
		if inTags {
			if item, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok {
				n.Tags = append(n.Tags, scalar(strings.TrimSpace(item)))
				continue
			}
			inTags = false
		}
		k, val, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		val = scalar(strings.TrimSpace(val))
		switch strings.TrimSpace(k) {
		case "name":
			if !strings.HasPrefix(line, " ") {
				n.Name = val
			}
		case "description":
			if !strings.HasPrefix(line, " ") {
				n.Description = val
			}
		case "type":
			n.Type = val
		case "tags":
			if strings.HasPrefix(line, " ") {
				break
			}
			switch {
			case val == "":
				inTags = true
			case strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]"):
				for _, t := range strings.Split(val[1:len(val)-1], ",") {
					if t = scalar(strings.TrimSpace(t)); t != "" {
						n.Tags = append(n.Tags, t)
					}
				}
			default:
				n.Tags = append(n.Tags, val)
			}
		}
	}
}

// Note is the note at a path relative to the vault, or nil: never a file
// outside it.
func (v *Vault) Note(rel string) *Note {
	clean := path.Clean(filepath.ToSlash(rel))
	if strings.HasPrefix(clean, "../") || clean == ".." || path.IsAbs(clean) {
		return nil
	}
	return v.byRel[clean]
}

// Resolve is the note a link names: in the same folder first, then any.
func (v *Vault) Resolve(from *Note, link string) *Note {
	cands := v.byKey[strings.ToLower(strings.TrimSuffix(path.Base(link), ".md"))]
	if len(cands) == 0 {
		return nil
	}
	if from != nil {
		for _, c := range cands {
			if path.Dir(c.Path) == path.Dir(from.Path) {
				return c
			}
		}
	}
	return cands[0]
}

// Backlinks are the notes that link to one.
func (v *Vault) Backlinks(rel string) []*Note {
	target := v.Note(rel)
	if target == nil {
		return nil
	}
	var out []*Note
	for _, n := range v.Memories() {
		for _, l := range n.Links {
			if v.Resolve(n, l) == target && n != target {
				out = append(out, n)
				break
			}
		}
	}
	return out
}

// Excerpt is the start of a note's text, for the view.
func (n *Note) Excerpt(max int) string {
	t := strings.TrimSpace(n.body)
	if len(t) <= max {
		return t
	}
	for max > 0 && t[max]&0xC0 == 0x80 {
		max--
	}
	return t[:max] + "…"
}

// Text is a note's text, without its frontmatter.
func (n *Note) Text() string { return n.body }

var wordRe = regexp.MustCompile(`[\p{L}\p{N}_-]+`)

func words(s string) []string { return wordRe.FindAllString(strings.ToLower(s), -1) }

// Search is the notes with every word of q, best first: in the title or
// name, then the description, then the text.
func (v *Vault) Search(q string, limit int) []*Note {
	terms := words(q)
	if len(terms) == 0 {
		return nil
	}
	type hit struct {
		n     *Note
		score int
	}
	var hits []hit
	for _, n := range v.Notes {
		head := strings.ToLower(n.Title + " " + n.Name)
		desc := strings.ToLower(n.Description)
		body := strings.ToLower(n.body)
		score := 0
		all := true
		for _, t := range terms {
			switch {
			case strings.Contains(head, t):
				score += 5
			case strings.Contains(desc, t):
				score += 3
			case strings.Contains(body, t):
				score++
			default:
				all = false
			}
		}
		if all {
			hits = append(hits, hit{n, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	var out []*Note
	for i, h := range hits {
		if i == limit {
			break
		}
		out = append(out, h.n)
	}
	return out
}

// IsMemory is whether a note is a memory, not a page of the vault's own:
// Home.md at the root and anything in a folder whose name starts with "_"
// (Obsidian's templates) are not.
func IsMemory(rel string) bool {
	if rel == "Home.md" {
		return false
	}
	for _, seg := range strings.Split(path.Dir(rel), "/") {
		if strings.HasPrefix(seg, "_") {
			return false
		}
	}
	return true
}
