package brain

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGraphOfTheTestVault(t *testing.T) {
	v, err := Open("testdata/vault")
	if err != nil {
		t.Fatal(err)
	}
	g := v.Graph(v.Health(nil, time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)))
	if len(g.Nodes) != 8 {
		t.Fatalf("%d nodes", len(g.Nodes))
	}
	var edges []string
	for _, e := range g.Edges {
		a, b := e.From, e.To
		if b < a {
			a, b = b, a
		}
		edges = append(edges, a+" "+b+" "+e.Kind)
	}
	slices.Sort(edges)
	want := []string{
		"projects/alpha/MEMORY.md projects/alpha/cache-rules.md index",
		"projects/alpha/MEMORY.md projects/alpha/deploy-order.md index",
		"projects/alpha/cache-rules.md projects/alpha/deploy-order.md link",
		"projects/alpha/cache-rules.md projects/beta/agenda.md link",
		"projects/alpha/deploy-order.md root-note.md link",
		"projects/beta/MEMORY.md projects/beta/agenda.md index",
	}
	if strings.Join(edges, "\n") != strings.Join(want, "\n") {
		t.Errorf("edges:\n%s", strings.Join(edges, "\n"))
	}
	if len(g.Broken) != 1 || g.Broken[0].From != "projects/alpha/deploy-order.md" || g.Broken[0].Link != "missing-note" {
		t.Errorf("broken = %+v", g.Broken)
	}
	by := map[string]GraphNode{}
	for _, n := range g.Nodes {
		by[n.Path] = n
	}
	if !by["projects/alpha/MEMORY.md"].Index || by["projects/alpha/cache-rules.md"].Index {
		t.Error("index flags")
	}
	if by["projects/alpha/cache-rules.md"].Folder != "projects/alpha" || by["root-note.md"].Folder != "." {
		t.Errorf("folders: %q %q", by["projects/alpha/cache-rules.md"].Folder, by["root-note.md"].Folder)
	}
	if !slices.Contains(by["projects/alpha/unindexed.md"].Problems, NotIndexed) {
		t.Errorf("unindexed problems = %v", by["projects/alpha/unindexed.md"].Problems)
	}
}
