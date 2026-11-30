package brain

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Andr0id88/hivemind/internal/changes"
)

// UpdatePlan is a note's body about to be replaced, as the preview showed it.
type UpdatePlan struct {
	Path   string `json:"path"`
	Text   string `json:"text"`   // the whole new file
	Before string `json:"before"` // hash of the file at the preview
	Stale  bool   `json:"stale"`  // the note changed after the candidate was made
	Diff   string `json:"diff"`
}

// split is a note's frontmatter (fences and the blank line after them
// included) and its body, cut where Open cuts them, so the body hashes the
// same as Note.Text.
func split(text string) (front, body string) {
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			body = strings.TrimPrefix(text[4+end+4:], "\n")
			return text[:len(text)-len(body)], body
		}
	}
	return "", text
}

// PreviewUpdate is what replacing a note's body writes: its frontmatter
// kept, the body new. Stale says the note's body is not the one baseHash
// was taken of; the diff is always against the note as it is now.
func (v *Vault) PreviewUpdate(rel, body, baseHash string) (UpdatePlan, error) {
	full, err := v.inside(rel)
	if err != nil {
		return UpdatePlan{}, err
	}
	b, err := os.ReadFile(full)
	if errors.Is(err, os.ErrNotExist) {
		return UpdatePlan{}, fmt.Errorf("%s is not there to update", rel)
	}
	if err != nil {
		return UpdatePlan{}, err
	}
	if strings.TrimSpace(body) == "" {
		return UpdatePlan{}, errors.New("the note is empty")
	}
	front, old := split(string(b))
	if front == "" && strings.HasPrefix(strings.TrimPrefix(string(b), "\ufeff"), "---") {
		return UpdatePlan{}, fmt.Errorf("%s has frontmatter Hivemind cannot read (CRLF line endings?); edit it by hand", rel)
	}
	if strings.HasPrefix(old, "\n") { // the blank line the note keeps under its frontmatter
		front += "\n"
	}
	body = strings.TrimLeft(body, "\n")
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	p := UpdatePlan{Path: path.Clean(rel), Text: front + body, Before: hash(string(b)), Stale: baseHash != "" && baseHash != hash(old)}
	if p.Diff, err = changes.Compare(p.Path, b, []byte(p.Text)); err != nil {
		return UpdatePlan{}, err
	}
	return p, nil
}

// ErrChanged is the error of a write refused because a file changed since
// its preview (errors.Is matches it): a race with another writer, not a
// fault; previewing again may well go through.
var ErrChanged = errors.New("changed since the preview")

type changed string

func (e changed) Error() string        { return string(e) }
func (e changed) Is(target error) bool { return target == ErrChanged }

// WriteUpdate writes a previewed update if the note is still as the
// preview read it.
func (v *Vault) WriteUpdate(p UpdatePlan) error {
	writing.Lock()
	defer writing.Unlock()
	full, err := v.inside(p.Path)
	if err != nil {
		return err
	}
	fi, err := os.Lstat(full)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a plain file", p.Path)
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return err
	}
	if hash(string(b)) != p.Before {
		return changed(p.Path + " changed since the preview; look again")
	}
	f, err := os.CreateTemp(filepath.Dir(full), ".hivemind-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.WriteString(p.Text)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, fi.Mode().Perm())
	}
	if err == nil {
		err = os.Rename(tmp, full)
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
