// Package instructions shows which instruction files each agent reads, in a
// project and globally, how they differ, and can create a missing one from
// another.
//
// Who reads what was read out of the installed binaries on 2026-09-30:
//
//   - Copilot CLI 1.0.88's /help: CLAUDE.md, GEMINI.md, AGENTS.md (git root and
//     cwd), .github/copilot-instructions.md, .github/instructions/**/*.instructions.md,
//     $HOME/.copilot/copilot-instructions.md.
//   - Codex 0.159: AGENTS.override.md, else AGENTS.md, in the project and in
//     CODEX_HOME; project_doc_fallback_filenames can add names.
//   - Claude Code 2.1.286's own description of what loads into a session:
//     CLAUDE.md, CLAUDE.local.md and AGENTS.md in the project, .claude/CLAUDE.md,
//     ~/.claude/CLAUDE.md.
//   - Gemini (Antigravity CLI, agy), its built-in rules guide and changelog
//     read on 2026-11-15: GEMINI.md and AGENTS.md walking up from the working
//     directory to the repository root; globally ~/.gemini/GEMINI.md,
//     ~/.gemini/AGENTS.md and their ~/.gemini/config/ counterparts.
//   - opencode 2.5.0, observed in a sandbox on 2026-12-09: AGENTS.md in the
//     project and <config>/AGENTS.md ($XDG_CONFIG_HOME/opencode). With
//     AGENTS.md there it read no CLAUDE.md, so it is not credited with one.
//
// The one write is CreateFrom: a new file only (exclusive create, never an
// overwrite), with the exact text a preview showed.
package instructions

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// candidate is one file an agent may read.
type candidate struct {
	rel    string   // relative to the project, or to the agent's home for global
	readBy []string // agents that read it
}

var projectFiles = []candidate{
	{"CLAUDE.md", []string{"claude", "copilot"}},
	{"CLAUDE.local.md", []string{"claude"}},
	{".claude/CLAUDE.md", []string{"claude"}},
	{"AGENTS.md", []string{"claude", "codex", "copilot", "gemini", "opencode"}},
	{"AGENTS.override.md", []string{"codex"}},
	{".github/copilot-instructions.md", []string{"copilot"}},
	{"GEMINI.md", []string{"copilot", "gemini"}},
}

// File is one candidate file and what is known about it.
type File struct {
	Name   string   `json:"name"`
	Path   string   `json:"path"`
	Exists bool     `json:"exists"`
	Size   int64    `json:"size"`
	Hash   string   `json:"hash"` // of the content, to spot identical copies
	ReadBy []string `json:"readBy"`
	// HiddenFor names agents that would read this file but do not, because
	// another file takes its place (Codex's AGENTS.override.md).
	HiddenFor []string `json:"hiddenFor"`
	Error     string   `json:"error,omitempty"`
}

// AgentReads is what one agent ends up reading.
type AgentReads struct {
	Agent string `json:"agent"`
	Reads []File `json:"reads"`
}

// Matrix is a scope's files and who reads them.
type Matrix struct {
	Scope  string       `json:"scope"` // a project directory, or "global"
	Files  []File       `json:"files"`
	Agents []AgentReads `json:"agents"`
}

// agents are the registered agents some project instruction file is
// credited to, in registry order: an agent credited with none gets no
// column of its own.
var agents = func() []string {
	var out []string
	for _, id := range agent.IDs {
		if slices.ContainsFunc(projectFiles, func(c candidate) bool { return slices.Contains(c.readBy, id) }) {
			out = append(out, id)
		}
	}
	return out
}()

func stat(name, path string, readBy []string) File {
	f := File{Name: name, Path: path, ReadBy: readBy}
	if b, err := os.ReadFile(path); err == nil {
		sum := sha256.Sum256(b)
		f.Exists, f.Size, f.Hash = true, int64(len(b)), hex.EncodeToString(sum[:8])
	} else if !errors.Is(err, os.ErrNotExist) {
		f.Error = err.Error()
	}
	return f
}

// overrides says which file takes another's place for an agent: where both
// exist, the agent reads only the first.
var overrides = []struct{ agent, over, hides string }{
	{"codex", "AGENTS.override.md", "AGENTS.md"},
}

