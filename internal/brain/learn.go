package brain

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/corrections"
	"github.com/Andr0id88/hivemind/internal/store"
)

// Candidate is a note proposed from what another agent's session taught:
// a correction I made to Codex or Copilot, written in the vault's own form.
type Candidate struct {
	ID      string   `json:"id"`
	Agent   string   `json:"agent"`
	Session string   `json:"session"`
	Project string   `json:"project"`
	Excerpt string   `json:"excerpt"`
	Path    string   `json:"path"` // where it would go, relative to the vault
	Text    string   `json:"text"` // the note
	Related []string `json:"related"`
	at      time.Time
}

const inbox = "inbox" // where a note goes whose project has no folder

var slugWord = regexp.MustCompile(`[a-z0-9]+`)

// slug is a note's file name from its rule's first words.
func slug(s string) string {
	// An apostrophe joins its word: "don't" is "dont", not "don-t".
	s = strings.NewReplacer("'", "", "’", "").Replace(strings.ToLower(s))
	ws := slugWord.FindAllString(s, -1)
	if len(ws) > 6 {
		ws = ws[:6]
	}
	if len(ws) == 0 {
		return "note"
	}
	return strings.Join(ws, "-")
}

// Candidates are the notes the Codex and Copilot sessions suggest, newest
// first: each correction I made to them, as a feedback note for the
// project folder of its directory (or the inbox), with links to the notes
// it is near. dismissed holds the ids I turned down.
func (v *Vault) Candidates(prompts []store.PromptRow, maps []Mapping, dismissed map[string]bool) []Candidate {
	var theirs []store.PromptRow
	for _, p := range prompts {
		if p.Agent == "codex" || p.Agent == "copilot" {
			theirs = append(theirs, p)
		}
	}
	var out []Candidate
	taken := map[string]bool{}
	for _, n := range v.Notes {
		taken[n.Path] = true
	}
	for _, p := range corrections.Each(theirs) {
		sum := sha256.Sum256([]byte(p.Agent + "/" + p.Session + "@" + p.At.String()))
		id := hex.EncodeToString(sum[:6])
		if dismissed[id] {
			continue
		}
		r := corrections.Rule(p.Text)
		if r == "" {
			continue
		}
		rule := strings.TrimPrefix(r, "- ")
		folder := inbox
		for _, m := range maps {
			if m.Project != "" && filepath.Clean(m.Project) == filepath.Clean(p.Project) {
				folder = m.Folder
			}
		}
		name := slug(rule)
		rel := path.Join(folder, name+".md")
		for i := 2; taken[rel]; i++ {
			rel = path.Join(folder, fmt.Sprintf("%s-%d.md", name, i))
		}
		taken[rel] = true
		related := v.related(rule)
		var b strings.Builder
		fmt.Fprintf(&b, "---\nname: %s\ndescription: %s\nmetadata:\n  type: feedback\n---\n\n%s\n\n", strings.TrimSuffix(path.Base(rel), ".md"), quoted(oneLine(rule)), rule)
		fmt.Fprintf(&b, "**Why:** I corrected %s in a session on %s: “%s”\n\n", agent.DisplayName(p.Agent), p.At.Local().Format("2006-01-02"), excerpt(p.Text))
		fmt.Fprintf(&b, "**How to apply:** %s\n", rule)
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
		out = append(out, Candidate{ID: id, Agent: p.Agent, Session: p.Session, Project: p.Project, Excerpt: excerpt(p.Text), Path: rel, Text: b.String(), Related: related, at: p.At})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.After(out[j].at) })
	return out
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// quoted is s as a YAML single-quoted scalar, so a colon or a leading
// backtick in a rule cannot break the note's properties.
func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func excerpt(s string) string {
	s = oneLine(s)
	if len(s) <= 160 {
		return s
	}
	n := 160
	for n > 0 && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n] + "…"
}

// related are the notes whose descriptions share the most words with a
// rule: two at most.
func (v *Vault) related(rule string) []string {
	ws := words(rule)
	type near struct {
		name  string
		score float64
	}
	var ns []near
	for _, n := range v.Memories() {
		if path.Base(n.Path) == "MEMORY.md" {
			continue
		}
		if s := jaccard(ws, words(n.Description+" "+n.Title)); s >= 0.15 {
			ns = append(ns, near{n.Name, s})
		}
	}
	sort.SliceStable(ns, func(i, j int) bool { return ns[i].score > ns[j].score })
	var out []string
	for i, n := range ns {
		if i == 2 {
			break
		}
		out = append(out, n.name)
	}
	return out
}

