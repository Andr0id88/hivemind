package services

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/paste"
	"github.com/Andr0id88/hivemind/internal/prefs"
)

func wallpaperPNG(t *testing.T, c color.Color) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, c)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestWallpaperSurvivesRestartAndResetsToDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	path := filepath.Join(dir, "prefs.json")
	s := NewSettingsService(prefs.Open(path), dir)
	data := wallpaperPNG(t, color.White)
	if err := s.SaveWallpaper(data); err != nil {
		t.Fatal(err)
	}
	s = NewSettingsService(prefs.Open(path), dir)
	got, err := s.Wallpaper()
	if err != nil || got != "data:image/png;base64,"+data {
		t.Fatalf("reopened: %q, %v", got, err)
	}
	if err := s.Reset(wallpaperKey); err != nil {
		t.Fatal(err)
	}
	got, err = s.Wallpaper()
	if err != nil || got != "" {
		t.Fatalf("reset: %q, %v", got, err)
	}
}

func TestInvalidWallpaperKeepsPreviousImage(t *testing.T) {
	s := settingsService(t)
	data := wallpaperPNG(t, color.White)
	if err := s.SaveWallpaper(data); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"!base64", base64.StdEncoding.EncodeToString([]byte("text")), base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\ncorrupt")), strings.Repeat("A", base64.StdEncoding.EncodedLen(paste.MaxBytes)+1)} {
		if err := s.SaveWallpaper(bad); err == nil {
			t.Fatal("accepted invalid upload")
		}
	}
	for _, bad := range []any{"../paste-outside.png", "/tmp/paste-image.png", "paste-missing.png", 123} {
		if err := s.Set(wallpaperKey, bad); err == nil {
			t.Fatalf("accepted invalid preference %v", bad)
		}
	}
	got, err := s.Wallpaper()
	if err != nil || got != "data:image/png;base64,"+data {
		t.Fatalf("previous image lost: %v", err)
	}
}

func TestReplacingWallpaperKeepsOnlyCurrentCopy(t *testing.T) {
	s := settingsService(t)
	if err := s.SaveWallpaper(wallpaperPNG(t, color.White)); err != nil {
		t.Fatal(err)
	}
	data := wallpaperPNG(t, color.Black)
	if err := s.SaveWallpaper(data); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(s.wallpaperDir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("copies: %d, %v", len(entries), err)
	}
	got, err := s.Wallpaper()
	if err != nil || got != "data:image/png;base64,"+data {
		t.Fatalf("wrong replacement: %v", err)
	}
	if err := os.Remove(filepath.Join(s.wallpaperDir, entries[0].Name())); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Wallpaper(); err == nil {
		t.Fatal("missing custom image must report an error for frontend fallback")
	}
}
