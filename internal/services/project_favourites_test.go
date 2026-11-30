package services

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/worklist"
)

// Project favourites keep the order they were starred in; a folder that is
// gone is left out of the list but kept, so it returns when the folder does.
func TestProjectFavourites(t *testing.T) {
	dir := t.TempDir()
	hub, err := overview.Open(overview.Paths{Data: dir, Cache: filepath.Join(dir, "c.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Close()
	s := NewSessionsService(hub)
	s.marks = worklist.OpenMarks(filepath.Join(dir, "marks.json"))
	a, b, c := filepath.Join(dir, "nova-center"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	for _, d := range []string{a, b, c} {
		os.Mkdir(d, 0o755)
	}
	toggle := func(d string, want ProjectStar) {
		t.Helper()
		got, err := s.ToggleProjectFavourite(d)
		if err != nil || got != want {
			t.Fatalf("toggle %s = %+v, %v; want %+v", d, got, err, want)
		}
	}
	toggle(b, ProjectStar{Dir: b, On: true})
	toggle(a+"/", ProjectStar{Dir: a, On: true}) // a trailing slash is the same folder
	toggle(c, ProjectStar{Dir: c, On: true})
	toggle(c, ProjectStar{Dir: c, On: false})
	if got, want := s.ProjectFavourites(), []string{b, a}; !reflect.DeepEqual(got, want) {
		t.Errorf("favourites = %v, want %v", got, want)
	}
	os.Remove(b)
	if got, want := s.ProjectFavourites(), []string{a}; !reflect.DeepEqual(got, want) {
		t.Errorf("with b gone: %v, want %v", got, want)
	}
	os.Mkdir(b, 0o755)
	if got, want := s.ProjectFavourites(), []string{b, a}; !reflect.DeepEqual(got, want) {
		t.Errorf("with b back: %v, want %v", got, want)
	}
	toggle(b, ProjectStar{Dir: b, On: false})
	toggle(b, ProjectStar{Dir: b, On: true})
	if got, want := s.ProjectFavourites(), []string{a, b}; !reflect.DeepEqual(got, want) {
		t.Errorf("restarred b goes last: %v, want %v", got, want)
	}
	// A starred folder that is gone can still be unstarred.
	os.Remove(a)
	toggle(a, ProjectStar{Dir: a, On: false})
	os.Mkdir(a, 0o755)
	if got, want := s.ProjectFavourites(), []string{b}; !reflect.DeepEqual(got, want) {
		t.Errorf("after unstarring a while gone: %v, want %v", got, want)
	}
	if _, err := s.ToggleProjectFavourite(filepath.Join(dir, "nowhere")); err == nil {
		t.Error("a missing folder was starred")
	}
	if _, err := s.ToggleProjectFavourite("  "); err == nil {
		t.Error("an empty folder was starred")
	}
}
