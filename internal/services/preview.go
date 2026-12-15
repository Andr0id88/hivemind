package services

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/preview"
)

type PreviewService struct {
	dir string
}

func NewPreviewService(hub *overview.Hub) *PreviewService {
	return &PreviewService{dir: filepath.Join(hub.Paths.Data, "previews")}
}

type PreviewData struct {
	MIME string `json:"mime"`
	Data string `json:"data"`
}

// Latest sends a set's description only when an agent has published a new
// one; the images come one by one as the window shows them. The window polls
// the small manifest, so no additional socket is needed.
func (s *PreviewService) Latest(seen string) (*preview.Set, error) {
	set, err := preview.LatestSet(s.dir)
	if err != nil || set == nil || set.ID == seen {
		return nil, err
	}
	return set, nil
}

func (s *PreviewService) item(set string, i int, kind preview.Kind) (preview.Item, []byte, error) {
	st, err := preview.LoadSet(s.dir, set)
	if err != nil {
		return preview.Item{}, nil, err
	}
	if i < 0 || i >= len(st.Items) || st.Items[i].Kind != kind {
		return preview.Item{}, nil, fmt.Errorf("no %s %d in this preview", kind, i)
	}
	b, err := preview.ReadItem(s.dir, st, i)
	return st.Items[i], b, err
}

func (s *PreviewService) Item(set string, i int) (PreviewData, error) {
	_, b, err := s.item(set, i, preview.KindImage)
	if err != nil {
		return PreviewData{}, err
	}
	return PreviewData{MIME: http.DetectContentType(b), Data: base64.StdEncoding.EncodeToString(b)}, nil
}

// thumbSlots bounds how many thumbnails are made at once: the grid asks for
// up to 24 together, and each may decode up to 64 Mpx.
var thumbSlots = make(chan struct{}, 2)

// Thumb is image i's thumbnail, made once and then kept beside the set.
func (s *PreviewService) Thumb(set string, i int) (PreviewData, error) {
	st, err := preview.LoadSet(s.dir, set)
	if err != nil {
		return PreviewData{}, err
	}
	if i < 0 || i >= len(st.Items) || st.Items[i].Kind != preview.KindImage {
		return PreviewData{}, fmt.Errorf("no %s %d in this preview", preview.KindImage, i)
	}
	if b, ok := preview.CachedThumb(s.dir, st, i); ok {
		return PreviewData{MIME: "image/png", Data: base64.StdEncoding.EncodeToString(b)}, nil
	}
	thumbSlots <- struct{}{}
	defer func() { <-thumbSlots }()
	b, err := preview.ReadItem(s.dir, st, i)
	if err != nil {
		return PreviewData{}, err
	}
	out, mime := preview.Thumb(b, 320)
	if mime == "image/png" {
		preview.SaveThumb(s.dir, st, i, out)
	}
	return PreviewData{MIME: mime, Data: base64.StdEncoding.EncodeToString(out)}, nil
}

func (s *PreviewService) Doc(set string, i int) (string, error) {
	it, b, err := s.item(set, i, preview.KindDoc)
	if err != nil {
		return "", err
	}
	if it.MIME == "text/plain" {
		return preview.Source(it.Source, b), nil
	}
	return preview.Markdown(b)
}

// excerptSlots bounds snapshot reads/parsing when a gallery displays many cards.
var excerptSlots = make(chan struct{}, 2)

// Excerpt reads the retained snapshot, including sets published before excerpts
// existed. It returns plain text only, never HTML or the mutable source file.
func (s *PreviewService) Excerpt(set string, i int) (string, error) {
	excerptSlots <- struct{}{}
	defer func() { <-excerptSlots }()
	it, b, err := s.item(set, i, preview.KindDoc)
	if err != nil {
		return "", err
	}
	if it.MIME == "text/plain" {
		return preview.TextExcerpt(string(b)), nil
	}
	return preview.Excerpt(b), nil
}

// OpenFolder uses the published source directory, never a caller-supplied path
// or the private snapshot directory. Snapshots remain readable if sources move.
func (s *PreviewService) OpenFolder(set string, i int) error {
	st, err := preview.LoadSet(s.dir, set)
	if err != nil {
		return err
	}
	if i < 0 || i >= len(st.Items) {
		return fmt.Errorf("no item %d in this preview", i)
	}
	source := st.Items[i].Source
	if !filepath.IsAbs(source) {
		return fmt.Errorf("this preview has no absolute source path")
	}
	dir := filepath.Dir(source)
	info, err := os.Stat(dir)
	if err != nil {
		return fmt.Errorf("source folder is unavailable; the saved preview is still available: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("the source folder is no longer a directory")
	}
	// Match the existing desktop folder action, with a bounded wait so launch
	// failures are visible instead of reporting success after Start alone.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = exec.CommandContext(ctx, "xdg-open", dir).Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("opening the source folder timed out")
		}
		return fmt.Errorf("could not open source folder: %w", err)
	}
	return nil
}

func (s *PreviewService) Pick(set string, i int, on bool) ([]int, error) {
	st, err := preview.LoadSet(s.dir, set)
	if err != nil {
		return nil, err
	}
	return preview.SetPick(s.dir, st, i, on)
}

func (s *PreviewService) Picks(set string) ([]int, error) {
	st, err := preview.LoadSet(s.dir, set)
	if err != nil {
		return nil, err
	}
	return preview.Picks(s.dir, st)
}

func (s *PreviewService) Close(set string) error {
	st, err := preview.LoadSet(s.dir, set)
	if err != nil {
		return err
	}
	return preview.CloseSet(s.dir, st)
}

// History does not acknowledge or complete any published review.
func (s *PreviewService) History() (preview.History, error)   { return preview.ListSets(s.dir) }
func (s *PreviewService) Open(id string) (preview.Set, error) { return preview.LoadSet(s.dir, id) }
func (s *PreviewService) Position(id string) (preview.Position, error) {
	st, err := preview.LoadSet(s.dir, id)
	if err != nil {
		return preview.Position{}, err
	}
	return preview.LoadPosition(s.dir, st)
}
func (s *PreviewService) Remember(id string, position preview.Position) error {
	st, err := preview.LoadSet(s.dir, id)
	if err != nil {
		return err
	}
	return preview.SavePosition(s.dir, st, position)
}
