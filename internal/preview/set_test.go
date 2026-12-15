package preview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/cryptotest"
	"time"
)

func pngFile(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{200, 10, 10, 255})
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	p := filepath.Join(dir, name)
	os.WriteFile(p, b.Bytes(), 0o600)
	return p
}

func TestASetKeepsItsItemsInOrder(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	md := filepath.Join(src, "result.md")
	os.WriteFile(md, []byte("# Result\n"), 0o600)
	s, err := PublishSet(dir, []string{md, pngFile(t, src, "a.png", 4, 4), pngFile(t, src, "b.png", 4, 4)}, "Backgrounds", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Items) != 3 || s.Items[0].Kind != KindDoc || s.Items[1].Kind != KindImage || s.Items[2].Source != filepath.Join(src, "b.png") || !s.Pick {
		t.Errorf("set = %+v", s)
	}
	got, err := LatestSet(dir)
	if err != nil || got == nil || got.ID != s.ID {
		t.Fatalf("latest = %+v, %v", got, err)
	}
	b, err := ReadItem(dir, *got, 1)
	if err != nil || !bytes.HasPrefix(b, []byte("\x89PNG")) {
		t.Errorf("item 1: %v", err)
	}
	if _, err := ReadItem(dir, *got, 3); err == nil {
		t.Error("an index past the set was read")
	}
}

func TestSetLimits(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	big := filepath.Join(src, "big.md")
	os.WriteFile(big, bytes.Repeat([]byte("a"), MaxDoc+1), 0o600)
	unsupported := filepath.Join(src, "notes.bin")
	os.WriteFile(unsupported, []byte("hello"), 0o600)
	many := make([]string, MaxItems+1)
	for i := range many {
		many[i] = pngFile(t, src, "p"+strings.Repeat("x", i)+".png", 2, 2)
	}
	for name, srcs := range map[string][]string{"none": nil, "too many": many, "doc over 1 MiB": {big}, "unsupported format": {unsupported}} {
		if _, err := PublishSet(dir, srcs, "", false, time.Now()); err == nil {
			t.Errorf("%s: published", name)
		}
	}
}

func TestLoadSetRefusesBadIDs(t *testing.T) {
	for _, id := range []string{"../x", "set-1", "paste-20261003", ""} {
		if _, err := LoadSet(t.TempDir(), id); err == nil {
			t.Errorf("LoadSet(%q) accepted", id)
		}
	}
}

func TestPublishRefusesADocumentWithoutPublishing(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	first, err := Publish(dir, pngFile(t, src, "a.png", 3, 3), "")
	if err != nil {
		t.Fatal(err)
	}
	md := filepath.Join(src, "x.MD")
	os.WriteFile(md, []byte("# X\n"), 0o600)
	if _, err := Publish(dir, md, ""); err == nil {
		t.Fatal("a document was published as an image")
	}
	s, err := LatestSet(dir)
	if err != nil || s == nil || s.ID != first.ID {
		t.Errorf("latest = %+v, %v; want %s", s, err, first.ID)
	}
}

