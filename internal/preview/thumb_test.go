package preview

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/png"
	"net/http"
	"os"
	"testing"
)

func TestThumbScalesTheLongSide(t *testing.T) {
	b, _ := os.ReadFile(pngFile(t, t.TempDir(), "w.png", 1254, 600))
	out, mime := Thumb(b, 320)
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil || mime != "image/png" {
		t.Fatalf("decode: %v, %s", err, mime)
	}
	if r := img.Bounds(); r.Dx() != 320 || r.Dy() != 153 {
		t.Errorf("thumb %dx%d; want 320x153", r.Dx(), r.Dy())
	}
}

func TestThumbLeavesSmallAndUnknownImages(t *testing.T) {
	small, _ := os.ReadFile(pngFile(t, t.TempDir(), "s.png", 100, 50))
	if out, _ := Thumb(small, 320); !bytes.Equal(out, small) {
		t.Error("a small image was re-encoded")
	}
	webp := []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
	out, mime := Thumb(webp, 320)
	if !bytes.Equal(out, webp) || mime != http.DetectContentType(webp) {
		t.Errorf("webp fallback: %q %s", out, mime)
	}
}

func TestThumbRefusesAHugeDeclaredSize(t *testing.T) {
	// Create a 1x1 PNG and patch its IHDR to declare 60000x60000.
	// IHDR: length (8-12) + type "IHDR" (12-16) + width (16-20) + height (20-24)
	//       + bit/colour/compression/filter/interlace (24-29) + CRC (29-33)
	real := pngFile(t, t.TempDir(), "tiny.png", 1, 1)
	b, _ := os.ReadFile(real)

	patch := make([]byte, len(b))
	copy(patch, b)

	// Patch width and height (big-endian 60000).
	binary.BigEndian.PutUint32(patch[16:20], 60000)
	binary.BigEndian.PutUint32(patch[20:24], 60000)

	// Recalculate CRC over chunk type + all 13 data bytes.
	newCRC := crc32.ChecksumIEEE(patch[12:29])
	binary.BigEndian.PutUint32(patch[29:33], newCRC)

	// Verify DecodeConfig accepts the patched header.
	cfg, _, err := image.DecodeConfig(bytes.NewReader(patch))
	if err != nil || cfg.Width != 60000 || cfg.Height != 60000 {
		t.Fatalf("malformed PNG header not accepted: %v; cfg=%+v", err, cfg)
	}

	// Thumb must refuse to decode and return the bytes unchanged,
	// protecting against gigabyte allocations from the pixel cap.
	out, _ := Thumb(patch, 320)
	if !bytes.Equal(out, patch) {
		t.Error("huge declared size was not rejected by pixel cap")
	}
}

func TestThumbHandlesExtremeAspectRatios(t *testing.T) {
	// A 2000x1 image at max=320 should give 320x1, not 320x0.
	b, _ := os.ReadFile(pngFile(t, t.TempDir(), "wide.png", 2000, 1))
	out, mime := Thumb(b, 320)
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil || mime != "image/png" {
		t.Fatalf("decode: %v, %s", err, mime)
	}
	if r := img.Bounds(); r.Dx() != 320 || r.Dy() != 1 {
		t.Errorf("thumb %dx%d; want 320x1", r.Dx(), r.Dy())
	}
}
