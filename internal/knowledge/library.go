// Package knowledge brings the user's readable agent files into one library.
// Files remain in their native locations; the inventory is not a second copy.
package knowledge

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/instructions"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"github.com/Andr0id88/hivemind/internal/skills"
)

type Library struct {
	Homes   agent.Homes
	Sources string
	Data    string
	Vault   func() (string, error)
	Engine  *onesource.Engine
}

type Entry struct {
	Path        string   `json:"path"`
	Name        string   `json:"name"`
	Kind        string   `json:"kind"`
	Description string   `json:"description"`
	Agents      []string `json:"agents"`
	ReadOnly    bool     `json:"readOnly"`
	Shared      bool     `json:"shared"`
	Exists      bool     `json:"exists"`
	SkillDir    string   `json:"skillDir,omitempty"`
}

type Inventory struct {
	Entries  []Entry              `json:"entries"`
	Warnings []string             `json:"warnings"`
	Source   onesource.Status     `json:"source"`
	Audit    []instructions.Audit `json:"audit"`
	Vault    string               `json:"vault"`
}

func (l *Library) Scope(scope string) (onesource.Scope, error) {
	g := onesource.Global(l.Sources, l.Homes)
	if scope == "global" {
		return g, nil
	}
	st, err := os.Stat(scope)
	if err != nil || !filepath.IsAbs(scope) || !st.IsDir() {
		return onesource.Scope{}, errors.New("choose an existing project directory")
	}
	sc := onesource.Repo(l.Sources, filepath.Clean(scope))
	return sc, l.Engine.Check(sc, g)
}

func (l *Library) roots(scope string) skills.Roots {
	if scope == "global" {
		return skills.RootsOf(l.Homes)
	}
	return skills.Roots{
		"claude":  {filepath.Join(scope, ".claude", "skills")},
		"codex":   {filepath.Join(scope, ".agents", "skills")},
		"copilot": {filepath.Join(scope, ".github", "skills"), filepath.Join(scope, ".claude", "skills"), filepath.Join(scope, ".agents", "skills")},
		"gemini":  {filepath.Join(scope, ".agents", "skills")},
		// opencode also reads the project's .claude/skills, which stays
		// Claude's root (internal/skills).
		"opencode": {filepath.Join(scope, ".opencode", "skills")},
	}
}

