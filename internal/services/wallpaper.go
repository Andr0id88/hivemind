package services

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/paste"
)

const wallpaperKey = "terminal.wallpaper_image"

// SaveWallpaper keeps an uploaded image independently of the source file.
// Its preference is a short private filename, never the image's bytes.
func (s *SettingsService) SaveWallpaper(data string) error {
	if len(data) > base64.StdEncoding.EncodedLen(paste.MaxBytes) {
		return errors.New("background image exceeds 20 MiB")
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return errors.New("invalid background image data")
	}
	if err := validateWallpaper(b); err != nil {
		return err
	}
	s.wallpaperMu.Lock()
	defer s.wallpaperMu.Unlock()
	p, err := paste.Save(s.wallpaperDir, b, time.Now())
	if err != nil {
		return err
	}
	if err := s.st.Set(wallpaperKey, filepath.Base(p)); err != nil {
		os.Remove(p)
		return err
	}
	// Keep only the current upload; these copies are never subject to the
	// 24-hour lifetime of terminal pastes or agent previews.
	entries, _ := os.ReadDir(s.wallpaperDir)
	for _, e := range entries {
		if e.Type().IsRegular() && strings.HasPrefix(e.Name(), "paste-") && e.Name() != filepath.Base(p) {
			os.Remove(filepath.Join(s.wallpaperDir, e.Name()))
		}
	}
	s.changed(wallpaperKey)
	return nil
}

// Wallpaper returns the effective custom image, or empty for the built-in.
func (s *SettingsService) Wallpaper() (string, error) {
	s.wallpaperMu.Lock()
	defer s.wallpaperMu.Unlock()
	name := s.st.String(wallpaperKey)
	if name == "" {
		return "", nil
	}
	b, err := s.readWallpaper(name)
	if err != nil {
		return "", err
	}
	return "data:" + http.DetectContentType(b) + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

func (s *SettingsService) validateWallpaperValue(value any) error {
	name, ok := value.(string)
	if !ok {
		return errors.New("background image must be a filename")
	}
	if name == "" {
		return nil
	}
	_, err := s.readWallpaper(name)
	return err
}

func (s *SettingsService) readWallpaper(name string) ([]byte, error) {
	if name != filepath.Base(name) || !strings.HasPrefix(name, "paste-") {
		return nil, errors.New("invalid background image filename")
	}
	f, err := os.Open(filepath.Join(s.wallpaperDir, name))
	if err != nil {
		return nil, fmt.Errorf("background image unavailable: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("background must be an image file")
	}
	b, err := io.ReadAll(io.LimitReader(f, paste.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	return b, validateWallpaper(b)
}

func validateWallpaper(b []byte) error {
	if len(b) > paste.MaxBytes {
		return errors.New("background image exceeds 20 MiB")
	}
	typ := http.DetectContentType(b)
	switch typ {
	case "image/png", "image/jpeg", "image/gif":
		if _, _, err := image.DecodeConfig(bytes.NewReader(b)); err != nil {
			return errors.New("background image is damaged or unreadable")
		}
	case "image/webp": // WebP is decoded by the window, as for terminal pastes.
	default:
		return errors.New("choose a PNG, JPEG, GIF or WebP image")
	}
	return nil
}