func TestReadItemStaysInsideThePreviewDirectory(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	s, err := PublishSet(dir, []string{pngFile(t, src, "a.png", 3, 3)}, "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	bad := s
	bad.ID = "../x"
	if _, err := ReadItem(dir, bad, 0); err == nil {
		t.Error("a set id outside the directory was read")
	}
	bad = s
	bad.Items = []Item{s.Items[0]}
	bad.Items[0].Name = "../set.json"
	if _, err := ReadItem(dir, bad, 0); err == nil {
		t.Error("an item name with a separator was read")
	}
}

func TestOneImageIsStillAPreview(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	img, err := Publish(dir, pngFile(t, src, "shot.png", 3, 3), "")
	if err != nil || img.Title != "shot.png" {
		t.Fatalf("publish = %+v, %v", img, err)
	}
	s, _ := LatestSet(dir)
	if s == nil || len(s.Items) != 1 || s.Pick {
		t.Errorf("set = %+v; want one image, no picking", s)
	}
}

func TestLargeHeadingDoesNotBreakLatestPreview(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	md := filepath.Join(src, "report.md")
	if err := os.WriteFile(md, []byte("# "+strings.Repeat("large heading ", 6000)), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := PublishSet(dir, []string{md}, "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := LatestSet(dir)
	if err != nil || got == nil || got.ID != s.ID {
		t.Fatalf("published an unreadable review: %v", err)
	}
}

func TestOversizedManifestKeepsPreviousPreview(t *testing.T) {
	dir := t.TempDir()
	file := pngFile(t, t.TempDir(), "A.png", 2, 2)
	first, err := PublishSet(dir, []string{file}, "First", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PublishSet(dir, []string{file}, strings.Repeat("x", 65<<10), false, time.Now()); err == nil {
		t.Fatal("approved an unreadable preview")
	}
	got, err := LatestSet(dir)
	if err != nil || got == nil || got.ID != first.ID {
		t.Errorf("lost previous preview: %v", err)
	}
}

func TestSourceReaderRejectsBinaryAndOversizedDocuments(t *testing.T) {
	for name, body := range map[string][]byte{"bad.go": {0xff}, "bad.txt": {0, 1}, "huge.log": bytes.Repeat([]byte("z"), MaxDoc+1)} {
		source := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(source, body, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := PublishSet(t.TempDir(), []string{source}, "", false, time.Now()); err == nil {
			t.Errorf("published %s", name)
		}
	}
}

func TestUnusablePublicationPreservesCurrentSet(t *testing.T) {
	src, dir := t.TempDir(), t.TempDir()
	saved, err := PublishSet(dir, []string{pngFile(t, src, "saved.png", 3, 3)}, "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, data string
		pick       bool
	}{
		{"notes.md", "# Notes", true},
		{"plain.txt", "notes", true},
		{"binary.md", "bad\x00text", false},
		{"encoding.markdown", "bad\xff", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(src, tc.name)
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := PublishSet(dir, []string{path}, "", tc.pick, time.Now()); err == nil {
				t.Error("accepted unusable preview")
			}
			got, err := LatestSet(dir)
			if err != nil || got == nil || got.ID != saved.ID {
				t.Errorf("last usable preview replaced: %v", err)
			}
		})
	}
}

func TestInvalidManifestIsRejectedConsistently(t *testing.T) {
	dir, set := pickSet(t)
	for _, items := range []string{"null", "[]", "[null]"} {
		data := []byte(`{"id":"` + set.ID + `","items":` + items + `}`)
		if err := os.WriteFile(filepath.Join(dir, set.ID, "set.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LatestSet(dir); err == nil {
			t.Errorf("latest accepted %s", items)
		}
		if _, err := LoadSet(dir, set.ID); err == nil {
			t.Errorf("open accepted %s", items)
		}
		h, err := ListSets(dir)
		if err != nil || len(h.Sets) != 0 || len(h.Problems) != 1 {
			t.Errorf("history with %s: %+v, %v", items, h, err)
		}
	}
}

func TestPublishingWithDuplicateIDPreservesOriginal(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	first := pngFile(t, src, "a.png", 1, 1)
	second := pngFile(t, src, "b.png", 2, 2)
	now := time.Now()
	cryptotest.SetGlobalRandom(t, 42)
	original, err := PublishSet(dir, []string{first}, "First", true, now)
	if err != nil {
		t.Fatal(err)
	}
	cryptotest.SetGlobalRandom(t, 42)
	if _, err := PublishSet(dir, []string{second}, "Second", false, now); err == nil {
		t.Error("published over an existing set")
	}
	got, err := LatestSet(dir)
	if err != nil || got == nil || got.ID != original.ID || got.Title != original.Title || !got.Pick {
		t.Fatalf("lost the published review: %+v, %v", got, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, got.ID, got.Items[0].Name))
	want, srcErr := os.ReadFile(first)
	if err != nil || srcErr != nil || !bytes.Equal(data, want) {
		t.Fatal("original image changed")
	}
}