func physical(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// within includes symlink resolution, including the parent of a new file.
func within(root, file string) bool {
	r := physical(root)
	p := physical(file)
	if _, err := os.Lstat(file); errors.Is(err, os.ErrNotExist) {
		p = filepath.Join(physical(filepath.Dir(file)), filepath.Base(file))
	}
	rel, err := filepath.Rel(r, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func (l *Library) List(scope string) (Inventory, error) {
	sc, err := l.Scope(scope)
	if err != nil {
		return Inventory{}, err
	}
	out := Inventory{Audit: instructions.AuditFiles(scope, l.Homes), Entries: []Entry{}, Warnings: []string{}, Source: l.Engine.Status(sc)}
	byPath := map[string]int{}
	add := func(e Entry) {
		key := physical(e.Path)
		if i, ok := byPath[key]; ok {
			for _, a := range e.Agents {
				if !slices.Contains(out.Entries[i].Agents, a) {
					out.Entries[i].Agents = append(out.Entries[i].Agents, a)
				}
			}
			out.Entries[i].Shared = len(out.Entries[i].Agents) > 1
			out.Entries[i].ReadOnly = out.Entries[i].ReadOnly || e.ReadOnly
			return
		}
		byPath[key] = len(out.Entries)
		out.Entries = append(out.Entries, e)
	}
	add(Entry{Path: sc.Source, Name: "Shared instructions", Kind: "instructions", Description: "The source for this scope. Edit here, then sync to your agents.", Shared: true, Exists: out.Source.SourceExists})
	h := l.Homes
	m := instructions.Global(h)
	if scope != "global" {
		m = instructions.ProjectWithHomes(scope, h)
	}
	for _, f := range m.Files {
		if f.Error != "" {
			out.Warnings = append(out.Warnings, f.Path+": "+f.Error)
		}
		if !f.Exists {
			continue
		}
		readOnly := scope != "global" && !within(scope, f.Path)
		desc := "Agent instructions"
		if len(f.HiddenFor) > 0 {
			desc = "Not expected to load directly for " + strings.Join(f.HiddenFor, ", ")
		}
		add(Entry{Path: f.Path, Name: f.Name, Kind: "instructions", Description: desc, Agents: f.ReadBy, Exists: true, ReadOnly: readOnly, Shared: len(f.ReadBy) > 1})
	}
	for _, sk := range skills.Read(l.roots(scope)) {
		root := physical(sk.Dir)
		installerOwned := sk.System
		for _, home := range []string{h.Claude, h.Codex, h.Copilot} {
			if within(filepath.Join(home, "plugins"), root) {
				installerOwned = true
			}
		}
		count := 0
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() && p != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			if !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(p), ".md") {
				return nil
			}
			count++
			if count > 200 {
				return fs.SkipAll
			}
			rel, _ := filepath.Rel(root, p)
			name := sk.Name
			if rel != "SKILL.md" {
				name += " / " + filepath.ToSlash(rel)
			}
			add(Entry{Path: filepath.Join(sk.Dir, rel), Name: name, Kind: "skills", Description: sk.Description, Agents: []string{sk.Agent}, ReadOnly: installerOwned || (scope != "global" && !within(scope, p)), Exists: true, SkillDir: sk.Dir})
			return nil
		})
	}
	// Installer-owned manifests are visible, but never copied across agents.
	if scope == "global" {
		for who, home := range map[string]string{"claude": h.Claude, "codex": h.Codex, "copilot": h.Copilot} {
			for _, manifest := range []string{".claude-plugin/plugin.json", ".codex-plugin/plugin.json", "plugin.json"} {
				matches, _ := filepath.Glob(filepath.Join(home, "plugins", "cache", "*", "*", "*", filepath.FromSlash(manifest)))
				for _, p := range matches {
					pkg := filepath.Dir(p)
					if strings.HasPrefix(filepath.Base(pkg), ".") {
						pkg = filepath.Dir(pkg)
					}
					add(Entry{Path: p, Name: filepath.Base(filepath.Dir(pkg)) + " · " + filepath.Base(pkg), Kind: "plugins", Description: "Cached package · managed by " + who + ". Install and authenticate separately in each agent.", Agents: []string{who}, ReadOnly: true, Exists: true})
				}
			}
		}
	}
	if l.Vault != nil {
		vault, err := l.Vault()
		if err != nil {
			out.Warnings = append(out.Warnings, err.Error())
		} else {
			out.Vault = vault
			count := 0
			err = filepath.WalkDir(vault, func(p string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() && p != vault && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				if !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(p), ".md") {
					return nil
				}
				count++
				if count > 2000 {
					out.Warnings = append(out.Warnings, "Showing the first 2,000 memory files.")
					return fs.SkipAll
				}
				rel, _ := filepath.Rel(vault, p)
				add(Entry{Path: p, Name: filepath.ToSlash(rel), Kind: "memories", Description: "Shared vault · agents need a memory reference in their instructions", Shared: true, Exists: true})
				return nil
			})
			if err != nil {
				out.Warnings = append(out.Warnings, "Reading memory vault: "+err.Error())
			}
		}
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		a, b := out.Entries[i], out.Entries[j]
		if a.Path == b.Path {
			return false
		}
		if a.Path == sc.Source {
			return true
		}
		if b.Path == sc.Source {
			return false
		}
		return a.Kind < b.Kind || a.Kind == b.Kind && a.Name < b.Name
	})
	return out, nil
}

func (l *Library) entry(scope, path string) (Entry, error) {
	inv, err := l.List(scope)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range inv.Entries {
		if e.Path == path {
			return e, nil
		}
	}
	return Entry{}, errors.New("this file is no longer in the selected library; refresh and try again")
}

func (l *Library) Open(scope, path string) (onesource.Document, error) {
	if _, err := l.entry(scope, path); err != nil {
		return onesource.Document{}, err
	}
	return onesource.ReadDocument(path)
}

func (l *Library) Save(scope string, d onesource.Document, text string) (onesource.Document, error) {
	e, err := l.entry(scope, d.Path)
	if err != nil {
		return onesource.Document{}, err
	}
	if e.ReadOnly {
		return onesource.Document{}, errors.New("this file is managed by its agent or outside the project")
	}
	return l.Engine.SaveDocument(d, text)
}

var slug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)