// Plan is a note about to be written, and the line it adds to its folder's
// MEMORY.md, as the preview showed them.
type Plan struct {
	Path        string `json:"path"`
	Text        string `json:"text"`
	Index       string `json:"index"` // the MEMORY.md, "" when the folder has none
	IndexLine   string `json:"indexLine"`
	IndexBefore string `json:"indexBefore"` // its hash at the preview
	// NoIndex writes the note without its line, Index and the rest empty:
	// the sweep's choice for a MEMORY.md over its budget, never a window's.
	NoIndex bool `json:"-"`
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// inside is a path relative to the vault as a real path in it: never a
// path that leads out of it, through ".." or a link. Any link on the way
// is refused, the file itself included, even one that points back inside:
// a note is written only where it plainly is.
func (v *Vault) inside(rel string) (string, error) {
	slashed := filepath.ToSlash(rel)
	segs := strings.Split(slashed, "/")
	for _, seg := range segs {
		if seg == ".." {
			return "", errors.New("not a note in the vault")
		}
	}
	clean := path.Clean(slashed)
	if clean == "." || path.IsAbs(clean) || !strings.HasSuffix(clean, ".md") {
		return "", errors.New("not a note in the vault")
	}
	root, err := filepath.EvalSymlinks(v.Root)
	if err != nil {
		return "", err
	}
	full := root
	for _, seg := range strings.Split(clean, "/") {
		full = filepath.Join(full, seg)
		fi, err := os.Lstat(full)
		if errors.Is(err, os.ErrNotExist) {
			break // the rest is new, made by MkdirAll under real folders
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%s goes through a link; Hivemind writes only plain folders and files", clean)
		}
	}
	return filepath.Join(root, filepath.FromSlash(clean)), nil
}

// Preview is what accepting a note writes: the note (possibly edited), and
// a line for its folder's MEMORY.md.
func (v *Vault) Preview(rel, text string) (Plan, error) {
	full, err := v.inside(rel)
	if err != nil {
		return Plan{}, err
	}
	if _, err := os.Lstat(full); err == nil {
		return Plan{}, fmt.Errorf("%s is there already", rel)
	}
	if strings.TrimSpace(text) == "" {
		return Plan{}, errors.New("the note is empty")
	}
	p := Plan{Path: path.Clean(rel), Text: text}
	idx := path.Join(path.Dir(p.Path), "MEMORY.md")
	if n := v.Note(idx); n != nil {
		b, err := os.ReadFile(filepath.Join(v.Root, filepath.FromSlash(idx)))
		if err != nil {
			return Plan{}, err
		}
		var desc string
		tmp := &Note{}
		if strings.HasPrefix(text, "---\n") {
			if end := strings.Index(text[4:], "\n---"); end >= 0 {
				front(tmp, text[4:4+end])
				desc = tmp.Description
			}
		}
		title := strings.TrimSuffix(path.Base(p.Path), ".md")
		p.Index, p.IndexBefore = idx, hash(string(b))
		p.IndexLine = fmt.Sprintf("- [%s](%s) — %s", title, path.Base(p.Path), desc)
	}
	return p, nil
}

// writing is held while a note and its index line are written, so two
// accepts in one folder cannot both pass the index check.
var writing sync.Mutex

// Write writes a previewed note, made new (never over a file), and adds
// its line to MEMORY.md if that is still what the preview read. The plan
// is made again from its path and text: only what Preview would show is
// ever written, whatever else the plan says.
func (v *Vault) Write(p Plan) error {
	writing.Lock()
	defer writing.Unlock()
	want, err := v.Preview(p.Path, p.Text)
	if err != nil {
		return err
	}
	if p.NoIndex {
		want.Index, want.IndexLine, want.IndexBefore = "", "", ""
	}
	if want.Index != p.Index || want.IndexLine != p.IndexLine || want.IndexBefore != p.IndexBefore {
		return changed("the vault changed since the preview; look again")
	}
	full, err := v.inside(want.Path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	// The folders made may not be links either.
	if _, err := v.inside(want.Path); err != nil {
		return err
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s is there already", want.Path)
		}
		return err
	}
	if _, err := f.WriteString(want.Text); err != nil {
		f.Close()
		os.Remove(full)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(full)
		return err
	}
	if want.Index == "" {
		return nil
	}
	// The index is read again just before the line is added, and the line
	// goes at its end whatever its length is by then: an agent's edit in
	// between is refused, not overwritten. A failure leaves no note behind.
	if err := v.appendLine(want); err != nil {
		os.Remove(full)
		return err
	}
	return nil
}

func (v *Vault) appendLine(p Plan) error {
	ifull, err := v.inside(p.Index)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(ifull)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a plain file", p.Index)
	}
	b, err := os.ReadFile(ifull)
	if err != nil {
		return err
	}
	if hash(string(b)) != p.IndexBefore {
		return changed(p.Index + " changed since the preview; look again")
	}
	line := p.IndexLine + "\n"
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		line = "\n" + line
	}
	idx, err := os.OpenFile(ifull, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	if _, err := idx.WriteString(line); err != nil {
		idx.Close()
		return err
	}
	return idx.Close()
}
