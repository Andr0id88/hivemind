package brain

import (
	"path"
	"sort"
)

// GraphNode is one note as the graph draws it.
type GraphNode struct {
	Path     string   `json:"path"`
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Type     string   `json:"type"`
	Folder   string   `json:"folder"` // the note's directory: its project's cluster ("." at the top)
	Index    bool     `json:"index"`  // a MEMORY.md
	Problems []string `json:"problems"`
}

// GraphEdge joins two notes: a [[link]] ("link") or a MEMORY.md line
// pointing at a note ("index"). One per pair and kind, either direction.
type GraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

// BrokenLink is a [[link]] that names no note.
type BrokenLink struct {
	From string `json:"from"`
	Link string `json:"link"`
}

// Graph is the vault as a graph: its notes, what joins them, and the links
// that lead nowhere. problems are Health's, attached to their notes.
type Graph struct {
	Nodes  []GraphNode  `json:"nodes"`
	Edges  []GraphEdge  `json:"edges"`
	Broken []BrokenLink `json:"broken"`
}

func (v *Vault) Graph(problems []Problem) Graph {
	kinds := map[string][]string{}
	for _, p := range problems {
		kinds[p.Path] = append(kinds[p.Path], p.Kind)
	}
	g := Graph{Nodes: []GraphNode{}, Edges: []GraphEdge{}, Broken: []BrokenLink{}}
	notes := v.Memories()
	sort.Slice(notes, func(i, j int) bool { return notes[i].Path < notes[j].Path })
	seen := map[string]bool{}
	edge := func(a, b, kind string) {
		if a == b || !IsMemory(b) {
			return
		}
		lo, hi := a, b
		if hi < lo {
			lo, hi = hi, lo
		}
		if k := lo + "\x00" + hi + "\x00" + kind; !seen[k] {
			seen[k] = true
			g.Edges = append(g.Edges, GraphEdge{From: a, To: b, Kind: kind})
		}
	}
	for _, n := range notes {
		index := path.Base(n.Path) == "MEMORY.md"
		ps := kinds[n.Path]
		if ps == nil {
			ps = []string{}
		}
		g.Nodes = append(g.Nodes, GraphNode{Path: n.Path, Name: n.Name, Title: n.Title, Type: n.Type, Folder: path.Dir(n.Path), Index: index, Problems: ps})
		for _, l := range n.Links {
			if t := v.Resolve(n, l); t != nil {
				edge(n.Path, t.Path, "link")
			} else {
				g.Broken = append(g.Broken, BrokenLink{From: n.Path, Link: l})
			}
		}
		if index {
			for _, m := range indexLine.FindAllStringSubmatch(n.body, -1) {
				if t := v.Note(path.Join(path.Dir(n.Path), m[1])); t != nil {
					edge(n.Path, t.Path, "index")
				}
			}
		}
	}
	return g
}
