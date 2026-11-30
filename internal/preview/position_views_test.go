package preview

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func positionFixture(t *testing.T) (string, Set) {
	t.Helper()
	dir, src := t.TempDir(), t.TempDir()
	doc := filepath.Join(src, "report.md")
	if err := os.WriteFile(doc, []byte("# report"), 0600); err != nil {
		t.Fatal(err)
	}
	image := pngFile(t, src, "image.png", 2, 2)
	s, err := PublishSet(dir, []string{doc, image, doc}, "Mixed", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return dir, s
}
func floatValue(v float64) *float64 { return &v }
func TestPositionRPCDecodeIsBoundedBeforeParsing(t *testing.T) {
	var p Position
	data := `{"index":0,"mode":"` + strings.Repeat("x", maxPositionBytes) + `"}`
	if err := json.Unmarshal([]byte(data), &p); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("oversized JSON object reached field decoding: %v", err)
	}
}
func TestPositionViewsSurviveReloadAndKeepImmutableNames(t *testing.T) {
	dir, s := positionFixture(t)
	thumbs := false
	p := Position{Index: 1, Mode: "large", Thumbnails: &thumbs, Views: map[string]ItemView{
		s.Items[0].Name: {ScrollTop: floatValue(731), ReadingScale: floatValue(1.3)},
		s.Items[1].Name: {Image: &ImageView{Zoom: 2.4, X: .2, Y: .7}},
		s.Items[2].Name: {ScrollTop: floatValue(19)},
	}}
	if err := SavePosition(dir, s, p); err != nil {
		t.Fatal(err)
	}
	reopened, err := LoadSet(dir, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadPosition(dir, reopened)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(p)
	b, _ := json.Marshal(got)
	if string(a) != string(b) {
		t.Fatalf("reload changed view: %s != %s", a, b)
	}
	// Reordering manifest entries must not move a camera to a different immutable item.
	reopened.Items[0], reopened.Items[1] = reopened.Items[1], reopened.Items[0]
	got, err = LoadPosition(dir, reopened)
	if err != nil || got.Views[reopened.Items[0].Name].Image == nil {
		t.Fatalf("view follows index instead of name: %+v %v", got, err)
	}
	other, err := PublishSet(dir, []string{s.Items[0].Source}, "Other", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	independent, err := LoadPosition(dir, other)
	if err != nil || len(independent.Views) != 0 || independent.Thumbnails != nil {
		t.Fatalf("leaked set state: %+v %v", independent, err)
	}
}
func TestPositionViewsClampAndRejectWrongAssociation(t *testing.T) {
	dir, s := positionFixture(t)
	p := Position{Mode: "large", Views: map[string]ItemView{s.Items[0].Name: {ScrollTop: floatValue(-1), ReadingScale: floatValue(9)}, s.Items[1].Name: {Image: &ImageView{Zoom: .001, X: -9, Y: 9}}}}
	if err := SavePosition(dir, s, p); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPosition(dir, s)
	if err != nil {
		t.Fatal(err)
	}
	doc, img := got.Views[s.Items[0].Name], got.Views[s.Items[1].Name].Image
	if *doc.ScrollTop != 0 || *doc.ReadingScale != 1.6 || img.Zoom != .05 || img.X != 0 || img.Y != 1 {
		t.Fatalf("not clamped: %+v %+v", doc, img)
	}
	for _, zoom := range []float64{0, 99, -1} {
		p.Views[s.Items[1].Name] = ItemView{Image: &ImageView{Zoom: zoom, X: .5, Y: .5}}
		if err := SavePosition(dir, s, p); err != nil {
			t.Fatal(err)
		}
		got, _ = LoadPosition(dir, s)
		want := zoom
		if zoom > 32 {
			want = 32
		}
		if zoom < 0 {
			want = .05
		}
		if got.Views[s.Items[1].Name].Image.Zoom != want {
			t.Fatal("zoom fit/clamp mismatch")
		}
	}
	for _, views := range []map[string]ItemView{
		{s.Items[0].Source: {ScrollTop: floatValue(1)}},
		{"../other": {}},
		{s.Items[0].Name: {Image: &ImageView{}}},
		{s.Items[1].Name: {ReadingScale: floatValue(1)}},
		{s.Items[0].Name: {ScrollTop: floatValue(math.Inf(1))}},
		{s.Items[1].Name: {Image: &ImageView{Zoom: math.NaN()}}},
	} {
		p.Views = views
		if err := SavePosition(dir, s, p); err == nil {
			t.Fatalf("invalid view accepted: %+v", views)
		}
	}
}
func TestPositionOldFormatAndCorruptViewReads(t *testing.T) {
	dir, s := positionFixture(t)
	path := filepath.Join(dir, s.ID, "position.json")
	if err := os.WriteFile(path, []byte(`{"index":1,"mode":"large"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPosition(dir, s)
	if err != nil || p.Index != 1 || p.Views != nil || p.Thumbnails != nil {
		t.Fatalf("old state changed: %+v %v", p, err)
	}
	doc := s.Items[0].Name
	for _, body := range []string{
		`null`, ` null `, `{"index":null}`, `{"views":null}`, `{"views":{"` + doc + `":null}}`, `{"views":{"` + doc + `":{"scrollTop":null}}}`, `{"surprise":3}`, `{"index":"1","mode":"large"}`, `{"mode":"large","thumbnails":"no"}`,
		`{"mode":"large","views":{"unknown":{"scrollTop":3}}}`,
		`{"mode":"large","views":{"` + doc + `":{"scrollTop":"3"}}}`,
		`{"mode":"large","views":{"` + doc + `":{"readingScale":1e1000}}}`,
		`{"mode":"large","views":{"` + doc + `":{"image":{"zoom":1,"x":0,"y":0}}}}`,
		strings.Repeat(" ", 65537),
	} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPosition(dir, s); err == nil {
			t.Fatalf("damaged state read silently: %s", body[:min(len(body), 150)])
		}
	}
}
