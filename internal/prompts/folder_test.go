package prompts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveNewDerivesAUniqueID(t *testing.T) {
	f := Folder{Dir: t.TempDir()}
	a, err := f.Save(Prompt{Name: "Review a Branch!", Text: "x"}, Stamp{})
	if err != nil || a.ID != "review-a-branch" {
		t.Fatalf("first = %+v, %v", a, err)
	}
	b, _ := f.Save(Prompt{Name: "review a branch", Text: "y"}, Stamp{})
	if b.ID != "review-a-branch-2" {
		t.Errorf("second id = %q", b.ID)
	}
	all, err := f.List()
	if err != nil || len(all) != 2 || all[0].ID != "review-a-branch" {
		t.Errorf("list = %+v, %v", all, err)
	}
}

func TestSaveRefusesAFileChangedOnDisk(t *testing.T) {
	f := Folder{Dir: t.TempDir()}
	p, _ := f.Save(Prompt{Name: "n", Text: "one"}, Stamp{})
	got, _ := f.Get(p.ID)
	// nvim writes the file while the editor dialog is open
	time.Sleep(10 * time.Millisecond)
	os.WriteFile(filepath.Join(f.Dir, p.ID+".md"), []byte("---\nname: n\n---\nedited in nvim, longer\n"), 0o644)
	got.Text = "from the app"
	if _, err := f.Save(got, got.Stamp); !errors.Is(err, ErrChanged) {
		t.Fatalf("save over a changed file: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(f.Dir, p.ID+".md")); !strings.Contains(string(b), "nvim") {
		t.Error("the nvim edit was overwritten")
	}
	if err := f.Delete(p.ID, got.Stamp); !errors.Is(err, ErrChanged) {
		t.Errorf("delete of a changed file: %v", err)
	}
}

func TestBrokenFilesAreListedWithAReason(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "typo.md"), []byte("---\nname Review\n---\nx"), 0o644)
	os.WriteFile(filepath.Join(d, "huge.md"), []byte(strings.Repeat("x", MaxFile+1)), 0o644)
	os.WriteFile(filepath.Join(d, "notes.txt"), []byte("not a prompt"), 0o644)
	os.Mkdir(filepath.Join(d, "sub"), 0o755)
	all, err := (Folder{Dir: d}).List()
	if err != nil || len(all) != 2 {
		t.Fatalf("list = %+v, %v", all, err)
	}
	for _, p := range all {
		if p.Broken == "" {
			t.Errorf("%s listed as fine", p.ID)
		}
	}
}

func TestFolderWorksThroughASymlinkedDirectory(t *testing.T) {
	real, outside := t.TempDir(), t.TempDir()
	link := filepath.Join(t.TempDir(), "prompts")
	os.Symlink(real, link) // as stow links ~/.config/hivemind/prompts
	f := Folder{Dir: link}
	if _, err := f.Save(Prompt{Name: "linked", Text: "x"}, Stamp{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(real, "linked.md")); err != nil {
		t.Error("not written through the link")
	}
	os.WriteFile(filepath.Join(outside, "secret.md"), []byte("secret"), 0o644)
	os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(real, "escape.md"))
	all, _ := f.List()
	for _, p := range all {
		if p.ID == "escape" && (p.Broken == "" || p.Text != "") {
			t.Errorf("a symlinked file leaving the folder was read: %+v", p)
		}
	}
	if _, err := f.Get("../" + filepath.Base(outside) + "/secret"); err == nil {
		t.Error("an id with a path was read")
	}
}

func TestMissingFolder(t *testing.T) {
	f := Folder{Dir: filepath.Join(t.TempDir(), "none")}
	if _, err := f.List(); !errors.Is(err, ErrNoFolder) {
		t.Fatalf("list of a missing folder: %v", err)
	}
	if err := f.Create(); err != nil {
		t.Fatal(err)
	}
	if all, err := f.List(); err != nil || len(all) != 0 {
		t.Errorf("after create: %v %v", all, err)
	}
}

func TestResolveDir(t *testing.T) {
	home, _ := os.UserHomeDir()
	if got := ResolveDir("~/x/p"); got != filepath.Join(home, "x/p") {
		t.Errorf("~ = %q", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "/cfg")
	if got := ResolveDir(""); got != "/cfg/hivemind/prompts" {
		t.Errorf("default = %q", got)
	}
}

// The window holds a stamp as a JavaScript number: it must survive the trip
// (a float64), or every save of an existing prompt reads as "changed".
func TestStampSurvivesAJavaScriptNumber(t *testing.T) {
	f := Folder{Dir: t.TempDir()}
	p, _ := f.Save(Prompt{Name: "n", Text: "one"}, Stamp{})
	got, _ := f.Get(p.ID)
	b, _ := json.Marshal(got.Stamp)
	var js map[string]float64 // what the window keeps
	json.Unmarshal(b, &js)
	back, _ := json.Marshal(js)
	var seen Stamp
	if err := json.Unmarshal(back, &seen); err != nil {
		t.Fatal(err)
	}
	got.Text = "two"
	if _, err := f.Save(got, seen); err != nil {
		t.Errorf("save with the stamp the window sent back: %v (sent %+v, kept %+v)", err, got.Stamp, seen)
	}
}
