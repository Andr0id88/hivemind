package brain

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tidyVault(t *testing.T, files map[string]string) *Vault {
	t.Helper()
	root := t.TempDir()
	for rel, text := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	v, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func tagged(name, desc string) string {
	return "---\nname: " + name + "\ndescription: " + desc + "\ntags:\n- memory\n- x\n---\n\nbody\n"
}

func lines(n int) string { return strings.Repeat("- [a](a.md)\n", n) }

func problems(h []Problem, kind string) map[string]string {
	out := map[string]string{}
	for _, p := range h {
		if p.Kind == kind {
			out[p.Path] = p.Text
		}
	}
	return out
}

func TestHealthIndexOverBudget(t *testing.T) {
	v := tidyVault(t, map[string]string{
		"a.md":                 tagged("a", "alpha one"),
		"MEMORY.md":            lines(IndexBudgetLines - 1),
		"p/full/a.md":          tagged("a", "alpha two"),
		"p/full/MEMORY.md":     lines(IndexBudgetLines),
		"p/over/a.md":          tagged("a", "alpha three"),
		"p/over/MEMORY.md":     lines(IndexBudgetLines + 10),
		"p/cut/a.md":           tagged("a", "alpha four"),
		"p/cut/MEMORY.md":      lines(IndexLoadLines + 1),
		"p/big/a.md":           tagged("a", "alpha five"),
		"p/big/MEMORY.md":      "- [a](a.md)\n" + strings.Repeat("y", IndexLoadBytes) + "\n",
		"_templates/MEMORY.md": lines(IndexLoadLines + 1),
	})
	got := problems(v.Health(nil, time.Now()), IndexOverBudget)
	if len(got) != 4 {
		t.Fatalf("over budget: %v", got)
	}
	if !strings.Contains(got["p/full/MEMORY.md"], "150 lines") || strings.Contains(got["p/full/MEMORY.md"], "truncated") {
		t.Errorf("full: %q", got["p/full/MEMORY.md"])
	}
	if !strings.Contains(got["p/over/MEMORY.md"], "160 lines") {
		t.Errorf("over: %q", got["p/over/MEMORY.md"])
	}
	for _, p := range []string{"p/cut/MEMORY.md", "p/big/MEMORY.md"} {
		if !strings.Contains(got[p], "truncated: Claude does not load the end") {
			t.Errorf("%s: %q", p, got[p])
		}
	}
	for _, p := range v.Health(nil, time.Now()) {
		if p.Kind == IndexOverBudget && p.Fix != "Tidy it: merge or move notes." {
			t.Errorf("fix %q", p.Fix)
		}
	}
}

func TestHealthMissingMemoryTag(t *testing.T) {
	v := tidyVault(t, map[string]string{
		"MEMORY.md": "- [a](a.md)\n- [b](b.md)\n- [c](c.md)\n- [d](d.md)\n- [e](e.md)\n",
		"a.md":      tagged("a", "the first thing"),
		"b.md":      "---\nname: b\ndescription: the second thing\ntags: [memory, k8s]\n---\nbody\n",
		"c.md":      "---\nname: c\ndescription: the third thing\ntags:\n  - kubernetes\nmetadata:\n  type: project\n---\nbody\n",
		"d.md":      "# D\n\nno frontmatter at all\n",
		"e.md":      "---\nname: e\ndescription: the fifth thing\ntags: memory\n---\nbody\n",
		"Home.md":   "# Home\n",
		"_tpl/t.md": "---\nname: t\n---\n{{title}}\n",
	})
	got := problems(v.Health(nil, time.Now()), MissingMemoryTag)
	if len(got) != 2 || got["c.md"] == "" || got["d.md"] == "" {
		t.Fatalf("missing tag: %v", got)
	}
	if n := v.Note("c.md"); n == nil || len(n.Tags) != 1 || n.Tags[0] != "kubernetes" || n.Type != "project" {
		t.Fatalf("c.md read as %+v", n)
	}
}

// Home.md at the root and any "_" folder (Obsidian's templates) are no
// memories: not in the graph, the health checks, the related notes or the
// indexes.
func TestNonMemoriesAreLeftOut(t *testing.T) {
	v := tidyVault(t, map[string]string{
		"MEMORY.md":            "- [kube](kube.md)\n",
		"kube.md":              tagged("kube", "kubernetes cluster upgrade gotchas"),
		"Home.md":              "---\ndescription: kubernetes cluster upgrade gotchas dashboard\n---\n# Home\n[[nowhere]]\n",
		"_templates/memory.md": "---\nname: memory\ndescription: kubernetes cluster upgrade gotchas template\n---\n[[{{link}}]]\n",
		"_templates/MEMORY.md": "- [gone](gone.md)\n",
		"notes/Home.md":        tagged("home", "a project note named home"),
		"notes/MEMORY.md":      "- [Home](Home.md)\n",
	})
	for _, p := range v.Health(nil, time.Now()) {
		if !IsMemory(p.Path) {
			t.Errorf("a problem of a non-memory: %+v", p)
		}
	}
	g := v.Graph(nil)
	for _, n := range g.Nodes {
		if !IsMemory(n.Path) {
			t.Errorf("graph node %s", n.Path)
		}
	}
	for _, b := range g.Broken {
		if !IsMemory(b.From) {
			t.Errorf("broken link from %s", b.From)
		}
	}
	for _, e := range g.Edges {
		if !IsMemory(e.From) || !IsMemory(e.To) {
			t.Errorf("edge %+v", e)
		}
	}
	if !hasNode(g, "notes/Home.md") {
		t.Error("a Home.md in a project folder is a memory")
	}
	for _, n := range v.RelatedNotes("kubernetes cluster upgrade gotchas dashboard template", 10) {
		if !IsMemory(n.Path) {
			t.Errorf("related %s", n.Path)
		}
	}
	if n, _ := v.Nearest("kubernetes cluster upgrade gotchas template"); n == nil || n.Path != "kube.md" {
		t.Errorf("nearest %v", n)
	}
	for _, i := range v.Indexes() {
		if strings.HasPrefix(path.Dir(i.Path), "_") {
			t.Errorf("index %s", i.Path)
		}
	}
}

func hasNode(g Graph, p string) bool {
	for _, n := range g.Nodes {
		if n.Path == p {
			return true
		}
	}
	return false
}

func TestIsMemory(t *testing.T) {
	for p, want := range map[string]bool{
		"Home.md": false, "_templates/x.md": false, "projects/_drafts/x.md": false,
		"notes/Home.md": true, "MEMORY.md": true, "projects/a/b.md": true, "home.md": true,
	} {
		if IsMemory(p) != want {
			t.Errorf("IsMemory(%s) = %v", p, !want)
		}
	}
}

// Non-memories are also left out of the related links of a learned rule,
// of backlinks and of what each agent gets in a directory.
func TestNonMemoriesLeftOutOfRelatedBacklinksAndFor(t *testing.T) {
	v := tidyVault(t, map[string]string{
		"MEMORY.md":          "- [kube](kube.md)\n",
		"kube.md":            tagged("kube", "kubernetes cluster upgrade gotchas"),
		"Home.md":            "---\ndescription: kubernetes cluster upgrade gotchas\n---\n[[kube]]\n",
		"_templates/kube.md": "---\nname: tkube\ndescription: kubernetes cluster upgrade gotchas\n---\n[[kube]]\n",
		"other.md":           tagged("other", "links to kube") + "[[kube]]\n",
	})
	for _, r := range v.related("kubernetes cluster upgrade gotchas") {
		if r != "kube" {
			t.Errorf("related %s", r)
		}
	}
	if bs := v.Backlinks("kube.md"); len(bs) != 1 || bs[0].Path != "other.md" {
		t.Errorf("backlinks %v", bs)
	}
	if n := len(v.Memories()); n != 3 {
		t.Errorf("memories %d", n)
	}
	gets := v.For("/p", []Mapping{{Folder: ".", Project: "/p", Link: "l"}})
	if gets[0].Notes != 2 {
		t.Errorf("notes for /p: %+v", gets[0])
	}
}

// A note left out of a full index is not told to get a line there.
func TestNotIndexedInAFullIndexSaysTidy(t *testing.T) {
	v := tidyVault(t, map[string]string{
		"MEMORY.md": lines(IndexBudgetLines),
		"a.md":      tagged("a", "alpha"),
		"b.md":      tagged("b", "beta"),
	})
	for _, p := range v.Health(nil, time.Now()) {
		if p.Kind == NotIndexed && p.Path == "b.md" {
			if !strings.Contains(p.Fix, "Tidy MEMORY.md") {
				t.Errorf("fix %q", p.Fix)
			}
			return
		}
	}
	t.Error("b.md is not indexed")
}
