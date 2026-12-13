package handover

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/launch"
)

func TestStartMakesAPrivateDirectoryWithTheBrief(t *testing.T) {
	root := filepath.Join(t.TempDir(), "handovers")
	h, err := Start(root, Request{From: "claude", To: "codex", Dir: "/repo", Task: "make three backgrounds", Files: []string{"/repo/a.svelte"}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(h.Dir)
	if st.Mode().Perm() != 0o700 {
		t.Errorf("dir mode %v; want 0700", st.Mode().Perm())
	}
	bst, _ := os.Stat(filepath.Join(h.Dir, "brief.md"))
	if bst.Mode().Perm() != 0o600 {
		t.Errorf("brief mode %v; want 0600", bst.Mode().Perm())
	}
	if ents, err := os.ReadDir(h.Out); err != nil || len(ents) != 0 {
		t.Errorf("out/ = %v, %v; want empty", ents, err)
	}
	b, _ := os.ReadFile(filepath.Join(h.Dir, "brief.md"))
	brief := string(b)
	for _, want := range []string{"make three backgrounds", "/repo/a.svelte", h.Out + "/", "copy it into " + h.Out, filepath.Join(h.Dir, "result.md"), "touch " + filepath.Join(h.Dir, "done")} {
		if !strings.Contains(brief, want) {
			t.Errorf("brief lacks %q:\n%s", want, brief)
		}
	}
	if strings.Index(brief, "result.md") > strings.Index(brief, "touch ") {
		t.Error("the brief asks for done before result.md")
	}
}

// opencode cannot be given the handover directory, so it is refused before
// anything is made.
func TestStartRefusesOpencode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "handovers")
	if _, err := Start(root, Request{From: "claude", To: "opencode", Dir: "/repo", Task: "make three backgrounds"}, time.Now()); !errors.Is(err, launch.ErrNoAddDirs) {
		t.Fatalf("Start to opencode: %v; want launch.ErrNoAddDirs", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("made %s for a handover that cannot open: %v", root, err)
	}
}

func TestPruneTakesOnlyOldHandoverDirectories(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	old, fresh := filepath.Join(root, "h-old"), filepath.Join(root, "h-new")
	os.Mkdir(old, 0o700)
	os.Mkdir(fresh, 0o700)
	os.WriteFile(filepath.Join(root, "stray.txt"), nil, 0o600)
	os.Chtimes(old, now.Add(-Keep-time.Hour), now.Add(-Keep-time.Hour))
	os.Chtimes(filepath.Join(root, "stray.txt"), now.Add(-Keep-time.Hour), now.Add(-Keep-time.Hour))
	if n := Prune(root, now); n != 1 {
		t.Errorf("pruned %d; want 1", n)
	}
	for p, want := range map[string]bool{old: false, fresh: true, filepath.Join(root, "stray.txt"): true} {
		if _, err := os.Stat(p); (err == nil) != want {
			t.Errorf("%s exists = %v; want %v", p, err == nil, want)
		}
	}
}

func TestLoadRefusesIDsThatLeaveTheRoot(t *testing.T) {
	for _, id := range []string{"../x", "h-1/../../etc", "", "/abs"} {
		if _, err := Load(t.TempDir(), id); err == nil {
			t.Errorf("Load(%q) accepted", id)
		}
	}
}

func TestStartedReadsTheHandoverTimeFromItsID(t *testing.T) {
	got, err := Started(Handover{ID: "h-20261114-122344-0109848c"})
	want := time.Date(2026, 11, 14, 12, 23, 44, 0, time.Local)
	if err != nil || !got.Equal(want) {
		t.Fatalf("got %v %v, want %v", got, err, want)
	}
	if _, err := Started(Handover{ID: "not-an-id"}); err == nil {
		t.Fatal("parsed a malformed id")
	}
}
