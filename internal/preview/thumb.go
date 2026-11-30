package preview

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/Andr0id88/hivemind/internal/paste"
)

const maxThumbPixels = 64 << 20 // ~64 Mpx

// thumbPath is where item i's thumbnail is kept: in the set's directory,
// named from the index alone.
func thumbPath(dir string, s Set, i int) (string, error) {
	if !SetID.MatchString(s.ID) || i < 0 || i >= len(s.Items) {
		return "", errors.New("invalid preview item")
	}
	return filepath.Join(dir, s.ID, "thumb-"+strconv.Itoa(i)+".png"), nil
}

// CachedThumb is item i's thumbnail made earlier, if there is one.
func CachedThumb(dir string, s Set, i int) ([]byte, bool) {
	p, err := thumbPath(dir, s, i)
	if err != nil {
		return nil, false
	}
	b, err := readBounded(p, paste.MaxBytes)
	if err != nil || http.DetectContentType(b) != "image/png" {
		return nil, false
	}
	return b, true
}

// SaveThumb keeps item i's thumbnail (0600) for the next time it is asked for.
func SaveThumb(dir string, s Set, i int, b []byte) error {
	p, err := thumbPath(dir, s, i)
	if err != nil {
		return err
	}
	return announceFile(filepath.Dir(p), filepath.Base(p), b)
}

// Thumb is b scaled to at most max on its long side, as PNG, by averaging
// the source pixels under each target pixel. What it cannot decode, or need
// not shrink, it returns as it is.
func Thumb(b []byte, max int) ([]byte, string) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return b, http.DetectContentType(b)
	}
	w, h := cfg.Width, cfg.Height
	if int64(w)*int64(h) > maxThumbPixels {
		return b, http.DetectContentType(b)
	}
	if w <= max && h <= max {
		return b, http.DetectContentType(b)
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return b, http.DetectContentType(b)
	}
	sb := src.Bounds()
	w, h = sb.Dx(), sb.Dy()
	tw, th := max, h*max/w
	if h > w {
		tw, th = w*max/h, max
	}
	if tw < 1 {
		tw = 1
	}
	if th < 1 {
		th = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := 0; y < th; y++ {
		y0, y1 := sb.Min.Y+y*h/th, sb.Min.Y+(y+1)*h/th
		for x := 0; x < tw; x++ {
			x0, x1 := sb.Min.X+x*w/tw, sb.Min.X+(x+1)*w/tw
			var r, g, bl, a, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			if n == 0 {
				continue
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), uint8(a/n>>8)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, dst); err != nil {
		return b, http.DetectContentType(b)
	}
	return out.Bytes(), "image/png"
}