func build(scope string, files []File) Matrix {
	for _, o := range overrides {
		var over bool
		for _, f := range files {
			if f.Exists && filepath.Base(f.Path) == o.over {
				over = true
			}
		}
		if !over {
			continue
		}
		for i := range files {
			if filepath.Base(files[i].Path) == o.hides {
				files[i].HiddenFor = append(files[i].HiddenFor, o.agent)
			}
		}
	}
	m := Matrix{Scope: scope, Files: files}
	for _, a := range agents {
		ar := AgentReads{Agent: a}
		for _, f := range files {
			if f.Exists && slices.Contains(f.ReadBy, a) && !slices.Contains(f.HiddenFor, a) {
				ar.Reads = append(ar.Reads, f)
			}
		}
		m.Agents = append(m.Agents, ar)
	}
	return m
}

// Project is the matrix for one project directory.
func Project(dir string) Matrix { return ProjectWithHomes(dir, agent.ConfigHomes()) }

func ProjectWithHomes(dir string, h agent.Homes) Matrix {
	var files []File
	for _, c := range projectFiles {
		files = append(files, stat(c.rel, filepath.Join(dir, c.rel), c.readBy))
	}
	return discoveryMatrix(dir, files, h)
}

// Apply the same discovery result used by the detailed audit. A hidden file
// can be ignored or uncertain, so the UI must not label every case an override.
func discoveryMatrix(scope string, files []File, h agent.Homes) Matrix {
	for _, a := range AuditFiles(scope, h) {
		for _, f := range a.Files {
			for i := range files {
				if files[i].Path == f.Path && (f.State == "ignored" || f.State == "unknown") {
					files[i].HiddenFor = append(files[i].HiddenFor, a.Agent)
				}
			}
		}
	}
	return build(scope, files)
}

// Global is the matrix for the user-wide files.
func Global(h agent.Homes) Matrix {
	files := []File{
		stat("~/.claude/CLAUDE.md", filepath.Join(h.Claude, "CLAUDE.md"), []string{"claude"}),
		stat("~/.codex/AGENTS.md", filepath.Join(h.Codex, "AGENTS.md"), []string{"codex"}),
		stat("~/.codex/AGENTS.override.md", filepath.Join(h.Codex, "AGENTS.override.md"), []string{"codex"}),
		stat("~/.copilot/copilot-instructions.md", filepath.Join(h.Copilot, "copilot-instructions.md"), []string{"copilot"}),
	}
	if g := h.GeminiDir(); g != "" {
		for _, rel := range []string{"GEMINI.md", "AGENTS.md", "config/GEMINI.md", "config/AGENTS.md"} {
			files = append(files, stat("~/.gemini/"+rel, filepath.Join(g, filepath.FromSlash(rel)), []string{"gemini"}))
		}
	}
	if c := h.OpencodeConfig; c != "" {
		files = append(files, stat("~/.config/opencode/AGENTS.md", filepath.Join(c, "AGENTS.md"), []string{"opencode"}))
	}
	return discoveryMatrix("global", files, h)
}

// GlobalDirs are the folders holding the agents' user-wide instructions
// files, for InScope.
func GlobalDirs(h agent.Homes) []string {
	dirs := []string{h.Claude, h.Codex, h.Copilot}
	if g := h.GeminiDir(); g != "" {
		dirs = append(dirs, g, h.GeminiConfig())
	}
	if h.OpencodeConfig != "" {
		dirs = append(dirs, h.OpencodeConfig)
	}
	return dirs
}

// DiffLine is one line of a diff: "=" same, "-" only in a, "+" only in b.
type DiffLine struct {
	Op   string `json:"op"`
	Text string `json:"text"`
}

type DiffResult struct {
	Lines   []DiffLine `json:"lines"`
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Same    bool       `json:"same"`
	TooLong bool       `json:"tooLong"` // not diffed: longer than maxDiffLines
}

// maxDiffLines bounds the quadratic line diff; instruction files are short.
const maxDiffLines = 3000

// Diff is a line diff of a against b (longest common subsequence).
func Diff(a, b string) DiffResult {
	x, y := lines(a), lines(b)
	if len(x) > maxDiffLines || len(y) > maxDiffLines {
		return DiffResult{Same: a == b, TooLong: true}
	}
	n, m := len(x), len(y)
	lcs := make([][]int, n+1)
	for i := range lcs {
		lcs[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	var r DiffResult
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && x[i] == y[j]:
			r.Lines = append(r.Lines, DiffLine{"=", x[i]})
			i, j = i+1, j+1
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			// Removals before additions on a tie, as diffs are read.
			r.Lines = append(r.Lines, DiffLine{"-", x[i]})
			r.Removed++
			i++
		default:
			r.Lines = append(r.Lines, DiffLine{"+", y[j]})
			r.Added++
			j++
		}
	}
	r.Same = r.Added == 0 && r.Removed == 0
	return r
}

