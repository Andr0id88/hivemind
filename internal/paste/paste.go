// Package paste keeps images pasted into Hivemind's terminals, so an agent
// can be shown one: each is saved as a private temporary file whose path is
// then pasted into the agent's prompt, which is how Claude Code, Codex and
// Copilot CLI take an image in an interactive session.
package paste

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// MaxBytes bounds one image; a screenshot is far below it.
	MaxBytes = 20 << 20
	// MaxAge is how long a pasted image is kept: long enough for the agent
	// to read it, short enough that screenshots do not pile up.
	MaxAge = 24 * time.Hour
	prefix = "paste-"
)

// ErrNoImage is a clipboard without an image on it.
var ErrNoImage = errors.New("no image on the clipboard")

// The types all three agents accept, by what the bytes are, not by a name.
var kinds = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}

// Save writes an image into dir (created 0700) as a new 0600 file and returns
// its path. Anything that is not a PNG, JPEG, GIF or WebP is refused.
func Save(dir string, b []byte, now time.Time) (string, error) {
	if len(b) == 0 {
		return "", errors.New("empty image")
	}
	if len(b) > MaxBytes {
		return "", fmt.Errorf("image is %d MB; the limit is %d MB", len(b)>>20, MaxBytes>>20)
	}
	ext, ok := kinds[http.DetectContentType(b)]
	if !ok {
		return "", fmt.Errorf("not an image an agent can read (PNG, JPEG, GIF or WebP); this is %s", http.DetectContentType(b))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return "", err
	}
	var r [4]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	// A name with nothing a shell or an agent would need quoted.
	name := prefix + now.Format("20060102-150405") + "-" + hex.EncodeToString(r[:]) + ext
	p := filepath.Join(dir, name)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(p)
		return "", err
	}
	return p, f.Close()
}

// Clean removes pasted images older than maxAge (0: all of them) and returns
// how many. Files that are not pastes are left alone.
func Clean(dir string, maxAge time.Duration, now time.Time) int {
	es, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range es {
		if !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if maxAge == 0 || now.Sub(info.ModTime()) > maxAge {
			if os.Remove(filepath.Join(dir, e.Name())) == nil {
				n++
			}
		}
	}
	return n
}

// FromClipboard is the CLI's image-only paste. A text offer must not save a
// picture of the copied text or request its contents.
func FromClipboard(dir string, now time.Time) (string, []byte, error) {
	c, err := readClipboard(dir, now, false)
	if errors.Is(err, ErrNoTool) {
		err = ErrNoImage
	}
	return c.Path, c.Image, err
}

// ErrNoTool lets the desktop fall back to the WebView's clipboard.
var ErrNoTool = errors.New("no wl-paste or xclip to read the clipboard with")

// MaxText is the most clipboard text read at once.
const MaxText = 4 << 20

type Clipboard struct {
	Path  string
	Image []byte
	Text  string
}

// ReadClipboard negotiates a single transfer. On hybrid desktops the X11
// selection can differ from the Wayland selection. Read from the provider
// that offered the chosen format, including when the first provider failed.
func ReadClipboard(dir string, now time.Time) (Clipboard, error) {
	return readClipboard(dir, now, true)
}

func readClipboard(dir string, now time.Time, allowText bool) (Clipboard, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type tool struct{ list, get []string }
	tools := []tool{{list: []string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"}, get: []string{"xclip", "-selection", "clipboard", "-t", "%s", "-o"}}}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append([]tool{{list: []string{"wl-paste", "--list-types"}, get: []string{"wl-paste", "--no-newline", "--type", "%s"}}}, tools...)
	}
	var listErr error
	for _, t := range tools {
		if _, err := exec.LookPath(t.list[0]); err != nil {
			continue
		}
		out, err := exec.CommandContext(ctx, t.list[0], t.list[1:]...).Output()
		if err != nil {
			listErr = fmt.Errorf("read clipboard formats with %s: %w", t.list[0], err)
			continue
		}
		offers := make(map[string]string)
		for _, line := range strings.Split(string(out), "\n") {
			typ := strings.TrimSpace(line)
			offers[strings.ToLower(strings.ReplaceAll(typ, " ", ""))] = typ
		}
		get := func(typ string, limit int64) ([]byte, error) {
			args := append([]string{}, t.get[1:]...)
			for i, a := range args {
				if a == "%s" {
					args[i] = typ
				}
			}
			return readBounded(ctx, limit, t.get[0], args...)
		}
		// Copied cells and rich text often offer both text and a picture.
		for _, name := range []string{"utf8_string", "text/plain;charset=utf-8", "text/plain", "text", "string"} {
			typ, ok := offers[name]
			if !ok {
				continue
			}
			if !allowText {
				return Clipboard{}, ErrNoImage
			}
			b, err := get(typ, MaxText)
			if err != nil {
				return Clipboard{}, fmt.Errorf("read clipboard text (%s): %w", typ, err)
			}
			if len(b) > MaxText {
				return Clipboard{}, fmt.Errorf("the clipboard holds more than %d MiB of text", MaxText>>20)
			}
			return Clipboard{Text: string(b)}, nil
		}
		var imageErr error
		for _, name := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
			typ, ok := offers[name]
			if !ok {
				continue
			}
			b, err := get(typ, MaxBytes)
			if err == nil && len(b) == 0 {
				err = errors.New("empty image")
			}
			if err != nil {
				imageErr = fmt.Errorf("read clipboard image (%s): %w", typ, err)
				continue
			}
			p, err := Save(dir, b, now)
			return Clipboard{Path: p, Image: b}, err
		}
		if imageErr != nil {
			return Clipboard{}, imageErr
		}
		if allowText {
			return Clipboard{}, errors.New("clipboard offers no supported text or image")
		}
		return Clipboard{}, ErrNoImage
	}
	if listErr != nil {
		return Clipboard{}, listErr
	}
	return Clipboard{}, ErrNoTool
}

// Keep at most one byte past the format limit to detect oversized transfers.
func readBounded(ctx context.Context, limit int64, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	b, rerr := io.ReadAll(io.LimitReader(out, limit+1))
	io.Copy(io.Discard, out) // let the tool finish writing, then reap it
	werr := cmd.Wait()
	if rerr != nil {
		return nil, rerr
	}
	return b, werr
}

// SetText puts text on the desktop clipboard, with wl-copy on Wayland and
// xclip on X11. A terminal's OSC 52 copy (tmux's y) ends here: the desktop
// window's WebView may not write the clipboard with no user gesture behind
// it, and one writer at a time is what keeps X11 clipboards answering.
func SetText(text string) error {
	if len(text) > MaxText {
		return fmt.Errorf("the copy holds more than %d MiB of text", MaxText>>20)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tools := [][]string{{"xclip", "-selection", "clipboard", "-i"}}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append([][]string{{"wl-copy"}}, tools...)
	}
	for _, t := range tools {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, t[0], t[1:]...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", t[0], err)
		}
		return nil
	}
	return ErrNoTool
}
