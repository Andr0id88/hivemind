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

// FromClipboard saves the image on the desktop clipboard, read with wl-paste
// on Wayland and xclip on X11, and returns its path and bytes.
func FromClipboard(dir string, now time.Time) (string, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	type tool struct{ list, get []string }
	tools := []tool{{list: []string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"}, get: []string{"xclip", "-selection", "clipboard", "-t", "%s", "-o"}}}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append([]tool{{list: []string{"wl-paste", "--list-types"}, get: []string{"wl-paste", "--no-newline", "--type", "%s"}}}, tools...)
	}
	for _, t := range tools {
		if _, err := exec.LookPath(t.list[0]); err != nil {
			continue
		}
		out, err := exec.CommandContext(ctx, t.list[0], t.list[1:]...).Output()
		if err != nil {
			continue
		}
		// Copied text often comes with a picture of itself (spreadsheet
		// cells, a browser's rich copy): then the text is what was meant.
		if hasText(string(out)) {
			return "", nil, ErrNoImage
		}
		var imageErr error
		for _, typ := range []string{"image/png", "image/jpeg", "image/webp", "image/gif"} {
			if !strings.Contains(string(out), typ) {
				continue
			}
			args := append([]string{}, t.get[1:]...)
			for i, a := range args {
				if a == "%s" {
					args[i] = typ
				}
			}
			b, err := readBounded(ctx, t.get[0], args...)
			if err == nil && len(b) == 0 {
				err = errors.New("empty image")
			}
			if err != nil {
				imageErr = fmt.Errorf("read clipboard image (%s): %w", typ, err)
				continue
			}
			p, err := Save(dir, b, now)
			return p, b, err
		}
		// A failed image transfer must not let a queued Enter submit text alone.
		if imageErr != nil {
			return "", nil, imageErr
		}
		return "", nil, ErrNoImage
	}
	// No tool to read an image with is no image: the paste is text, and
	// must not fail for it.
	return "", nil, ErrNoImage
}

// ErrNoTool is no program to read the clipboard with.
var ErrNoTool = errors.New("no wl-paste or xclip to read the clipboard with")

// MaxText is the most clipboard text read at once.
const MaxText = 4 << 20

// Text is the text on the desktop clipboard, read with wl-paste on Wayland
// and xclip on X11, at most MaxText bytes. The desktop window's WebView may
// not read a clipboard another program owns (tmux copying through xsel), so
// the window asks here rather than reading it itself.
func Text() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tools := [][]string{{"xclip", "-selection", "clipboard", "-t", "UTF8_STRING", "-o"}}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools = append([][]string{{"wl-paste", "--no-newline", "--type", "text/plain;charset=utf-8"}}, tools...)
	}
	for _, t := range tools {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cmd := exec.CommandContext(ctx, t[0], t[1:]...)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return "", err
		}
		if err := cmd.Start(); err != nil {
			continue
		}
		b, rerr := io.ReadAll(io.LimitReader(out, MaxText+1))
		io.Copy(io.Discard, out)
		werr := cmd.Wait()
		if rerr != nil {
			return "", rerr
		}
		if len(b) > MaxText {
			return "", fmt.Errorf("the clipboard holds more than %d MiB of text", MaxText>>20)
		}
		if werr != nil {
			// An empty clipboard, or one with no text: nothing to paste.
			return "", nil
		}
		return string(b), nil
	}
	return "", ErrNoTool
}

func hasText(types string) bool {
	for _, l := range strings.Split(types, "\n") {
		switch strings.TrimSpace(l) {
		case "text/plain", "text/plain;charset=utf-8", "UTF8_STRING", "STRING", "TEXT":
			return true
		}
	}
	return false
}

// readBounded runs a clipboard tool and keeps at most one byte past
// MaxBytes of its output, so a huge clipboard cannot fill memory; Save then
// refuses it by size.
func readBounded(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	b, rerr := io.ReadAll(io.LimitReader(out, MaxBytes+1))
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
