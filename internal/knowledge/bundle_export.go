package knowledge

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/commands"
	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
	"golang.org/x/sys/unix"
)

type BundleSelection struct {
	Instructions bool `json:"instructions"`
	Skills       bool `json:"skills"`
	Vault        bool `json:"vault"`
}

// ExportBundle snapshots only selected canonical knowledge roots in one scope.
// Native agent configuration, target renders/adoption and caches are never read.
func (l *Library) ExportBundle(scope string, selected BundleSelection) (knowledgebundle.Bundle, error) {
	if !selected.Instructions && !selected.Skills && !selected.Vault {
		return knowledgebundle.Bundle{}, errors.New("select at least one knowledge category")
	}
	sc, err := l.Scope(scope)
	if err != nil {
		return knowledgebundle.Bundle{}, err
	}
	roots := knowledgebundle.Roots{Home: l.Homes.Home}
	kind := "global"
	if scope != "global" {
		kind = "project"
		roots.Project = scope
	}
	if l.Vault != nil {
		roots.Vault, err = l.Vault()
		if err != nil && selected.Vault {
			return knowledgebundle.Bundle{}, err
		}
	}
	files := []knowledgebundle.File{}
	omissions := []knowledgebundle.Omission{}
	total := 0
	visited := 0
	omit := func(name, reason string) {
		omissions = append(omissions, knowledgebundle.Omission{Path: name, Reason: reason})
	}
	add := func(file knowledgebundle.File) error {
		if strings.HasPrefix(file.Path, "instructions/") || strings.HasPrefix(file.Path, "vault/") {
			file.Executable = false
			if !utf8.Valid(file.Data) {
				omit(file.Path, "Canonical instructions and memory must be UTF-8 Markdown")
				return nil
			}
		}
		if len(file.Data) > knowledgebundle.MaxFile {
			return fmt.Errorf("%s exceeds the 8 MiB entry limit", file.Path)
		}
		if commands.ContainsCredentialMaterial(string(file.Data)) {
			omit(file.Path, "Recognized credential or private-key material; file omitted without rewriting")
			return nil
		}
		if file.Link == "" && utf8.Valid(file.Data) {
			if strings.EqualFold(path.Ext(file.Path), ".md") {
				mapped, e := knowledgebundle.RemapMarkdown(string(file.Data), roots, false)
				if e != nil {
					omit(file.Path, e.Error())
					return nil
				}
				file.Data = []byte(mapped)
			} else if knowledgebundle.HasMachinePath(string(file.Data), roots) {
				omit(file.Path, "Machine-specific path in a non-Markdown file; review manually")
				return nil
			}
		}
		total += len(file.Data)
		if len(files) >= knowledgebundle.MaxFiles || total > knowledgebundle.MaxTotal {
			return errors.New("selected knowledge exceeds 2,000 entries or 32 MiB; export smaller category selections")
		}
		files = append(files, file)
		return nil
	}
	readFile := func(root *os.Root, name, logical string) (knowledgebundle.File, error) {
		out := knowledgebundle.File{Path: logical}
		before, e := root.Lstat(name)
		if e != nil {
			return out, e
		}
		if !before.Mode().IsRegular() {
			return out, errors.New("expected a regular knowledge file")
		}
		f, e := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0)
		if e != nil {
			return out, e
		}
		defer f.Close()
		opened, e := f.Stat()
		if e != nil {
			return out, e
		}
		if !os.SameFile(before, opened) {
			return out, errors.New("knowledge file changed during export")
		}
		out.Data, e = io.ReadAll(io.LimitReader(f, knowledgebundle.MaxFile+1))
		if e != nil {
			return out, e
		}
		after, e := root.Lstat(name)
		if e != nil {
			return out, e
		}
		if !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return out, errors.New("knowledge file changed during export")
		}
		out.Executable = before.Mode().Perm()&0111 != 0
		return out, nil
	}
	walk := func(directory, prefix string, markdownOnly bool) error {
		real, e := filepath.EvalSymlinks(directory)
		if e != nil {
			return e
		}
		root, e := os.OpenRoot(real)
		if e != nil {
			return e
		}
		defer root.Close()
		return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if name == "." {
				return nil
			}
			visited++
			if visited > knowledgebundle.MaxFiles*3 {
				return errors.New("selected knowledge trees exceed the 6000-entry scan limit")
			}
			logical := prefix + "/" + name
			if knowledgebundle.ExcludedName(name) {
				omit(logical, "Excluded credential, policy, cache or machine-configuration name")
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if markdownOnly && !strings.EqualFold(path.Ext(name), ".md") {
				omit(logical, "Vault export includes Markdown notes and indexes only")
				return nil
			}
			if d.Type()&os.ModeSymlink != 0 {
				target, e := root.Readlink(name)
				if e != nil {
					return e
				}
				if filepath.IsAbs(target) {
					rel, e := filepath.Rel(real, target)
					if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
						omit(logical, "Link leaves its canonical knowledge root")
						return nil
					}
					target, e = filepath.Rel(filepath.Dir(filepath.Join(real, filepath.FromSlash(name))), target)
					if e != nil {
						return e
					}
				}
				dest := path.Clean(path.Join(path.Dir(name), filepath.ToSlash(target)))
				if !knowledgebundle.ValidPath(dest) || dest == ".." || strings.HasPrefix(dest, "../") {
					omit(logical, "Unsafe relative link")
					return nil
				}
				return add(knowledgebundle.File{Path: logical, Link: filepath.ToSlash(target)})
			}
			if !d.Type().IsRegular() {
				omit(logical, "Non-regular file omitted")
				return nil
			}
			f, e := readFile(root, name, logical)
			if e != nil {
				return fmt.Errorf("read %s: %w", logical, e)
			}
			return add(f)
		})
	}
	if selected.Instructions {
		parent := filepath.Dir(sc.Source)
		root, e := os.OpenRoot(parent)
		if errors.Is(e, os.ErrNotExist) {
			omit("instructions/source.md", "No canonical shared source exists for this scope")
		} else if e != nil {
			return knowledgebundle.Bundle{}, e
		} else {
			f, e := readFile(root, filepath.Base(sc.Source), "instructions/source.md")
			root.Close()
			if errors.Is(e, os.ErrNotExist) {
				omit("instructions/source.md", "No canonical shared source exists for this scope")
			} else if e != nil {
				return knowledgebundle.Bundle{}, e
			} else if e = add(f); e != nil {
				return knowledgebundle.Bundle{}, e
			}
		}
	}
	if selected.Skills {
		byPhysical := map[string]string{}
		byName := map[string]string{}
		skillRoots := []string{}
		for _, rs := range l.roots(scope) {
			skillRoots = append(skillRoots, rs...)
		}
		sort.Strings(skillRoots)
		skillRoots = slices.Compact(skillRoots)
		for _, skillRoot := range skillRoots {
			children, e := os.ReadDir(skillRoot)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return knowledgebundle.Bundle{}, fmt.Errorf("read skill root: %w", e)
			}
			for _, child := range children {
				name := child.Name()
				if knowledgebundle.ExcludedName(name) {
					omit("skills/"+name, "Excluded built-in, credential or cache directory")
					continue
				}
				dir := filepath.Join(skillRoot, name)
				real, e := filepath.EvalSymlinks(dir)
				if e != nil {
					return knowledgebundle.Bundle{}, e
				}
				st, e := os.Stat(real)
				if e != nil {
					return knowledgebundle.Bundle{}, e
				}
				if !st.IsDir() {
					continue
				}
				if _, e = os.Stat(filepath.Join(real, "SKILL.md")); errors.Is(e, os.ErrNotExist) {
					continue
				} else if e != nil {
					return knowledgebundle.Bundle{}, e
				}
				owned := true
				for _, home := range []string{l.Homes.Claude, l.Homes.Codex, l.Homes.Copilot} {
					if within(filepath.Join(home, "plugins"), real) {
						owned = false
					}
				}
				if scope != "global" && !within(scope, real) {
					owned = false
				}
				if !owned {
					omit("skills/"+name, "Installer-owned or outside the selected project scope")
					continue
				}
				if prior, ok := byPhysical[real]; ok {
					if prior != name {
						return knowledgebundle.Bundle{}, errors.New("one skill directory has conflicting aliases; consolidate names before export")
					}
					continue
				}
				if prior, ok := byName[name]; ok && prior != real {
					return knowledgebundle.Bundle{}, fmt.Errorf("multiple different skills are named %s; consolidate them before export", name)
				}
				byPhysical[real] = name
				byName[name] = real
				if e = walk(real, "skills/"+name, false); e != nil {
					return knowledgebundle.Bundle{}, e
				}
			}
		}
	}
	if selected.Vault {
		if roots.Vault == "" {
			return knowledgebundle.Bundle{}, errors.New("configure a memory vault before exporting it")
		}
		if err = walk(roots.Vault, "vault", true); err != nil {
			return knowledgebundle.Bundle{}, fmt.Errorf("read memory vault: %w", err)
		}
	}
	// A secret/unsupported target can have been omitted after its link was seen.
	// Keep the link out too, rather than make a portable bundle with dangling links.
	for {
		names := map[string]bool{}
		for _, f := range files {
			names[f.Path] = true
		}
		kept := files[:0]
		removed := false
		for _, f := range files {
			if f.Link != "" && !names[path.Clean(path.Join(path.Dir(f.Path), f.Link))] {
				omit(f.Path, "Link target was omitted or is not a regular bundled file")
				removed = true
				continue
			}
			kept = append(kept, f)
		}
		files = kept
		if !removed {
			break
		}
	}
	config, _, err := l.syncConfig()
	if err != nil {
		return knowledgebundle.Bundle{}, fmt.Errorf("read selected sync setting: %w", err)
	}
	sort.Slice(files, func(a, b int) bool { return files[a].Path < files[b].Path })
	sort.Slice(omissions, func(a, b int) bool { return omissions[a].Path < omissions[b].Path })
	b, err := knowledgebundle.Build(kind, files, omissions, slices.Contains(config.Scopes, scope))
	if err != nil {
		return b, err
	}
	b.Manifest.Selections = []string{}
	if selected.Instructions {
		b.Manifest.Selections = append(b.Manifest.Selections, "instructions")
	}
	if selected.Skills {
		b.Manifest.Selections = append(b.Manifest.Selections, "skills")
	}
	if selected.Vault {
		b.Manifest.Selections = append(b.Manifest.Selections, "vault")
	}
	return b, nil
}
