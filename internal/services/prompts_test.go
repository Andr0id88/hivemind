package services

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/prompts"
	"github.com/Andr0id88/hivemind/internal/worklist"
)

func TestPromptServiceKeepsUseOutOfTheFile(t *testing.T) {
	dir := t.TempDir()
	p := prefs.Open(filepath.Join(t.TempDir(), "prefs.json"))
	s := &PromptService{prefs: p, marks: worklist.OpenMarks(filepath.Join(t.TempDir(), "marks.json")), dir: func() string { return dir }}
	saved, err := s.Save(prompts.Prompt{Name: "Review", Text: "Review {{area}}"}, prompts.Stamp{})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(filepath.Join(dir, saved.ID+".md"))
	if err := s.Used(saved.ID, map[string]string{"area": "auth"}); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, saved.ID+".md"))
	if string(before) != string(after) {
		t.Error("using a prompt changed its file")
	}
	l, err := s.List()
	if err != nil || !l.Exists || len(l.Prompts) != 1 || l.Prompts[0].Last["area"] != "auth" || l.Prompts[0].Used == "" {
		t.Errorf("list = %+v, %v", l, err)
	}
}

func TestPromptServiceMissingFolderIsNotAnError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none")
	s := &PromptService{prefs: prefs.Open(filepath.Join(t.TempDir(), "p.json")), marks: worklist.OpenMarks(filepath.Join(t.TempDir(), "m.json")), dir: func() string { return missing }}
	l, err := s.List()
	if err != nil || l.Exists || l.Dir != missing || len(l.Prompts) != 0 {
		t.Fatalf("list = %+v, %v", l, err)
	}
	if err := s.CreateFolder(); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.List(); !l.Exists {
		t.Error("folder not created")
	}
}

// A prompt written in nvim (or by git pull in dotfiles) reaches the window
// without a reload: the watcher says so once the writes settle.
func TestPromptFolderChangesAreAnnounced(t *testing.T) {
	dir := t.TempDir()
	told := make(chan struct{}, 8)
	s := &PromptService{prefs: prefs.Open(filepath.Join(t.TempDir(), "p.json")), dir: func() string { return dir },
		emit: func() { told <- struct{}{} }}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.watch(ctx)
	wait := func(what string) {
		t.Helper()
		select {
		case <-told:
		case <-time.After(3 * time.Second):
			t.Fatalf("no event after %s", what)
		}
	}
	wait("watching started")
	os.WriteFile(filepath.Join(dir, "new.md"), []byte("x"), 0o644)
	wait("a new file")
	os.Remove(filepath.Join(dir, "new.md"))
	wait("a removed file")
}

// Open in your editor runs $VISUAL, else $EDITOR, else nvim, on the file;
// the variable may carry arguments, the path is one quoted word.
func TestEditorCommand(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{map[string]string{"VISUAL": "code --wait", "EDITOR": "vim"}, "code --wait '/p/my prompts/a.md'"},
		{map[string]string{"EDITOR": "vim"}, "vim '/p/my prompts/a.md'"},
		{map[string]string{}, "nvim '/p/my prompts/a.md'"},
	} {
		if got := editorCommand(env(c.env), "/p/my prompts/a.md"); got != c.want {
			t.Errorf("%v: %q, want %q", c.env, got, c.want)
		}
	}
	if n := editorName(env(map[string]string{"EDITOR": "/usr/bin/nvim -u x"})); n != "nvim" {
		t.Errorf("name = %q", n)
	}
}

// The window names a prompt by id; the path is worked out here, inside the
// folder, so nothing outside it can be opened.
func TestOpenInEditorRefusesWhatIsNotAPrompt(t *testing.T) {
	dir := t.TempDir()
	s := &PromptService{prefs: prefs.Open(filepath.Join(t.TempDir(), "p.json")), dir: func() string { return dir }}
	for _, id := range []string{"../x", "", "missing"} {
		if _, err := s.OpenInEditor(id); err == nil {
			t.Errorf("OpenInEditor(%q) accepted", id)
		}
	}
}

// Favourites and what was typed are kept in marks.json: a value of any
// length survives (prefs.json stops at 256 bytes, which v0.7.0 hit), and
// values v0.7.0 kept in prefs are still read.
func TestPromptFavouritesAndLongValues(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	p := prefs.Open(filepath.Join(data, "prefs.json"))
	s := &PromptService{prefs: p, marks: worklist.OpenMarks(filepath.Join(data, "marks.json")), dir: func() string { return dir }}
	a, _ := s.Save(prompts.Prompt{Name: "Debug", Text: "symptom {{symptom}}"}, prompts.Stamp{})
	b, _ := s.Save(prompts.Prompt{Name: "Old", Text: "x {{area}}"}, prompts.Stamp{})
	p.Set("prompt."+b.ID+".values", `{"area":"auth"}`) // as v0.7.0 left it
	if err := s.Favourite(a.ID, true); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("pods crash after the upgrade; ", 30)
	if err := s.Used(a.ID, map[string]string{"symptom": long}); err != nil {
		t.Fatal(err)
	}
	l, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]SavedPromptView{}
	for _, v := range l.Prompts {
		got[v.ID] = v
	}
	if !got[a.ID].Fav || got[b.ID].Fav {
		t.Errorf("favourites: %v %v", got[a.ID].Fav, got[b.ID].Fav)
	}
	if got[a.ID].Last["symptom"] != long || got[a.ID].Used == "" {
		t.Errorf("a long value was lost: %d bytes kept", len(got[a.ID].Last["symptom"]))
	}
	if got[b.ID].Last["area"] != "auth" {
		t.Errorf("v0.7.0's values not read: %+v", got[b.ID].Last)
	}
}
