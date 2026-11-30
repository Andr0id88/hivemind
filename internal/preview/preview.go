// Package preview publishes local images for Hivemind's preview viewer.
// Each publication snapshots the bytes so deleting a source in /tmp does
// not prevent the user from reopening it later.
package preview

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Image struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Source  string    `json:"source"`
	MIME    string    `json:"mime"`
	Created time.Time `json:"created"`
}

// Publish shows one image, as a set of one.
func Publish(dir, source, title string) (Image, error) {
	if strings.EqualFold(filepath.Ext(source), ".md") {
		return Image{}, errors.New("preview needs an image")
	}
	s, err := PublishSet(dir, []string{source}, title, false, time.Now())
	if err != nil {
		return Image{}, err
	}
	return Image{ID: s.ID, Title: s.Title, Source: s.Items[0].Source, MIME: s.Items[0].MIME, Created: s.Created}, nil
}

// announceFile atomically writes dir/name: a temp file in dir, then a rename.
func announceFile(dir, name string, b []byte) error {
	f, err := os.CreateTemp(dir, ".latest-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(b)
	closeErr := f.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

func readBounded(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("preview file exceeds the %d byte limit", limit)
	}
	return b, nil
}
