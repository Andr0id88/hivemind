package services

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/preview"
)

func TestPreviewServiceServesASetLazily(t *testing.T) {
	src := t.TempDir()
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 900, 300)))
	os.WriteFile(filepath.Join(src, "a.png"), b.Bytes(), 0o600)
	os.WriteFile(filepath.Join(src, "r.md"), []byte("# Result\n\n| a |\n|---|\n| 1 |\n"), 0o600)
	s := &PreviewService{dir: t.TempDir()}
	set, err := preview.PublishSet(s.dir, []string{filepath.Join(src, "r.md"), filepath.Join(src, "a.png")}, "", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Latest("")
	if err != nil || got == nil || got.ID != set.ID {
		t.Fatalf("latest %+v %v", got, err)
	}
	if again, _ := s.Latest(set.ID); again != nil {
		t.Error("the same set was sent again")
	}
	th, err := s.Thumb(set.ID, 1)
	if err != nil || th.MIME != "image/png" {
		t.Fatalf("thumb %v %v", th.MIME, err)
	}
	raw, _ := base64.StdEncoding.DecodeString(th.Data)
	if img, _ := png.Decode(bytes.NewReader(raw)); img.Bounds().Dx() != 320 {
		t.Errorf("thumb width %d", img.Bounds().Dx())
	}
	if html, err := s.Doc(set.ID, 0); err != nil || !strings.Contains(html, "<table>") {
		t.Errorf("doc %q %v", html, err)
	}
	if _, err := s.Item(set.ID, 0); err == nil {
		t.Error("a document was served as an image")
	}
	if _, err := s.Doc("../../etc", 0); err == nil {
		t.Error("a set id outside the preview directory was read")
	}
	if p, err := s.Pick(set.ID, 1, true); err != nil || len(p) != 1 || p[0] != 1 {
		t.Errorf("pick %v %v", p, err)
	}
	if p, err := s.Picks(set.ID); err != nil || len(p) != 1 {
		t.Errorf("picks %v", p)
	}
	if err := s.Close(set.ID); err != nil {
		t.Error(err)
	}
}

func publishImages(t *testing.T, s *PreviewService, n int) preview.Set {
	t.Helper()
	src := t.TempDir()
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 900, 300)))
	var paths []string
	for i := 0; i < n; i++ {
		p := filepath.Join(src, fmt.Sprintf("%d.png", i))
		os.WriteFile(p, b.Bytes(), 0o600)
		paths = append(paths, p)
	}
	set, err := preview.PublishSet(s.dir, paths, "", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestAThumbnailIsMadeOnceAndThenServedFromTheCache(t *testing.T) {
	s := &PreviewService{dir: t.TempDir()}
	set := publishImages(t, s, 2)
	first, err := s.Thumb(set.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	cached := filepath.Join(s.dir, set.ID, "thumb-1.png")
	if fi, err := os.Stat(cached); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("cached thumbnail: %v %v", fi, err)
	}
	if err := os.Remove(filepath.Join(s.dir, set.ID, set.Items[1].Name)); err != nil {
		t.Fatal(err)
	}
	again, err := s.Thumb(set.ID, 1)
	if err != nil || again.MIME != "image/png" || again.Data != first.Data {
		t.Errorf("second thumb did not come from the cache: %v %v", again.MIME, err)
	}
	if _, err := s.Thumb(set.ID, 2); err == nil {
		t.Error("a thumbnail past the end of the set was served")
	}
	if _, err := s.Thumb(set.ID, -1); err == nil {
		t.Error("a negative index was served")
	}
}

func TestPicksMadeAtOnceAreAllKept(t *testing.T) {
	s := &PreviewService{dir: t.TempDir()}
	set := publishImages(t, s, 20)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if _, err := s.Pick(set.ID, i, true); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if p, err := s.Picks(set.ID); err != nil || len(p) != 20 {
		t.Errorf("picks %v", p)
	}
}

func TestManyThumbnailsAtOnceAllReturn(t *testing.T) {
	s := &PreviewService{dir: t.TempDir()}
	set := publishImages(t, s, preview.MaxItems)
	var wg sync.WaitGroup
	errs := make(chan error, preview.MaxItems)
	for i := 0; i < preview.MaxItems; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := s.Thumb(set.ID, i)
			errs <- err
		}(i)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("thumbnails did not all return")
	}
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

func TestPreviewExcerptUsesImmutableSnapshotAndPreservesFailures(t *testing.T) {
	source := filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(source, []byte("# Saved report\n\nOriginal **snapshot** content."), 0600); err != nil {
		t.Fatal(err)
	}
	s := &PreviewService{dir: t.TempDir()}
	set, err := preview.PublishSet(s.dir, []string{source}, "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("Changed live source"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Excerpt(set.ID, 0); err != nil || got != "Saved report Original snapshot content." {
		t.Fatalf("snapshot excerpt %q %v", got, err)
	}
	if _, err := s.Excerpt("../../outside", 0); err == nil {
		t.Fatal("accepted invalid set")
	}
	if _, err := s.Excerpt(set.ID, 2); err == nil {
		t.Fatal("accepted invalid index")
	}
	images := publishImages(t, s, 1)
	if _, err := s.Excerpt(images.ID, 0); err == nil {
		t.Fatal("accepted image as document")
	}
	if err := os.Remove(filepath.Join(s.dir, set.ID, set.Items[0].Name)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Excerpt(set.ID, 0); err == nil {
		t.Fatal("missing snapshot must remain a failed read")
	}
}

func TestIndependentPreviewWindowsKeepAllSelections(t *testing.T) {
	s := &PreviewService{dir: t.TempDir()}
	set := publishImages(t, s, preview.MaxItems)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range set.Items {
		wg.Add(1)
		go func() {
			defer wg.Done()
			window := &PreviewService{dir: s.dir}
			<-start
			if _, err := window.Pick(set.ID, i, true); err != nil {
				t.Error(err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if p, err := s.Picks(set.ID); err != nil || len(p) != len(set.Items) {
		t.Fatalf("received %d of %d picks", len(p), len(set.Items))
	}
}