func lines(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// Known reports whether path names an instructions file this package deals
// in, by name alone.
func Known(path string) bool { return knownTarget(path) }

// InScope reports whether path is a file some scope would show: one of the
// global files in the given agent homes, or a project candidate
// (<directory>/<CLAUDE.md, AGENTS.md, .github/copilot-instructions.md ...>)
// under an existing directory. The service checks every path it is handed
// with it, so it reads and creates only what a matrix listed.
func InScope(path string, globalDirs []string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	path = filepath.Clean(path)
	for _, d := range globalDirs {
		for _, name := range []string{"CLAUDE.md", "AGENTS.md", "AGENTS.override.md", "copilot-instructions.md", "GEMINI.md"} {
			if path == filepath.Join(d, name) {
				return true
			}
		}
	}
	for _, c := range projectFiles {
		rel := filepath.FromSlash(c.rel)
		if !strings.HasSuffix(path, string(filepath.Separator)+rel) {
			continue
		}
		dir := strings.TrimSuffix(path, string(filepath.Separator)+rel)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return true
		}
	}
	return false
}

// knownTarget reports whether path is an instructions file this package may
// create, by its name.
func knownTarget(path string) bool {
	for _, c := range projectFiles {
		if strings.HasSuffix(filepath.ToSlash(path), "/"+c.rel) {
			return true
		}
	}
	base := filepath.Base(path)
	return base == "AGENTS.md" || base == "AGENTS.override.md" || base == "copilot-instructions.md" || base == "CLAUDE.md"
}

// Preview is the exact text CreateFrom would write: a one-line note naming
// the source, then the source's text.
func Preview(src, dst string) (string, error) {
	b, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	note := fmt.Sprintf("<!-- Copied from %s by Hivemind. Hivemind never updates this copy; edit it or the source. -->\n\n", filepath.Base(src))
	return note + string(b), nil
}

// CreateFrom writes dst from src, if and only if dst does not exist and the
// text is still exactly what the preview showed.
func CreateFrom(src, dst, preview string) error {
	if !knownTarget(dst) {
		return fmt.Errorf("%s is not an instructions file", dst)
	}
	want, err := Preview(src, dst)
	if err != nil {
		return err
	}
	if want != preview {
		return errors.New("the source changed since the preview; look again before creating")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s already exists; Hivemind does not overwrite files", dst)
		}
		return err
	}
	if _, err := f.WriteString(preview); err != nil {
		f.Close()
		os.Remove(dst)
		return err
	}
	return f.Close()
}

// AppendPreview is the exact text AppendTo would write: the file with the
// rule added at its end, on a line of its own, with the file's own line
// ending. The file must exist (making one is CreateFrom's job), and a rule
// already in it is not added again.
func AppendPreview(path, rule string) (string, error) {
	if !knownTarget(path) {
		return "", fmt.Errorf("%s is not an instructions file", path)
	}
	rule = strings.TrimSpace(rule)
	if rule == "" {
		return "", errors.New("the rule is empty")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	text := string(b)
	for _, l := range lines(text) {
		if strings.TrimSpace(l) == rule {
			return "", errors.New("that rule is in the file already")
		}
	}
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += nl
	}
	return text + strings.ReplaceAll(rule, "\n", nl) + nl, nil
}

// AppendTo adds the rule to the file as previewed, if and only if the file
// is still what the preview was made from: a change made since is never
// overwritten. It appends in place, so the file stays the same file: its
// mode, a read-only lock, a link to it (symbolic or hard) all hold.
func AppendTo(path, rule, preview string) error {
	want, err := AppendPreview(path, rule)
	if err != nil {
		return err
	}
	if want != preview {
		return errors.New("the file changed since the preview; look again before adding the rule")
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	// Read again through the open file, just before writing: what is
	// appended to is what was compared.
	b, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(preview, string(b)) {
		return errors.New("the file changed since the preview; look again before adding the rule")
	}
	if _, err := f.WriteString(preview[len(b):]); err != nil {
		return err
	}
	return f.Sync()
}
