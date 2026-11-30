package worklist

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/store"
)

func si(id string, prompts int, auto bool, project string) store.SessionInfo {
	return store.SessionInfo{Agent: "claude", ID: id, Prompts: prompts, Automated: auto, Project: project}
}

func ids(es []Entry) string {
	var out []string
	for _, e := range es {
		s := e.ID
		if e.Fav {
			s += "*"
		}
		if e.Short {
			s += "~"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

var all = func(store.SessionInfo) bool { return true }

func TestYourWorkFirstThenShort(t *testing.T) {
	listed := []store.SessionInfo{si("review", 1, false, "/p"), si("guardian", 42, true, "/p"), si("scaling", 284, false, "/p"), si("q", 2, false, "/p"), si("setup", 3, false, "/p")}
	got := Arrange(listed, nil, nil, all)
	if ids(got) != "scaling setup review~ guardian~ q~" {
		t.Errorf("order = %s", ids(got))
	}
}

func TestFavouritesComeFirstInTheirOrderAndAreNeverShort(t *testing.T) {
	listed := []store.SessionInfo{si("a", 10, false, "/p"), si("b", 1, false, "/p"), si("c", 10, false, "/p")}
	got := Arrange(listed, []string{"claude/c", "claude/b"}, nil, all)
	if ids(got) != "c* b* a" {
		t.Errorf("order = %s", ids(got))
	}
}

func TestFavouriteOutsideTheLimitIsShown(t *testing.T) {
	old := si("novastack", 958, false, "/repo/novastack")
	lookup := func(agent, id string) (store.SessionInfo, bool) { return old, id == "novastack" }
	got := Arrange([]store.SessionInfo{si("new", 5, false, "/repo/x")}, []string{"claude/novastack"}, lookup, all)
	if ids(got) != "novastack* new" {
		t.Errorf("order = %s", ids(got))
	}
	scoped := Arrange([]store.SessionInfo{si("new", 5, false, "/repo/x")}, []string{"claude/novastack"}, lookup,
		func(s store.SessionInfo) bool { return strings.HasPrefix(s.Project, "/repo/x") })
	if ids(scoped) != "new" {
		t.Errorf("a favourite from another project leaked in: %s", ids(scoped))
	}
}

func TestFavouriteOfAGoneSessionIsSkipped(t *testing.T) {
	lookup := func(string, string) (store.SessionInfo, bool) { return store.SessionInfo{}, false }
	if got := Arrange(nil, []string{"claude/gone"}, lookup, all); len(got) != 0 {
		t.Errorf("got %s", ids(got))
	}
}

func TestFavouritesAndUseAreKeptAcrossRuns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "marks.json")
	m := OpenMarks(path)
	m.SetFav(SessionFavs, "claude/a", true)
	m.SetFav(SessionFavs, "claude/b", true)
	m.SetFav(SessionFavs, "claude/a", true) // again: keeps its place
	if got := strings.Join(m.Favs(SessionFavs), ","); got != "claude/a,claude/b" {
		t.Errorf("favs = %s", got)
	}
	m.SetFav(SessionFavs, "claude/a", false)
	// Many favourites and long values: prefs.json caps a value at 256 bytes,
	// this file must not.
	for i := range 60 {
		m.SetFav(SessionFavs, fmt.Sprintf("codex/01a1100d-7a95-7de0-82b6-d554b80c%04d", i), true)
	}
	long := strings.Repeat("the pods crash after the upgrade ", 40)
	if err := m.SetUsed("a-prompt-with-a-rather-long-name-that-goes-on-and-on-for-a-while", map[string]string{"symptom": long}, "2026-10-06T10:00:00Z"); err != nil {
		t.Fatal(err)
	}
	again := OpenMarks(path)
	if got := again.Favs(SessionFavs); len(got) != 61 || got[0] != "claude/b" {
		t.Errorf("after reopening: %d favourites, first %q", len(got), got[0])
	}
	values, at := again.Used("a-prompt-with-a-rather-long-name-that-goes-on-and-on-for-a-while")
	if values["symptom"] != long || at != "2026-10-06T10:00:00Z" {
		t.Errorf("use lost: %q %q", values["symptom"][:20], at)
	}
}
