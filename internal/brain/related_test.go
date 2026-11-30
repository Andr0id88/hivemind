package brain

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRelatedNotesAndNearest(t *testing.T) {
	dir := t.TempDir()
	put := func(name, desc string) {
		os.WriteFile(filepath.Join(dir, name), []byte("---\nname: "+name+"\ndescription: "+desc+"\n---\nbody\n"), 0o644)
	}
	put("flaky.md", "internal/hive TestCancel TempDir cleanup race on CI; rerun the failed job")
	put("tmux.md", "UI tests can switch the real tmux client")
	put("MEMORY.md", "flaky TestCancel rerun")
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	rel := v.RelatedNotes("USER: TestCancel failed again on CI, a TempDir race. ERROR: cleanup", 3)
	if len(rel) == 0 || rel[0].Path != "flaky.md" {
		t.Fatalf("related = %v", rel)
	}
	for _, n := range rel {
		if n.Path == "MEMORY.md" {
			t.Fatal("an index is never a related note")
		}
	}
	n, s := v.Nearest("TestCancel TempDir cleanup race on CI; rerun the failed job in internal/hive")
	if n == nil || n.Path != "flaky.md" || s < 0.75 {
		t.Fatalf("nearest = %v %.2f", n, s)
	}
}
