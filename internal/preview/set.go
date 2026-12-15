package preview

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/paste"
)

type Kind string

const (
	KindImage Kind = "image"
	KindDoc   Kind = "doc"
)

const (
	MaxDoc           = 1 << 20
	MaxItems         = 24
	maxManifestBytes = 64 << 10
)

var SetID = regexp.MustCompile(`^set-[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

type Item struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Source string `json:"source"`
	MIME   string `json:"mime"`
	Kind   Kind   `json:"kind"`
}

type Set struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Created time.Time `json:"created"`
	Pick    bool      `json:"pick"`
	Items   []Item    `json:"items"`
}

func imageMIME(m string) bool {
	return m == "image/png" || m == "image/jpeg" || m == "image/gif" || m == "image/webp"
}

// item reads one source and says what it is.
func item(source string) (Item, []byte, error) {
	source, err := filepath.Abs(source)
	if err != nil {
		return Item{}, nil, err
	}
	st, err := os.Stat(source)
	if err != nil {
		return Item{}, nil, err
	}
	if !st.Mode().IsRegular() {
		return Item{}, nil, fmt.Errorf("%s is not a regular file", source)
	}
	it := Item{Source: source, Title: filepath.Base(source)}
	if mime := documentMIME(source); mime != "" {
		b, err := readBounded(source, MaxDoc)
		if err != nil {
			return Item{}, nil, err
		}
		it.Kind, it.MIME = KindDoc, mime
		if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
			return Item{}, nil, fmt.Errorf("%s is not UTF-8 text", source)
		}
		if mime == "text/markdown" {
			if t := docTitle(b); t != "" {
				it.Title = t
			}
		}
		return it, b, nil
	}
	b, err := readBounded(source, paste.MaxBytes)
	if err != nil {
		return Item{}, nil, err
	}
	it.Kind, it.MIME = KindImage, http.DetectContentType(b)
	if !imageMIME(it.MIME) {
		return Item{}, nil, fmt.Errorf("%s is neither an image (PNG, JPEG, GIF, WebP) nor a supported document (Markdown, text, log, config, diff or source)", source)
	}
	return it, b, nil
}

// docTitle is a document's first heading.
func docTitle(b []byte) string {
	for _, line := range strings.SplitN(string(b), "\n", 40) {
		if strings.HasPrefix(line, "#") {
			title := strings.TrimSpace(strings.TrimLeft(line, "#"))
			// Keep the full heading in the document, but only a label in the manifest.
			for i := range title {
				if i >= 256 {
					return title[:i] + "…"
				}
			}
			return title
		}
	}
	return ""
}

func PublishSet(dir string, sources []string, title string, pick bool, now time.Time) (Set, error) {
	if len(sources) == 0 || len(sources) > MaxItems {
		return Set{}, fmt.Errorf("a preview is 1 to %d files", MaxItems)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Set{}, err
	}
	// Stage one item at a time outside the history namespace. Publish the
	// complete directory together without reusing an existing review ID.
	staging, err := os.MkdirTemp(dir, ".preview-*")
	if err != nil {
		return Set{}, err
	}
	defer os.RemoveAll(staging)
	var rb [4]byte
	rand.Read(rb[:])
	s := Set{ID: "set-" + now.Format("20060102-150405") + "-" + hex.EncodeToString(rb[:]), Created: now, Pick: pick}
	hasImage := false
	for i, source := range sources {
		it, data, err := item(source)
		if err != nil {
			return Set{}, err
		}
		hasImage = hasImage || it.Kind == KindImage
		ext := ".md"
		if it.MIME == "text/plain" {
			ext = ".txt"
		}
		if it.Kind == KindImage {
			ext = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}[it.MIME]
		}
		it.Name = strconv.Itoa(i) + ext
		if err := os.WriteFile(filepath.Join(staging, it.Name), data, 0o600); err != nil {
			return Set{}, err
		}
		s.Items = append(s.Items, it)
	}
	if pick && !hasImage {
		return Set{}, errors.New("picking requires at least one image")
	}
	s.Title = strings.TrimSpace(title)
	if s.Title == "" {
		s.Title = s.Items[0].Title
		if len(s.Items) > 1 {
			s.Title = fmt.Sprintf("%s and %d more", s.Items[0].Title, len(s.Items)-1)
		}
	}
	m, err := json.Marshal(s)
	if err != nil || len(m) > maxManifestBytes {
		return Set{}, errors.New("preview metadata too large: shorten the title or source paths")
	}
	if err := os.WriteFile(filepath.Join(staging, "set.json"), m, 0o600); err != nil {
		return Set{}, err
	}
	sd := filepath.Join(dir, s.ID)
	if err := os.Rename(staging, sd); err != nil {
		return Set{}, err
	}
	if err := announceFile(dir, "latest-set.json", []byte(s.ID)); err != nil {
		os.RemoveAll(sd)
		return Set{}, err
	}
	// Published sets are saved review material. A new publication must not
	// expire older sets using the short lifetime of clipboard attachments.
	return s, nil
}

func LoadSet(dir, id string) (Set, error) {
	if !SetID.MatchString(id) {
		return Set{}, fmt.Errorf("%q is not a preview set", id)
	}
	b, err := readBounded(filepath.Join(dir, id, "set.json"), maxManifestBytes)
	if err != nil {
		return Set{}, err
	}
	var s Set
	if err := json.Unmarshal(b, &s); err != nil {
		return Set{}, err
	}
	if s.ID != id {
		return Set{}, errors.New("preview set does not match its directory")
	}
	if len(s.Items) == 0 || len(s.Items) > MaxItems {
		return Set{}, errors.New("invalid preview item count")
	}
	names := make(map[string]bool, len(s.Items))
	for _, it := range s.Items {
		if it.Kind != KindImage && it.Kind != KindDoc {
			return Set{}, errors.New("invalid preview item type")
		}
		if !filepath.IsLocal(it.Name) || it.Name != filepath.Base(it.Name) || it.Name == "." || names[it.Name] {
			return Set{}, errors.New("invalid or duplicate preview item")
		}
		names[it.Name] = true
	}
	return s, nil
}

// LatestSet is nil before any set has been published.
func LatestSet(dir string) (*Set, error) {
	b, err := readBounded(filepath.Join(dir, "latest-set.json"), 128)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s, err := LoadSet(dir, strings.TrimSpace(string(b)))
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func ReadItem(dir string, s Set, i int) ([]byte, error) {
	if !SetID.MatchString(s.ID) {
		return nil, errors.New("invalid preview set")
	}
	if i < 0 || i >= len(s.Items) {
		return nil, fmt.Errorf("no item %d in this preview", i)
	}
	it := s.Items[i]
	if it.Name != filepath.Base(it.Name) {
		return nil, errors.New("invalid preview item")
	}
	limit := int64(paste.MaxBytes)
	if it.Kind == KindDoc {
		limit = MaxDoc
	}
	b, err := readBounded(filepath.Join(dir, s.ID, it.Name), limit)
	if err != nil {
		return nil, err
	}
	if it.Kind == KindImage && !imageMIME(http.DetectContentType(b)) {
		return nil, errors.New("preview is no longer a supported image")
	}
	return b, nil
}
