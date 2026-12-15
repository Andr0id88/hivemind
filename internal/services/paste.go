package services

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/paste"
)

// PasteService saves images pasted or dropped into a terminal, so their
// path can be pasted into the agent's prompt.
type PasteService struct{ dir string }

func NewPasteService(hub *overview.Hub) *PasteService {
	return &PasteService{dir: filepath.Join(hub.Paths.Data, "pasted")}
}

func (s *PasteService) ServiceStartup(context.Context, application.ServiceOptions) error {
	paste.Clean(s.dir, paste.MaxAge, time.Now())
	return nil
}

// Pasted is a saved image. Data is the image again, for the window's
// thumbnail, when it came from the clipboard rather than from the window.
type Pasted struct {
	Path string `json:"path"`
	Data string `json:"data,omitempty"`
	// Text is the clipboard's text when it holds no image, and Read says it
	// was read here: the desktop window's WebView may not read a clipboard
	// another program owns, so it pastes this instead. Not Read (no
	// wl-paste or xclip) leaves the window to read it itself.
	Text string `json:"text,omitempty"`
	Read bool   `json:"read,omitempty"`
}

// Save stores an image the window has (a paste event, a dropped file).
func (s *PasteService) Save(data string) (Pasted, error) {
	if len(data) > base64.StdEncoding.EncodedLen(paste.MaxBytes) {
		return Pasted{}, errors.New("image exceeds 20 MiB")
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return Pasted{}, errors.New("image data was not base64")
	}
	paste.Clean(s.dir, paste.MaxAge, time.Now())
	p, err := paste.Save(s.dir, b, time.Now())
	return Pasted{Path: p}, err
}

// FromClipboard saves the desktop clipboard's image; with no image it is
// the clipboard's text, not an error.
func (s *PasteService) FromClipboard() (Pasted, error) {
	paste.Clean(s.dir, paste.MaxAge, time.Now())
	p, b, err := paste.FromClipboard(s.dir, time.Now())
	if errors.Is(err, paste.ErrNoImage) {
		t, err := paste.Text()
		if errors.Is(err, paste.ErrNoTool) {
			return Pasted{}, nil
		}
		if err != nil {
			return Pasted{}, err
		}
		return Pasted{Text: t, Read: true}, nil
	}
	if err != nil {
		return Pasted{}, err
	}
	// Send the same bounded image that the agent can open, including large screenshots.
	return Pasted{Path: p, Data: base64.StdEncoding.EncodeToString(b)}, nil
}

// Clear deletes every pasted image and says how many.
func (s *PasteService) Clear() int { return paste.Clean(s.dir, 0, time.Now()) }

// ToClipboard puts a terminal's OSC 52 copy (tmux's y) on the desktop
// clipboard, through wl-copy or xclip.
func (s *PasteService) ToClipboard(text string) error { return paste.SetText(text) }