func (l *Library) Create(scope, kind, name, text string) (onesource.Document, error) {
	if _, err := l.Scope(scope); err != nil {
		return onesource.Document{}, err
	}
	if !slug.MatchString(name) {
		return onesource.Document{}, errors.New("use a name of 1–80 lowercase letters, digits and hyphens")
	}
	var root, p string
	switch kind {
	case "skills":
		if name == "synced" || name == "anthropic-skills" {
			return onesource.Document{}, errors.New("that skill name is reserved by Claude")
		}
		root = filepath.Join(l.Homes.Home, ".agents", "skills")
		if scope != "global" {
			root = filepath.Join(scope, ".agents", "skills")
		}
		p = filepath.Join(root, name, "SKILL.md")
	case "memories":
		if l.Vault == nil {
			return onesource.Document{}, errors.New("configure a memory vault first")
		}
		var err error
		root, err = l.Vault()
		if err != nil {
			return onesource.Document{}, err
		}
		p = filepath.Join(root, name+".md")
	default:
		return onesource.Document{}, errors.New("choose a skill or a memory note")
	}
	if scope != "global" && kind == "skills" && !within(scope, root) {
		return onesource.Document{}, errors.New("the skills directory points outside the project")
	}
	if kind == "skills" {
		if _, err := os.Lstat(filepath.Dir(p)); err == nil {
			return onesource.Document{}, errors.New("a skill with that name already exists")
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return onesource.Document{}, err
	}
	if !within(root, p) {
		return onesource.Document{}, errors.New("the destination points outside its library")
	}
	d, err := onesource.ReadDocument(p)
	if err != nil {
		return d, err
	}
	if d.Revision != "" {
		return d, errors.New("a file with that name already exists")
	}
	var index onesource.Document
	if kind == "memories" {
		indexPath := filepath.Join(root, "MEMORY.md")
		if !within(root, indexPath) {
			return d, errors.New("the memory index points outside the vault")
		}
		index, err = onesource.ReadDocument(indexPath)
		if err != nil {
			return d, err
		}
	}
	d, err = l.Engine.SaveDocument(d, text)
	if err != nil {
		return d, err
	}
	if kind == "memories" {
		body := index.Text
		if body == "" {
			body = "# Shared memory\n"
		}
		_, err = l.Engine.SaveDocument(index, strings.TrimRight(body, "\n")+"\n\n- ["+name+"]("+name+".md)\n")
		if err != nil {
			return d, fmt.Errorf("saved %s, but the memory index changed or could not be saved; add its link to MEMORY.md: %w", p, err)
		}
	}
	return d, nil
}

// ShareSkill links a portable skill directory into missing discovery roots.
// Existing copies are left intact and reported, including dangling links.
func (l *Library) ShareSkill(scope, path string) (notes []string, resultErr error) {
	created := map[string]string{}
	defer func() {
		if resultErr == nil {
			return
		}
		for path, target := range created {
			if actual, err := os.Readlink(path); err == nil && actual == target {
				if err := os.Remove(path); err != nil {
					resultErr = errors.Join(resultErr, fmt.Errorf("removing incomplete link %s: %w", path, err))
				}
			}
		}
	}()
	e, err := l.entry(scope, path)
	if err != nil {
		return nil, err
	}
	if e.Kind != "skills" || e.ReadOnly {
		return nil, errors.New("select a personal or project skill")
	}
	src := physical(e.SkillDir)
	name := filepath.Base(e.SkillDir)
	roots := l.roots(scope)
	wanted := []string{roots["claude"][0]}
	if scope == "global" {
		wanted = append(wanted, filepath.Join(l.Homes.Home, ".agents", "skills"))
		// agy reads no ~/.agents/skills; link into its own folder, but only
		// for a user who has agy's config folder at all.
		if c := l.Homes.GeminiConfig(); c != "" && len(roots["gemini"]) > 0 {
			if st, err := os.Stat(c); err == nil && st.IsDir() {
				wanted = append(wanted, roots["gemini"][0])
			}
		}
	} else {
		wanted = append(wanted, filepath.Join(scope, ".agents", "skills"))
	}
	// A different same-named skill in any discovery root can shadow a link.
	for _, dirs := range roots {
		for _, root := range dirs {
			p := filepath.Join(root, name)
			if _, err := os.Lstat(p); err == nil && physical(p) != src {
				return nil, fmt.Errorf("%s already contains another copy. Compare and consolidate it before sharing; no files were changed", p)
			}
		}
	}
	for _, root := range wanted {
		dst := filepath.Join(root, name)
		if physical(dst) == src {
			continue
		}
		if scope != "global" && !within(scope, root) {
			return notes, errors.New("a skill directory points outside the project")
		}
		if err := os.MkdirAll(root, 0o755); err != nil {
			return notes, err
		}
		// Relative links survive moving the whole home or repository together.
		rel, err := filepath.Rel(root, src)
		if err != nil {
			return notes, err
		}
		if err := os.Symlink(rel, dst); err != nil {
			return notes, err
		}
		created[dst] = rel
		notes = append(notes, dst)
	}
	return notes, nil
}
