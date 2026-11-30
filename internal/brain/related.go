package brain

import (
	"path"
	"sort"
)

// RelatedNotes are the n notes whose description and title words show up
// most in text, as a share of the note's own words: a long digest holds
// many words, so this is not jaccard. Indexes are left out.
func (v *Vault) RelatedNotes(text string, n int) []*Note {
	in := map[string]bool{}
	for _, w := range words(text) {
		in[w] = true
	}
	type hit struct {
		n     *Note
		score float64
	}
	var hits []hit
	for _, note := range v.Notes {
		if path.Base(note.Path) == "MEMORY.md" || !IsMemory(note.Path) {
			continue
		}
		ws := words(note.Description + " " + note.Title)
		if len(ws) == 0 {
			continue
		}
		seen, found := map[string]bool{}, 0
		for _, w := range ws {
			if len(w) > 3 && !seen[w] {
				seen[w] = true
				if in[w] {
					found++
				}
			}
		}
		if len(seen) > 0 && found >= 2 {
			hits = append(hits, hit{note, float64(found) / float64(len(seen))})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	var out []*Note
	for i := 0; i < len(hits) && i < n; i++ {
		out = append(out, hits[i].n)
	}
	return out
}

// Nearest is the note that says most nearly what text says, as Health's
// near-duplicate check measures it.
func (v *Vault) Nearest(text string) (*Note, float64) {
	ws := words(text)
	var best *Note
	score := 0.0
	for _, n := range v.Notes {
		if path.Base(n.Path) == "MEMORY.md" || !IsMemory(n.Path) {
			continue
		}
		if s := jaccard(ws, words(n.Description+" "+n.Title)); s > score {
			best, score = n, s
		}
	}
	return best, score
}

// Similar is how nearly two texts say the same, 0 to 1.
func Similar(a, b string) float64 { return jaccard(words(a), words(b)) }

// Hash is a text's sha256, hex.
func Hash(s string) string { return hash(s) }
