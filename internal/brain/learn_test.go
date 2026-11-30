package brain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/store"
)

const note = "---\nname: n\ndescription: d\n---\nx\n"

func TestNoWriteThroughALink(t *testing.T) {
	root := copyVault(t)
	out := t.TempDir()
	if err := os.Symlink(out, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(out, "outside.md")
	os.WriteFile(target, []byte("- [a](a.md) — a\n"), 0o644)
	os.MkdirAll(filepath.Join(root, "gamma"), 0o755)
	os.Symlink(target, filepath.Join(root, "gamma", "MEMORY.md"))
	v, _ := Open(root)
	if v.Note("gamma/MEMORY.md") != nil {
		t.Error("a linked file is read as a note")
	}
	for _, rel := range []string{"linked/x.md", "linked/newdir/x.md", "gamma/MEMORY.md"} {
		if _, err := v.Preview(rel, note); err == nil {
			t.Errorf("Preview(%s) passed", rel)
		}
		if err := v.Write(Plan{Path: rel, Text: note}); err == nil {
			t.Errorf("Write(%s) passed", rel)
		}
	}
	// The folder's index is a link: the note may be written (gamma is a
	// real folder) but never the line through the link.
	if p, err := v.Preview("gamma/n.md", note); err == nil {
		v.Write(p)
	}
	if b, _ := os.ReadFile(target); strings.Contains(string(b), "n.md") {
		t.Errorf("appended through a linked MEMORY.md: %q", b)
	}
	if es, _ := os.ReadDir(out); len(es) != 1 {
		t.Errorf("something was written outside the vault: %v", es)
	}
}

func TestWriteOnlyWhatPreviewShows(t *testing.T) {
	root := copyVault(t)
	v, _ := Open(root)
	victim := filepath.Join(root, "projects/alpha/deploy-order.md")
	b, _ := os.ReadFile(victim)
	bad := Plan{Path: "inbox/z.md", Text: "x", Index: "projects/alpha/deploy-order.md", IndexLine: "INJECTED", IndexBefore: hash(string(b))}
	if err := v.Write(bad); err == nil {
		t.Error("a plan Preview would not make was written")
	}
	if a, _ := os.ReadFile(victim); string(a) != string(b) {
		t.Error("a note that is no index was changed")
	}
	if _, err := os.Stat(filepath.Join(root, "inbox/z.md")); err == nil {
		t.Error("the note of a refused plan was written")
	}
	// A preview whose index changed afterwards writes nothing at all.
	p, err := v.Preview("projects/alpha/fresh.md", note)
	if err != nil || p.Index == "" {
		t.Fatal(p, err)
	}
	idx := filepath.Join(root, "projects/alpha/MEMORY.md")
	os.WriteFile(idx, []byte("- [x](x.md) — an agent's edit\n"), 0o644)
	if err := v.Write(p); err == nil {
		t.Error("written over an index changed since the preview")
	}
	if _, err := os.Stat(filepath.Join(root, "projects/alpha/fresh.md")); err == nil {
		t.Error("the note was left without its index line")
	}
}

func TestCandidatesNewestFirstWithQuotedDescription(t *testing.T) {
	v := open(t)
	at := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	var ps []store.PromptRow
	for i, text := range []string{"No, never use tabs in YAML: use spaces.", "No, don't use sudo here. Always install to ~/.local."} {
		ps = append(ps,
			store.PromptRow{Agent: "codex", Session: "s", Project: "/p", At: at.Add(time.Duration(2*i) * time.Hour), Text: "do it"},
			store.PromptRow{Agent: "codex", Session: "s", Project: "/p", At: at.Add(time.Duration(2*i+1) * time.Hour), Text: text})
	}
	cs := v.Candidates(ps, nil, nil)
	if len(cs) != 2 {
		t.Fatalf("%d candidates", len(cs))
	}
	if !strings.Contains(cs[0].Text, "sudo") {
		t.Errorf("not newest first: %q", cs[0].Excerpt)
	}
	n := &Note{}
	fm := cs[1].Text[4 : strings.Index(cs[1].Text[4:], "\n---")+4]
	front(n, fm)
	if !strings.Contains(fm, "description: '") || n.Description != "Never use tabs in YAML: use spaces." {
		t.Errorf("description %q from %q", n.Description, fm)
	}
}

func TestHealthIsOnePerProblemAndReadsMarkersOnly(t *testing.T) {
	root := copyVault(t)
	repo := t.TempDir()
	os.WriteFile(filepath.Join(root, "projects/alpha/twice.md"), []byte("see `a/b.go` and again `a/b.go`\nan interactive run, next week, todos 2020-01-01\n"), 0o644)
	os.WriteFile(filepath.Join(root, "projects/alpha/MEMORY.md"), []byte("- [Twice](twice.md#top) — t\n- [[cache-rules]]\n- [Deploy](deploy%2Dorder.md) — d\n- [Un](unindexed.md) — u\n"), 0o644)
	v, _ := Open(root)
	seen := map[string]bool{}
	for _, p := range v.Health(map[string]string{"projects/alpha": repo}, time.Now()) {
		if seen[p.Path+p.Text] {
			t.Errorf("twice: %+v", p)
		}
		seen[p.Path+p.Text] = true
		if p.Kind == PastDate && p.Path == "projects/alpha/twice.md" {
			t.Errorf("ordinary words read as a marker: %+v", p)
		}
		if p.Path == "projects/alpha/MEMORY.md" || (p.Kind == NotIndexed && strings.HasPrefix(p.Path, "projects/alpha/")) {
			t.Errorf("index forms not read: %+v", p)
		}
	}
}
