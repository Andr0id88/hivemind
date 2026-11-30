package brain

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

func open(t *testing.T) *Vault {
	t.Helper()
	v, err := Open("testdata/vault")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNotesLinksAndBacklinks(t *testing.T) {
	v := open(t)
	if len(v.Notes) != 8 { // .obsidian and .trash are not notes
		names := []string{}
		for _, n := range v.Notes {
			names = append(names, n.Path)
		}
		t.Fatalf("notes = %v", names)
	}
	d := v.Note("projects/alpha/deploy-order.md")
	if d == nil || d.Name != "deploy-order" || d.Type != "feedback" || d.Description != "Always deploy the hub before the agents" {
		t.Fatalf("deploy-order = %+v", d)
	}
	if strings.Join(d.Links, ",") != "cache-rules,missing-note" {
		t.Errorf("links = %v", d.Links)
	}
	back := v.Backlinks("projects/alpha/cache-rules.md")
	if len(back) != 2 { // deploy-order, and agenda's [[cache-rules#Why]]
		t.Errorf("backlinks = %v", back)
	}
	r := v.Note("root-note.md")
	if r == nil || r.Title != "Working style" || r.Type != "" {
		t.Errorf("root note = %+v", r)
	}
}

func TestSearch(t *testing.T) {
	v := open(t)
	got := v.Search("deploy hub", 10)
	if len(got) == 0 || got[0].Path != "projects/alpha/deploy-order.md" {
		t.Errorf("search = %+v", got)
	}
	if len(v.Search("nothing-like-this", 10)) != 0 {
		t.Error("a search for nothing found something")
	}
}

func TestHealth(t *testing.T) {
	v := open(t)
	now := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	h := v.Health(map[string]string{"projects/alpha": "testdata/repo-alpha"}, now)
	has := func(kind, path, what string) bool {
		for _, p := range h {
			if p.Kind == kind && p.Path == path && strings.Contains(p.Text, what) {
				return true
			}
		}
		return false
	}
	if !has(DeadLink, "projects/alpha/deploy-order.md", "missing-note") {
		t.Error("dead link")
	}
	if !has(IndexMissingFile, "projects/alpha/MEMORY.md", "gone-note.md") {
		t.Error("index line with no file")
	}
	if !has(NotIndexed, "projects/alpha/unindexed.md", "MEMORY.md") {
		t.Error("file missing from the index")
	}
	if !has(NearDuplicate, "projects/beta/cache-rules-copy.md", "cache-rules") {
		t.Error("near duplicate")
	}
	if !has(GoneInRepo, "projects/alpha/deploy-order.md", "scripts/old-release.sh") || has(GoneInRepo, "projects/alpha/deploy-order.md", "scripts/release.sh") {
		t.Error("a path that is gone from the repo (and not one that is there)")
	}
	if !has(PastDate, "projects/beta/agenda.md", "2026-09-01") {
		t.Error("a dated ACTIVE note long past")
	}
	idx := v.Indexes()
	if len(idx) != 2 || idx[0].Tokens <= 0 || idx[0].Lines != 3 {
		t.Errorf("indexes = %+v", idx)
	}
}

func TestPathsStayInsideTheVault(t *testing.T) {
	v := open(t)
	if v.Note("../repo-alpha/scripts/release.sh") != nil || v.Note(filepath.Join("projects", "..", "..", "x")) != nil {
		t.Error("read outside the vault")
	}
}

func TestMappingsProvenanceAndWhatEachAgentGets(t *testing.T) {
	vault, _ := filepath.Abs("testdata/vault")
	home := t.TempDir()
	proj := filepath.Join(home, "repo-alpha")
	os.MkdirAll(proj, 0o755)
	mem := filepath.Join(home, ".claude", "projects", encode(proj))
	os.MkdirAll(mem, 0o755)
	os.Symlink(filepath.Join(vault, "projects", "alpha"), filepath.Join(mem, "memory"))
	os.MkdirAll(filepath.Join(home, ".claude", "projects", "-elsewhere", "memory"), 0o755) // not a link into the vault
	maps := Mappings(filepath.Join(home, ".claude"), vault, []string{proj})
	if len(maps) != 1 || maps[0].Folder != "projects/alpha" || maps[0].Project != proj {
		t.Fatalf("mappings = %+v", maps)
	}
	at := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	prov := Provenance(vault, []store.WriteRow{
		{Agent: "claude", Session: "s2", Path: filepath.Join(mem, "memory", "deploy-order.md"), Tool: "Edit", At: at.Add(time.Hour)},
		{Agent: "codex", Session: "s1", Path: filepath.Join(vault, "projects", "alpha", "deploy-order.md"), Tool: "apply_patch", At: at},
		{Agent: "claude", Session: "s3", Path: "/elsewhere/x.md", At: at},
	}, maps)
	if w := prov["projects/alpha/deploy-order.md"]; w.Agent != "claude" || w.Session != "s2" || w.Writes != 2 || len(prov) != 1 {
		t.Errorf("provenance = %+v", prov)
	}
	gets := open(t).For(proj, maps)
	if gets[0].Index != "projects/alpha/MEMORY.md" || gets[0].Notes != 3 || gets[1].Index != "" {
		t.Errorf("gets = %+v", gets)
	}
	// Every agent has a row: one missing would read as not applicable.
	var who []string
	for _, g := range gets {
		who = append(who, g.Agent)
		if g.Agent != "claude" && (g.Index != "" || g.Note == "") {
			t.Errorf("%s gets %+v", g.Agent, g)
		}
	}
	if !slices.Equal(who, agent.IDs) {
		t.Errorf("agents = %v, want %v", who, agent.IDs)
	}
}

// copyVault is the fixture vault in a temp dir: a test that writes never
// writes the fixture, nor any real vault.
func copyVault(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	filepath.WalkDir("testdata/vault", func(p string, d os.DirEntry, err error) error {
		rel, _ := filepath.Rel("testdata/vault", p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, _ := os.ReadFile(p)
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	return dst
}

func TestCandidatesFromCodexAndCopilot(t *testing.T) {
	root := copyVault(t)
	v, _ := Open(root)
	proj := "/home/u/repo-alpha"
	maps := []Mapping{{Folder: "projects/alpha", Project: proj}}
	at := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	ps := []store.PromptRow{
		{Agent: "codex", Session: "c1", Project: proj, At: at, Text: "deploy the hub"},
		{Agent: "codex", Session: "c1", Project: proj, At: at.Add(time.Minute), Text: "no, don't deploy the agents before the hub"},
		{Agent: "claude", Session: "k1", Project: proj, At: at, Text: "x"},
		{Agent: "claude", Session: "k1", Project: proj, At: at.Add(time.Minute), Text: "no, stop that"}, // Claude has its own memory
		{Agent: "copilot", Session: "p1", Project: "/elsewhere", At: at, Text: "y"},
		{Agent: "copilot", Session: "p1", Project: "/elsewhere", At: at.Add(time.Minute), Text: "never use tabs in YAML"},
	}
	cs := v.Candidates(ps, maps, nil)
	if len(cs) != 2 {
		t.Fatalf("candidates = %+v", cs)
	}
	var codex, copilot Candidate
	for _, c := range cs {
		if c.Agent == "codex" {
			codex = c
		} else {
			copilot = c
		}
	}
	if !strings.HasPrefix(codex.Path, "projects/alpha/") || !strings.Contains(codex.Text, "type: feedback") || !strings.Contains(codex.Text, "**Why:**") ||
		!strings.Contains(codex.Text, "[[deploy-order]]") {
		t.Errorf("codex candidate = %+v", codex)
	}
	if !strings.HasPrefix(copilot.Path, "inbox/") {
		t.Errorf("a project with no folder goes to the inbox: %s", copilot.Path)
	}
	if got := v.Candidates(ps, maps, map[string]bool{codex.ID: true}); len(got) != 1 {
		t.Errorf("dismissed came back: %+v", got)
	}

	p, err := v.Preview(codex.Path, codex.Text)
	if err != nil || p.Index != "projects/alpha/MEMORY.md" || !strings.Contains(p.IndexLine, "(") {
		t.Fatalf("preview = %+v %v", p, err)
	}
	if err := v.Write(p); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, codex.Path))
	idx, _ := os.ReadFile(filepath.Join(root, "projects/alpha/MEMORY.md"))
	if string(b) != codex.Text || !strings.Contains(string(idx), p.IndexLine) {
		t.Errorf("note %q, index %q", b, idx)
	}
	if err := v.Write(p); err == nil {
		t.Error("wrote over a note")
	}
	// The index changed since a preview: nothing is written.
	p2, _ := v.Preview("projects/alpha/other.md", "---\nname: other\ndescription: d\n---\nx\n")
	os.WriteFile(filepath.Join(root, "projects/alpha/MEMORY.md"), append(idx, []byte("- [x](x.md) — x\n")...), 0o644)
	if err := v.Write(p2); err == nil {
		t.Error("wrote past a changed index")
	}
	if _, err := os.Stat(filepath.Join(root, "projects/alpha/other.md")); err == nil {
		t.Error("the note was written though its index line was not")
	}
	for _, bad := range []string{"../escape.md", "/etc/x.md", "projects/alpha/../../x.md", "notes.txt"} {
		if _, err := v.Preview(bad, "x"); err == nil {
			t.Errorf("previewed %s", bad)
		}
	}
	out := t.TempDir()
	os.Symlink(out, filepath.Join(root, "linked"))
	if _, err := v.Preview("linked/x.md", "x"); err == nil {
		t.Error("previewed a write through a link out of the vault")
	}
}

func TestSlugKeepsApostropheWords(t *testing.T) {
	for in, want := range map[string]string{
		"No, don't use sudo for this":       "no-dont-use-sudo-for-this",
		"It’s the hub first":                "its-the-hub-first",
		"!!!":                               "note",
		"one two three four five six seven": "one-two-three-four-five-six",
	} {
		if got := slug(in); got != want {
			t.Errorf("slug(%q) = %q, want %q", in, got, want)
		}
	}
}
