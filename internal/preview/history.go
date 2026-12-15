package preview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
)

type History struct {
	Sets           []Set    `json:"sets"`
	Problems       []string `json:"problems"`
	PendingReviews []string `json:"pendingReviews"`
}

// ListSets reads the existing local manifests without changing latest, picks or review completion.
func ListSets(dir string) (History, error) {
	out := History{Sets: []Set{}, Problems: []string{}, PendingReviews: []string{}}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, entry := range entries {
		if !SetID.MatchString(entry.Name()) {
			continue
		}
		if !entry.IsDir() {
			out.Problems = append(out.Problems, entry.Name()+": not a preview directory")
			continue
		}
		set, err := LoadSet(dir, entry.Name())
		if err != nil {
			out.Problems = append(out.Problems, entry.Name()+": "+err.Error())
			continue
		}
		if len(set.Items) == 0 || len(set.Items) > MaxItems {
			out.Problems = append(out.Problems, entry.Name()+": invalid item count")
			continue
		}
		out.Sets = append(out.Sets, set)
		if set.Pick {
			if _, err := os.Stat(filepath.Join(dir, set.ID, "closed")); errors.Is(err, os.ErrNotExist) {
				out.PendingReviews = append(out.PendingReviews, set.ID)
			} else if err != nil {
				out.Problems = append(out.Problems, set.ID+": could not read review completion: "+err.Error())
			}
		}
	}
	sort.Slice(out.Sets, func(i, j int) bool {
		if out.Sets[i].Created.Equal(out.Sets[j].Created) {
			return out.Sets[i].ID > out.Sets[j].ID
		}
		return out.Sets[i].Created.After(out.Sets[j].Created)
	})
	return out, nil
}

type Position struct {
	Index      int                 `json:"index"`
	Mode       string              `json:"mode"`
	Views      map[string]ItemView `json:"views,omitempty"`
	Thumbnails *bool               `json:"thumbnails,omitempty"`
}

// UnmarshalJSON rejects corrupt types, unknown fields and explicit nulls rather
// than silently treating damaged saved data as an untouched default position.
func (p *Position) UnmarshalJSON(b []byte) error {
	if len(b) > maxPositionBytes {
		return errors.New("preview position exceeds size limit")
	}
	if err := rejectPositionNulls(b); err != nil {
		return err
	}
	type wirePosition Position
	value := wirePosition(*p)
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return err
	}
	*p = Position(value)
	return nil
}
func rejectPositionNulls(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		return errors.New("preview position contains null instead of a value")
	}
	if len(b) > 0 && b[0] == '{' {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(b, &fields); err != nil {
			return err
		}
		for _, field := range fields {
			if err := rejectPositionNulls(field); err != nil {
				return err
			}
		}
	}
	return nil
}

// ItemView belongs to an immutable item name inside this saved set, never to
// its original source path or current grid index. Omitted values use UI defaults.
type ItemView struct {
	ScrollTop    *float64   `json:"scrollTop,omitempty"`
	ReadingScale *float64   `json:"readingScale,omitempty"`
	Image        *ImageView `json:"image,omitempty"`
}
type ImageView struct {
	Zoom     float64 `json:"zoom"`               // Zero fits the image, positive values use an absolute image scale.
	FitWidth bool    `json:"fitWidth,omitempty"` // Only used for fitted images.
	X        float64 `json:"x"`                  // Normalized image centre.
	Y        float64 `json:"y"`
}

const maxPositionBytes = 64 * 1024

func clampPositionNumber(v, low, high float64) (float64, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, errors.New("preview view contains a non-finite number")
	}
	return min(high, max(low, v)), nil
}
func normalizePosition(s Set, p Position) (Position, error) {
	if !SetID.MatchString(s.ID) || !validPosition(s, p) || len(s.Items) > MaxItems || len(p.Views) > len(s.Items) {
		return Position{}, errors.New("invalid preview position")
	}
	items := make(map[string]Kind, len(s.Items))
	for _, item := range s.Items {
		items[item.Name] = item.Kind
	}
	if p.Views != nil {
		views := make(map[string]ItemView, len(p.Views))
		for name, view := range p.Views {
			kind, ok := items[name]
			if !ok {
				return Position{}, fmt.Errorf("preview view refers to unknown item %q", name)
			}
			if (kind != KindDoc && (view.ScrollTop != nil || view.ReadingScale != nil)) || (kind != KindImage && view.Image != nil) {
				return Position{}, fmt.Errorf("preview view does not match item kind for %q", name)
			}
			for _, field := range []struct {
				value     **float64
				low, high float64
			}{{&view.ScrollTop, 0, 100000000}, {&view.ReadingScale, .8, 1.6}} {
				if *field.value != nil {
					v, err := clampPositionNumber(**field.value, field.low, field.high)
					if err != nil {
						return Position{}, err
					}
					*field.value = &v
				}
			}
			if view.Image != nil {
				image := *view.Image
				var err error
				if image.Zoom != 0 {
					image.FitWidth = false
					image.Zoom, err = clampPositionNumber(image.Zoom, .05, 32)
					if err != nil {
						return Position{}, err
					}
				}
				image.X, err = clampPositionNumber(image.X, 0, 1)
				if err != nil {
					return Position{}, err
				}
				image.Y, err = clampPositionNumber(image.Y, 0, 1)
				if err != nil {
					return Position{}, err
				}
				view.Image = &image
			}
			views[name] = view
		}
		p.Views = views
	}
	return p, nil
}

func defaultPosition(s Set) Position {
	if len(s.Items) == 1 {
		return Position{Mode: "large"}
	}
	return Position{Mode: "grid"}
}
func validPosition(s Set, p Position) bool {
	return p.Index >= 0 && p.Index < len(s.Items) && (p.Mode == "grid" || p.Mode == "large")
}
func LoadPosition(dir string, s Set) (Position, error) {
	p := defaultPosition(s)
	if !SetID.MatchString(s.ID) {
		return p, errors.New("invalid preview set")
	}
	b, err := readBounded(filepath.Join(dir, s.ID, "position.json"), maxPositionBytes)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return defaultPosition(s), fmt.Errorf("preview position is damaged: %w", err)
	}
	normalized, err := normalizePosition(s, p)
	if err != nil {
		return defaultPosition(s), fmt.Errorf("preview position is damaged: %w", err)
	}
	return normalized, nil
}
func SavePosition(dir string, s Set, p Position) error {
	normalized, err := normalizePosition(s, p)
	if err != nil {
		return err
	}
	b, err := json.Marshal(normalized)
	if err != nil {
		return err
	}
	if len(b) > maxPositionBytes {
		return errors.New("preview position exceeds size limit")
	}
	return announceFile(filepath.Join(dir, s.ID), "position.json", b)
}
