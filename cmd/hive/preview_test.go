package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/preview"
)

func TestPreviewWaitReturnsThePicks(t *testing.T) {
	d := scratch(t)
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	a, c := filepath.Join(d, "a.png"), filepath.Join(d, "c.png")
	os.WriteFile(a, b.Bytes(), 0o600)
	os.WriteFile(c, b.Bytes(), 0o600)
	dir := filepath.Join(overview.DefaultPaths().Data, "previews")
	go func() {
		// The window: once the set is out, pick the second image and close.
		for i := 0; i < 200; i++ {
			if s, _ := preview.LatestSet(dir); s != nil {
				preview.SetPick(dir, *s, 1, true)
				preview.CloseSet(dir, *s)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	out, errb, code := hive(t, "preview", "--pick", "--wait", "--json", a, c)
	if code != exitOK {
		t.Fatalf("code %d: %s", code, errb)
	}
	var r struct {
		Picked []string `json:"picked"`
		Status string   `json:"status"`
	}
	json.Unmarshal([]byte(out), &r)
	if r.Status != "closed" || len(r.Picked) != 1 || r.Picked[0] != c {
		t.Errorf("result %s", out)
	}
}

func TestPreviewUsage(t *testing.T) {
	scratch(t)
	for _, args := range [][]string{{"preview"}, {"preview", "--wait", "x.png"}, {"preview", "--pick", "--wait", "--timeout", "0", "x.png"}} {
		if _, _, code := hive(t, args...); code != exitUsage {
			t.Errorf("%v: code %d; want usage", args, code)
		}
	}
}

func TestPreviewAgesOutOldSingleImageSnapshots(t *testing.T) {
	d := scratch(t)
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	a := filepath.Join(d, "a.png")
	os.WriteFile(a, b.Bytes(), 0o600)
	dir := filepath.Join(overview.DefaultPaths().Data, "previews")
	os.MkdirAll(dir, 0o700)
	old := filepath.Join(dir, "paste-20200101-000000.png")
	os.WriteFile(old, b.Bytes(), 0o600)
	past := time.Now().Add(-48 * time.Hour)
	os.Chtimes(old, past, past)
	if _, errb, code := hive(t, "preview", a); code != exitOK {
		t.Fatalf("code %d: %s", code, errb)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("an old single-image snapshot was kept")
	}
}
