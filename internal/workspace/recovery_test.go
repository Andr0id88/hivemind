package workspace

import (
	"strings"
	"testing"
	"time"
)

func TestRestoreTaggedPaneAndExactLayout(t *testing.T) {
	w := testWS(t)
	dir := t.TempDir()
	first, err := w.RestorePane(Place{Where: Window, Dir: dir, Name: "saved", Command: "sleep 60", Recovery: "first"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := w.RestorePane(Place{Where: Right, Target: first, Dir: dir, Command: "sleep 60", Recovery: "second"})
	if err != nil {
		t.Fatal(err)
	}
	panes, err := w.Panes()
	if err != nil || len(panes) != 2 {
		t.Fatalf("%+v %v", panes, err)
	}
	if panes[0].Recovery != "first" || panes[1].Recovery != "second" {
		t.Fatalf("markers: %+v", panes)
	}
	layout := panes[0].Layout
	if err := w.Tile(first); err != nil {
		t.Fatal(err)
	}
	if err := w.RestoreLayout(first, layout, map[string]string{first: first, second: second}); err != nil {
		t.Fatal(err)
	}
	if w.RecoveryServerID() == "" {
		t.Fatal("no server identity")
	}
	third, err := w.RestorePane(Place{Where: Window, Dir: dir, Command: "exit 7", Recovery: "failed"})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	panes, _ = w.Panes()
	found := false
	for _, p := range panes {
		if p.ID == third {
			found = p.Dead && p.Recovery == "failed"
		}
	}
	if !found {
		t.Fatalf("failed CLI lost: %+v", panes)
	}
}
func TestRemapLayout(t *testing.T) {
	got, err := RemapLayout("abcd,80x24,0,0{39x24,0,0,3,40x24,40,0,4}", map[string]string{"%3": "%8", "%4": "%9"})
	if err != nil || !strings.Contains(got, "39x24,0,0,8,40x24,40,0,9}") {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := RemapLayout("abcd,80x24,0,0{39x24,0,0,3,40x24,40,0,4}", map[string]string{"%3": "%8"}); err == nil {
		t.Fatal("partial layout applied")
	}
}

// tmux 3.8 layouts are JSON; leaves carry the pane ID in "I".
func TestRemapJSONLayout(t *testing.T) {
	layout := `{"V":2,"L":{"t":"h","w":80,"h":24,"x":0,"y":0,"c":[{"t":"p","w":40,"h":24,"x":0,"y":0,"l":0,"i":0,"I":"%3"},{"t":"v","w":39,"h":24,"x":41,"y":0,"c":[{"t":"p","w":39,"h":12,"x":41,"y":0,"i":1,"I":"%4"},{"t":"p","w":39,"h":11,"x":41,"y":13,"a":true,"i":2,"I":"%5"}]}]}}`
	got, err := RemapLayout(layout, map[string]string{"%3": "%8", "%4": "%9", "%5": "%10"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"I":"%8"`, `"I":"%9"`, `"I":"%10"`, `"w":39`, `"a":true`, `"V":2`} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in %s", want, got)
		}
	}
	if strings.Contains(got, `"%3"`) || strings.Contains(got, `"%4"`) {
		t.Fatalf("old pane IDs left: %s", got)
	}
	if _, err := RemapLayout(layout, map[string]string{"%3": "%8", "%4": "%9"}); err == nil {
		t.Fatal("partial JSON layout applied")
	}
}
