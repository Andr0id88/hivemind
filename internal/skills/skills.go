// Package skills lists each agent's skills and copies one to another agent.
//
// They all read the same format, a directory holding SKILL.md with name and
// description in its front matter. Where they look, read out of the
// installed binaries on 2026-09-30:
//
//   - Claude Code: ~/.claude/skills/<name>/, and .claude/skills/ in a project.
//   - Codex: $CODEX_HOME/skills/<name>/; its built-ins live in .system/.
//   - Copilot CLI 1.0.88 (its /skills help): ~/.copilot/skills/ or
//     ~/.agents/skills/, and .github/skills/, .agents/skills/ or
//     .claude/skills/ in a project.
//   - Gemini (agy), its customization guide read on 2026-11-15:
//     ~/.gemini/config/skills/<name>/, and .agents/skills/ in a project.
//   - opencode 2.5.0, observed in a sandbox on 2026-12-09: <config>/skills/
//     (also skill/), ~/.agents/skills/, and .opencode/skills/ in a project.
//     It reads Claude's ~/.claude/skills/ and .claude/skills/ too; those stay
//     Claude's roots here.
//
// A copy goes into the target's first personal directory, only when no skill
// of that name is there: it is built in a temporary directory beside it and
// renamed into place, symlinks are skipped, and it is capped in size.
package skills

import (
	"bufio"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/agent"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Roots are each agent's personal skill directories, first is where copies go.
type Roots map[string][]string

// RootsOf is where each agent reads personal skills from.
func RootsOf(h agent.Homes) Roots {
	agents := filepath.Join(h.Home, ".agents", "skills")
	r := Roots{
		"claude": {filepath.Join(h.Claude, "skills")},
		// ~/.agents/skills: in Copilot's own /skills help, and in the Codex
		// binary's strings (not tested against a running Codex).
		"codex":   {filepath.Join(h.Codex, "skills"), agents},
		"copilot": {filepath.Join(h.Copilot, "skills"), agents},
	}
	if c := h.GeminiConfig(); c != "" {
		r["gemini"] = []string{filepath.Join(c, "skills")}
	}
	if c := h.OpencodeConfig; c != "" {
		r["opencode"] = []string{filepath.Join(c, "skills"), agents}
	}
	return r
}

// Skill is one installed skill.
type Skill struct {
	Agent       string `json:"agent"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Dir         string `json:"dir"`
	Files       int    `json:"files"`
	Bytes       int64  `json:"bytes"`
	System      bool   `json:"system"` // an agent's built-in (.system), not the user's
}

// Read lists every skill in every root.
func Read(r Roots) []Skill {
	var out []Skill
	for agent, dirs := range r {
		for _, root := range dirs {
			out = append(out, scan(agent, root, false)...)
			out = append(out, scan(agent, filepath.Join(root, ".system"), true)...)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		if out[i].Agent != out[j].Agent {
			return out[i].Agent < out[j].Agent
		}
		return out[i].Dir < out[j].Dir
	})
	return out
}

func scan(agent, root string, system bool) []Skill {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []Skill
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, e.Name())
		// A skill kept in dotfiles is a symlinked directory; the agents load it.
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			continue
		}
		md := filepath.Join(dir, "SKILL.md")
		if _, err := os.Stat(md); err != nil {
			continue
		}
		s := Skill{Agent: agent, Name: e.Name(), Dir: dir, System: system}
		s.Description = frontMatter(md)["description"]
		filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				s.Files++
				if info, err := d.Info(); err == nil {
					s.Bytes += info.Size()
				}
			}
			return nil
		})
		out = append(out, s)
	}
	return out
}

// frontMatter reads the simple "key: value" lines between the --- fences.
func frontMatter(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return out
	}
	var block string // a key whose value is a YAML block scalar (>, |)
	var parts []string
	flush := func() {
		if block != "" {
			out[block] = strings.Join(parts, " ")
		}
		block, parts = "", nil
	}
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "---" {
			break
		}
		if block != "" && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			parts = append(parts, strings.TrimSpace(line))
			continue
		}
		flush()
		if k, v, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(k, " ") {
			k, v = strings.TrimSpace(k), strings.TrimSpace(v)
			if v != "" && strings.ContainsRune(">|", rune(v[0])) && strings.Trim(v, ">|+-") == "" {
				block = k
				continue
			}
			out[k] = strings.Trim(v, `"'`)
		}
	}
	flush()
	return out
}

// MaxBytes caps a copied skill; skills are prompts and small scripts.
const MaxBytes = 20 << 20

var dirName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

// Copy puts src into target's first root and returns where. It refuses
// system skills, a name that is not a plain directory name, and a target that
// already has a skill of that name.
func Copy(r Roots, src Skill, target string) (string, error) {
	if src.System {
		return "", errors.New("that is one of the agent's own built-in skills")
	}
	if !dirName.MatchString(src.Name) || filepath.Base(src.Dir) != src.Name {
		return "", fmt.Errorf("%q is not a plain skill directory name", src.Name)
	}
	if src.Agent == target {
		return "", errors.New("that skill is already this agent's")
	}
	roots := r[target]
	if len(roots) == 0 {
		return "", fmt.Errorf("no skills directory for %s", target)
	}
	for _, root := range roots {
		for _, p := range []string{filepath.Join(root, src.Name), filepath.Join(root, ".system", src.Name)} {
			if _, err := os.Stat(p); err == nil {
				return "", fmt.Errorf("%s already has a skill named %q (%s); Hivemind does not overwrite or shadow it", target, src.Name, p)
			}
		}
	}
	if src.Bytes > MaxBytes {
		return "", fmt.Errorf("%s is %d MB; copy it by hand", src.Name, src.Bytes>>20)
	}
	dst := filepath.Join(roots[0], src.Name)
	if err := os.MkdirAll(roots[0], 0o755); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(roots[0], ".hivemind-"+src.Name+"-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	// The skill's own directory may be a link into dotfiles; walk what it
	// points at. Links inside it are still not followed.
	from, err := filepath.EvalSymlinks(src.Dir)
	if err != nil {
		return "", err
	}
	err = filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		out := filepath.Join(tmp, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(out, 0o755)
		case d.Type().IsRegular():
			return copyFile(p, out)
		default:
			return nil // symlinks and devices are not part of a skill Hivemind carries
		}
	})
	if err != nil {
		return "", err
	}
	// Rename fails if dst appeared meanwhile: never an overwrite.
	if err := os.Rename(tmp, dst); err != nil {
		return "", fmt.Errorf("placing %s: %w", dst, err)
	}
	return dst, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, st.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
