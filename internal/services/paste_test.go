package services

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// No image on the clipboard: its text comes back with the answer, so the
// window pastes it without reading the clipboard itself.
func TestFromClipboardGivesTheText(t *testing.T) {
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "xclip"), []byte("#!/bin/sh\ncase \"$*\" in *TARGETS*) printf 'TARGETS\\nUTF8_STRING\\n';; *UTF8_STRING*-o*) printf 'copied in tmux';; *) exit 1;; esac\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	s := &PasteService{dir: t.TempDir()}
	got, err := s.FromClipboard()
	if err != nil || got.Path != "" || got.Text != "copied in tmux" || !got.Read {
		t.Errorf("FromClipboard = %+v, %v", got, err)
	}
	// No tool to read it with: the window reads it itself.
	t.Setenv("PATH", t.TempDir())
	if got, err := s.FromClipboard(); err != nil || got.Read {
		t.Errorf("without a tool = %+v, %v", got, err)
	}
}

func TestClipboardLargeScreenshotHasPreview(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in *TARGETS*) echo image/png;; *image/png*) /bin/cat \"$PNG\";; *) exit 1;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "xclip"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	path := filepath.Join(bin, "screen.png")
	t.Setenv("PNG", path)
	// A screenshot with incompressible pixel data below the 20 MiB paste limit.
	img := image.NewRGBA(image.Rect(0, 0, 2000, 1000))
	rand.New(rand.NewSource(42)).Read(img.Pix)
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	s := &PasteService{dir: t.TempDir()}
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.FromClipboard()
	if err != nil {
		t.Fatal(err)
	}
	b, err := base64.StdEncoding.DecodeString(got.Data)
	if err != nil || !bytes.Equal(b, data.Bytes()) {
		t.Errorf("got %d of %d bytes for preview: %v", len(b), data.Len(), err)
	}
}

func TestClipboardTextReadFailureIsNotAnEmptyPaste(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	script := "#!/bin/sh\ncase \"$*\" in *TARGETS*) echo UTF8_STRING;; *) printf partial; exit 1;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "xclip"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	s := &PasteService{dir: t.TempDir()}
	if got, err := s.FromClipboard(); err == nil || got.Read || got.Text != "" {
		t.Fatalf("failed transfer could release a queued Enter: %+v, err=%v", got, err)
	}
}

func TestClipboardReadsAdvertisedPlainTextOnWayland(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	script := "#!/bin/sh\ncase \"$*\" in *--list-types*) echo text/plain;; *'--type text/plain') printf 'actual text';; *) exit 1;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, "wl-paste"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	s := &PasteService{dir: t.TempDir()}
	if got, err := s.FromClipboard(); err != nil || !got.Read || got.Text != "actual text" {
		t.Fatalf("plain text unavailable: %+v, err=%v", got, err)
	}
}

func TestClipboardUsesSameProviderForFormatAndText(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "wayland-test")
	for name, script := range map[string]string{
		"wl-paste": "case \"$*\" in *--list-types*) exit 1;; *) printf stale;; esac",
		"xclip":    "case \"$*\" in *TARGETS*) echo UTF8_STRING;; *) printf current;; esac",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := (&PasteService{dir: t.TempDir()}).FromClipboard(); err != nil || !got.Read || got.Text != "current" {
		t.Fatalf("used a different clipboard for the text: %+v, err=%v", got, err)
	}
}
