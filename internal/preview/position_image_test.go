package preview

import (
	"encoding/json"
	"testing"
)

func TestPositionRestoresFitWidth(t *testing.T) {
	dir, set := positionFixture(t)
	item := set.Items[1].Name
	var p Position
	body := `{"index":1,"mode":"large","views":{"` + item + `":{"image":{"zoom":0,"fitWidth":true,"x":0.5,"y":0.35}}}}`
	if err := json.Unmarshal([]byte(body), &p); err != nil {
		t.Fatal(err)
	}
	if err := SavePosition(dir, set, p); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPosition(dir, set)
	if err != nil {
		t.Fatal(err)
	}
	view := got.Views[item].Image
	if view == nil || !view.FitWidth || view.Y != .35 {
		t.Fatalf("lost width fit or scroll position: %+v", view)
	}
}
