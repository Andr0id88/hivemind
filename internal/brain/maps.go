package brain

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/store"
)

// Mapping is a vault folder that Claude Code reads as a project's memory:
// ~/.claude/projects/<the project, encoded>/memory, a link into the vault.
type Mapping struct {
	Folder  string `json:"folder"`  // relative to the vault
	Link    string `json:"link"`    // the memory directory Claude Code reads
	Project string `json:"project"` // the directory it is the memory of, when known
}

var notAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// encode is how Claude Code names a project's directory under projects/.
func encode(dir string) string { return notAlnum.ReplaceAllString(dir, "-") }

// Mappings are the vault's project folders, found through Claude Code's
// memory links. dirs are directories sessions ran in, to name a project:
// its encoded name loses which dashes were slashes.
func Mappings(claudeHome, vaultRoot string, dirs []string) []Mapping {
	vault, err := filepath.EvalSymlinks(vaultRoot)
	if err != nil {
		return nil
	}
	byName := map[string]string{}
	for _, d := range dirs {
		byName[encode(d)] = d
	}
	// A session in a worktree or a subdirectory names its repository too:
	// Claude Code's folder is the repository's.
	for _, d := range dirs {
		if r := RepoRoot(d); r != "" {
			if _, ok := byName[encode(r)]; !ok {
				byName[encode(r)] = r
			}
		}
	}
	es, _ := os.ReadDir(filepath.Join(claudeHome, "projects"))
	var out []Mapping
	for _, e := range es {
		link := filepath.Join(claudeHome, "projects", e.Name(), "memory")
		real, err := filepath.EvalSymlinks(link)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(vault, real)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		m := Mapping{Folder: filepath.ToSlash(rel), Link: link, Project: byName[e.Name()]}
		if m.Project == "" {
			if guess := "/" + strings.ReplaceAll(strings.TrimPrefix(e.Name(), "-"), "-", "/"); exists(guess) {
				m.Project = guess
			}
		}
		out = append(out, m)
	}
	return out
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// Write is who last wrote a note: an agent's tool, in a session.
type Write struct {
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	Tool    string    `json:"tool"`
	At      time.Time `json:"at"`
	Writes  int       `json:"writes"` // how many times any agent wrote it
}

// Provenance is the last write to each note, from the agents' file writes
// (newest first): into the vault, or into a memory directory linked to it.
func Provenance(vaultRoot string, writes []store.WriteRow, maps []Mapping) map[string]Write {
	roots := []string{filepath.Clean(vaultRoot) + "/"}
	if real, err := filepath.EvalSymlinks(vaultRoot); err == nil {
		roots = append(roots, real+"/")
	}
	out := map[string]Write{}
	for _, w := range writes {
		rel := ""
		for _, r := range roots {
			if strings.HasPrefix(w.Path, r) {
				rel = strings.TrimPrefix(w.Path, r)
			}
		}
		for _, m := range maps {
			if strings.HasPrefix(w.Path, m.Link+"/") {
				rel = path.Join(m.Folder, filepath.ToSlash(strings.TrimPrefix(w.Path, m.Link+"/")))
			}
		}
		if rel == "" {
			continue
		}
		rel = path.Clean(filepath.ToSlash(rel))
		if cur, ok := out[rel]; ok {
			cur.Writes++
			out[rel] = cur
			continue
		}
		out[rel] = Write{Agent: w.Agent, Session: w.Session, Tool: w.Tool, At: w.At, Writes: 1}
	}
	return out
}

// Gets is what one agent reads of the vault in a directory today.
type Gets struct {
	Agent string `json:"agent"`
	Index string `json:"index"` // the MEMORY.md loaded into every session, "" for none
	Notes int    `json:"notes"` // notes in that folder, read when the index points to them
	Note  string `json:"note"`
}

// For is what each agent gets of the vault in a directory: Claude Code its
// project folder's MEMORY.md, the others nothing yet.
func (v *Vault) For(dir string, maps []Mapping) []Gets {
	claude := Gets{Agent: "claude", Note: "no project folder in the vault is linked to this directory"}
	if folder, ok := (Where{Maps: maps, Vault: v}).Folder(dir); ok {
		for _, m := range maps {
			if folderName(m.Folder) != folder || m.Project == "" {
				continue
			}
			idx := path.Join(m.Folder, "MEMORY.md")
			n := 0
			for _, x := range v.Memories() {
				if path.Dir(x.Path) == path.Dir(idx) && x.Path != idx {
					n++
				}
			}
			claude = Gets{Agent: "claude", Notes: n, Note: "through " + m.Link}
			if v.Note(idx) != nil {
				claude.Index = idx
			}
			break
		}
	}
	return []Gets{claude,
		{Agent: "codex", Note: "nothing: Codex reads no memory folder"},
		{Agent: "copilot", Note: "nothing: Copilot reads no memory folder"},
		{Agent: "gemini", Note: "nothing: Gemini reads no memory folder"},
		{Agent: "opencode", Note: "nothing: opencode reads no memory folder"},
	}
}
