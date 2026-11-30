package prompts

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// MaxFile is the largest prompt file read.
const MaxFile = 64 << 10

var (
	ErrNoFolder = errors.New("the prompts folder does not exist")
	ErrChanged  = errors.New("changed in another editor since you opened it; reopen to see it")
)

// DefaultDir is $XDG_CONFIG_HOME/hivemind/prompts.
func DefaultDir() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		h, _ := os.UserHomeDir()
		dir = filepath.Join(h, ".config")
	}
	return filepath.Join(dir, "hivemind", "prompts")
}

// ResolveDir is the folder a prompts.dir setting names: the default when
// empty, ~/ expanded.
func ResolveDir(setting string) string {
	setting = strings.TrimSpace(setting)
	if setting == "" {
		return DefaultDir()
	}
	if rest, ok := strings.CutPrefix(setting, "~/"); ok {
		h, _ := os.UserHomeDir()
		return filepath.Join(h, rest)
	}
	return setting
}

// Folder is the prompts folder. Every file is opened inside an os.Root, so
// a name or a symlinked file cannot reach outside it; the folder itself may
// be a symlink (stow's).
type Folder struct{ Dir string }

func (f Folder) root() (*os.Root, error) {
	r, err := os.OpenRoot(f.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %s", ErrNoFolder, f.Dir)
	}
	return r, err
}

func (f Folder) Create() error { return os.MkdirAll(f.Dir, 0o755) }

func validID(id string) bool {
	return id != "" && id == filepath.Base(id) && !strings.HasPrefix(id, ".") && !strings.ContainsAny(id, `/\`)
}

// List is every .md file directly in the folder, broken ones included,
// sorted by id.
func (f Folder) List() ([]Prompt, error) {
	r, err := f.root()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	d, err := r.Open(".")
	if err != nil {
		return nil, err
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil, err
	}
	out := []Prompt{}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".md")
		if !ok || !validID(id) || e.IsDir() {
			continue
		}
		out = append(out, read(r, id))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// read is one prompt file; what stops it being read is its Broken.
func read(r *os.Root, id string) Prompt {
	broken := func(why string) Prompt {
		return Prompt{ID: id, Name: id, Target: TargetPaste, Blanks: []Blank{}, Broken: why}
	}
	st, err := r.Lstat(id + ".md")
	if err != nil {
		return broken(err.Error())
	}
	if !st.Mode().IsRegular() {
		return broken("not a regular file (a symlink or a device); prompts must be files in the folder")
	}
	if st.Size() > MaxFile {
		return broken(fmt.Sprintf("over %d KiB", MaxFile>>10))
	}
	fh, err := r.Open(id + ".md")
	if err != nil {
		return broken(err.Error())
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, MaxFile+1))
	if err != nil {
		return broken(err.Error())
	}
	p := Parse(id, b)
	p.Stamp = Stamp{ModTime: st.ModTime().UnixMicro(), Size: st.Size()}
	return p
}

func (f Folder) Get(id string) (Prompt, error) {
	if !validID(id) {
		return Prompt{}, fmt.Errorf("%q is not a prompt id", id)
	}
	r, err := f.root()
	if err != nil {
		return Prompt{}, err
	}
	defer r.Close()
	if _, err := r.Lstat(id + ".md"); err != nil {
		return Prompt{}, err
	}
	return read(r, id), nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(name string) string {
	s := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 60 {
		s = strings.TrimRight(s[:60], "-")
	}
	if s == "" {
		s = "prompt"
	}
	return s
}

// Save writes p. A new prompt (no ID) gets an id from its name; an existing
// one is written only if its file is still as seen.
func (f Folder) Save(p Prompt, seen Stamp) (Prompt, error) {
	p.Name = oneLine(p.Name)
	if p.Name == "" || len(p.Name) > 80 {
		return p, errors.New("name the prompt (up to 80 characters)")
	}
	if strings.TrimSpace(p.Text) == "" {
		return p, errors.New("the prompt has no text")
	}
	b := Render(p)
	if len(b) > MaxFile {
		return p, fmt.Errorf("a prompt is at most %d KiB", MaxFile>>10)
	}
	r, err := f.root()
	if err != nil {
		return p, err
	}
	defer r.Close()
	if p.ID == "" {
		base := slug(p.Name)
		p.ID = base
		for n := 2; ; n++ {
			if _, err := r.Lstat(p.ID + ".md"); errors.Is(err, fs.ErrNotExist) {
				break
			}
			p.ID = fmt.Sprintf("%s-%d", base, n)
		}
	} else {
		if !validID(p.ID) {
			return p, fmt.Errorf("%q is not a prompt id", p.ID)
		}
		if err := unchanged(r, p.ID, seen); err != nil {
			return p, err
		}
	}
	var rnd [4]byte
	rand.Read(rnd[:])
	tmp := ".tmp-" + p.ID + "-" + hex.EncodeToString(rnd[:])
	if err := r.WriteFile(tmp, b, 0o644); err != nil {
		return p, err
	}
	if err := r.Rename(tmp, p.ID+".md"); err != nil {
		r.Remove(tmp)
		return p, err
	}
	return read(r, p.ID), nil
}

func unchanged(r *os.Root, id string, seen Stamp) error {
	st, err := r.Lstat(id + ".md")
	if err != nil {
		return err
	}
	if st.ModTime().UnixMicro() != seen.ModTime || st.Size() != seen.Size {
		return ErrChanged
	}
	return nil
}

func (f Folder) Delete(id string, seen Stamp) error {
	if !validID(id) {
		return fmt.Errorf("%q is not a prompt id", id)
	}
	r, err := f.root()
	if err != nil {
		return err
	}
	defer r.Close()
	if err := unchanged(r, id, seen); err != nil {
		return err
	}
	return r.Remove(id + ".md")
}
