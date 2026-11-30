package knowledge

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"golang.org/x/sys/unix"
)

type BundleMapping struct {
	Scope string `json:"scope"`
	Vault string `json:"vault"`
}
type RestoreChange struct {
	Existed        bool   `json:"existed"`
	PreviousMode   uint32 `json:"previousMode"`
	PreviousSHA256 string `json:"previousSHA256"`
	Path           string `json:"path"`
	Destination    string `json:"destination"`
	Action         string `json:"action"`
	Before         string `json:"before"`
	After          string `json:"after"`
	SHA256         string `json:"sha256"`
	Link           string `json:"link,omitempty"`
}
type RestoreView struct {
	Scope     string                     `json:"scope"`
	Changes   []RestoreChange            `json:"changes"`
	Omissions []knowledgebundle.Omission `json:"omissions"`
	Warnings  []string                   `json:"warnings"`
}
type RestoreResult struct {
	Journal  string `json:"journal"`
	Applied  int    `json:"applied"`
	Complete bool   `json:"complete"`
	Error    string `json:"error,omitempty"`
}
type restoreFile struct {
	file                          knowledgebundle.File
	destination, anchor, relative string
	anchorInfo                    os.FileInfo
	before                        []byte
	existed                       bool
	mode                          os.FileMode
}
type BundleRestore struct {
	View        RestoreView
	files       []restoreFile
	scope       onesource.Scope
	sync, state onesource.Document
	paused      string
	library     *Library
}

func previewText(b []byte) string {
	if !utf8.Valid(b) {
		return fmt.Sprintf("Binary file (%d bytes)", len(b))
	}
	const limit = 16000
	if len(b) > limit {
		n := limit
		for !utf8.Valid(b[:n]) {
			n--
		}
		return string(b[:n]) + "\n[Preview shortened; the complete file is restored.]"
	}
	return string(b)
}

// restoreAnchor confines writes to an already existing directory. Paths below
// it may be created, but existing symlink components are never traversed.
func restoreAnchor(destination string) (string, string, os.FileInfo, error) {
	anchor := filepath.Dir(destination)
	for {
		st, err := os.Stat(anchor)
		if err == nil {
			if !st.IsDir() {
				return "", "", nil, errors.New("restore parent is not a directory")
			}
			break
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(anchor) == anchor {
			return "", "", nil, err
		}
		anchor = filepath.Dir(anchor)
	}
	resolved, err := filepath.EvalSymlinks(anchor)
	if err != nil {
		return "", "", nil, err
	}
	rel, err := filepath.Rel(anchor, destination)
	if err != nil {
		return "", "", nil, err
	}
	st, err := os.Stat(resolved)
	if err != nil {
		return "", "", nil, err
	}
	// Keep the lexical anchor too: apply must detect retargeting.
	return anchor, rel, st, nil
}
func openRestoreRoot(f restoreFile) (*os.Root, error) {
	st, err := os.Stat(f.anchor)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(st, f.anchorInfo) {
		return nil, errors.New("restore destination directory changed; preview again")
	}
	r, err := os.OpenRoot(f.anchor)
	if err != nil {
		return nil, err
	}
	st, err = r.Stat(".")
	if err != nil || !os.SameFile(st, f.anchorInfo) {
		r.Close()
		return nil, errors.New("restore destination directory changed; preview again")
	}
	parts := strings.Split(filepath.Dir(f.relative), string(filepath.Separator))
	current := ""
	for _, part := range parts {
		if part == "." {
			continue
		}
		current = filepath.Join(current, part)
		st, e := r.Lstat(current)
		if errors.Is(e, os.ErrNotExist) {
			break
		}
		if e != nil {
			r.Close()
			return nil, e
		}
		if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			r.Close()
			return nil, errors.New("restore destination has a linked or non-directory parent")
		}
	}
	return r, nil
}
func snapshotRestore(f restoreFile) ([]byte, bool, os.FileMode, error) {
	r, err := openRestoreRoot(f)
	if err != nil {
		return nil, false, 0, err
	}
	defer r.Close()
	st, err := r.Lstat(f.relative)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, 0, nil
	}
	if err != nil {
		return nil, false, 0, err
	}
	if !st.Mode().IsRegular() {
		return nil, false, 0, errors.New("restore will not replace a symlink or special file; choose another destination")
	}
	if st.Size() > knowledgebundle.MaxFile {
		return nil, false, 0, errors.New("existing destination exceeds the backup size limit")
	}
	fd, err := r.OpenFile(f.relative, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, false, 0, err
	}
	defer fd.Close()
	actual, err := fd.Stat()
	if err != nil {
		return nil, false, 0, err
	}
	if !os.SameFile(st, actual) {
		return nil, false, 0, errors.New("destination changed while reading")
	}
	data, err := io.ReadAll(io.LimitReader(fd, knowledgebundle.MaxFile+1))
	if err != nil {
		return nil, false, 0, err
	}
	end, err := fd.Stat()
	if err != nil {
		return nil, false, 0, err
	}
	if len(data) > knowledgebundle.MaxFile || end.Size() != actual.Size() || end.ModTime() != actual.ModTime() {
		return nil, false, 0, errors.New("destination changed or exceeds the backup size limit")
	}
	return data, true, st.Mode().Perm(), nil
}

func (l *Library) PreviewBundleRestore(raw []byte, m BundleMapping) (*BundleRestore, error) {
	b, err := knowledgebundle.Decode(raw)
	if err != nil {
		return nil, err
	}
	if len(b.Files) == 0 {
		return nil, errors.New("the bundle contains no restorable files")
	}
	sc, err := l.Scope(m.Scope)
	if err != nil {
		return nil, err
	}
	if (m.Scope == "global") != (b.Manifest.Scope == "global") {
		return nil, errors.New("map a global bundle to global, or a project bundle to an existing project directory")
	}
	roots := knowledgebundle.Roots{Home: l.Homes.Home, Vault: m.Vault}
	skillBase := filepath.Join(l.Homes.Home, ".agents", "skills")
	if m.Scope != "global" {
		roots.Project = m.Scope
		skillBase = filepath.Join(m.Scope, ".agents", "skills")
	}
	if m.Vault != "" && (!filepath.IsAbs(m.Vault) || filepath.Clean(m.Vault) == string(filepath.Separator)) {
		return nil, errors.New("choose an absolute memory vault directory")
	}
	p := &BundleRestore{library: l, scope: sc, View: RestoreView{Scope: m.Scope, Changes: []RestoreChange{}, Omissions: b.Manifest.Omissions, Warnings: []string{"Automatic sync for this scope will be paused. Restored instructions require reviewed adoption before agent files update.", "Open editor drafts and recovery copies remain unchanged; compare them with restored files before saving.", "Skill files are restored to the shared .agents/skills directory. Use Share in Library to review agent links. Existing files absent from this bundle are preserved."}}}
	if b.Manifest.SyncRequested {
		p.View.Warnings = append(p.View.Warnings, "This bundle recorded automatic sync as enabled; restore does not enable it.")
	}
	destinations := map[string]bool{}
	oldTotal := 0
	mappedTotal := 0
	for _, f := range b.Files {
		var dest string
		switch {
		case f.Path == "instructions/source.md":
			dest = sc.Source
		case strings.HasPrefix(f.Path, "skills/"):
			dest = filepath.Join(skillBase, filepath.FromSlash(strings.TrimPrefix(f.Path, "skills/")))
		case strings.HasPrefix(f.Path, "vault/"):
			if m.Vault == "" {
				return nil, errors.New("map the memory vault before restoring its files")
			}
			dest = filepath.Join(m.Vault, filepath.FromSlash(strings.TrimPrefix(f.Path, "vault/")))
		}
		if filepath.Ext(f.Path) == ".md" && f.Link == "" {
			text, e := knowledgebundle.RemapMarkdown(string(f.Data), roots, true)
			if e != nil {
				return nil, fmt.Errorf("%s: %w", f.Path, e)
			}
			f.Data = []byte(text)
		}
		mappedTotal += len(f.Data)
		if len(f.Data) > knowledgebundle.MaxFile || mappedTotal > knowledgebundle.MaxTotal {
			return nil, errors.New("mapped file exceeds the restore size limit")
		}
		anchor, rel, info, e := restoreAnchor(dest)
		if e != nil {
			return nil, e
		}
		rf := restoreFile{file: f, destination: dest, anchor: anchor, relative: rel, anchorInfo: info}
		physicalParent, e := filepath.EvalSymlinks(anchor)
		if e != nil {
			return nil, e
		}
		key := filepath.Join(physicalParent, rel)
		if destinations[key] {
			return nil, errors.New("mapped bundle destinations overlap")
		}
		destinations[key] = true
		rf.before, rf.existed, rf.mode, e = snapshotRestore(rf)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", dest, e)
		}
		oldTotal += len(rf.before)
		if oldTotal > knowledgebundle.MaxTotal {
			return nil, errors.New("existing destinations exceed the total recovery backup limit")
		}
		action := "create"
		if rf.existed {
			action = "replace"
		}
		if f.Link == "" && rf.existed && knowledgebundle.Hash(rf.before) == knowledgebundle.Hash(f.Data) && (rf.mode&0111 != 0) == f.Executable {
			action = "unchanged"
		}
		p.files = append(p.files, rf)
		checksum := knowledgebundle.Hash(f.Data)
		if f.Link != "" {
			checksum = knowledgebundle.Hash([]byte("link\x00" + f.Link))
		}
		p.View.Changes = append(p.View.Changes, RestoreChange{Existed: rf.existed, PreviousMode: uint32(rf.mode), PreviousSHA256: knowledgebundle.Hash(rf.before), Path: f.Path, Destination: dest, Action: action, Before: previewText(rf.before), After: previewText(f.Data), SHA256: checksum, Link: f.Link})
	}
	c, d, err := l.syncConfig()
	if err != nil {
		return nil, err
	}
	p.sync = d
	p.state, err = l.Engine.RestoreState()
	if err != nil {
		return nil, err
	}
	c.Scopes = slices.DeleteFunc(c.Scopes, func(s string) bool { return s == m.Scope })
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	p.paused = string(data) + "\n"
	return p, nil
}

type restoreJournal struct {
	Version  int             `json:"version"`
	Created  time.Time       `json:"created"`
	Scope    string          `json:"scope"`
	Changes  []RestoreChange `json:"changes"`
	Applied  int             `json:"applied"`
	Complete bool            `json:"complete"`
	Error    string          `json:"error,omitempty"`
}

func durableFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}
func syncDirectory(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func (p *BundleRestore) Apply() (RestoreResult, error) {
	result := RestoreResult{}
	journal := restoreJournal{Version: 1, Created: time.Now().UTC(), Scope: p.scope.Name, Changes: slices.Clone(p.View.Changes)}
	saveJournal := func() error {
		data, err := json.MarshalIndent(journal, "", "  ")
		if err != nil {
			return err
		}
		temp := filepath.Join(result.Journal, ".journal-next")
		_ = os.Remove(temp)
		if err = durableFile(temp, data); err != nil {
			return err
		}
		if err = os.Rename(temp, filepath.Join(result.Journal, "journal.json")); err != nil {
			return err
		}
		return syncDirectory(result.Journal)
	}
	verify := func(f restoreFile) error {
		data, exists, mode, err := snapshotRestore(f)
		if err != nil {
			return err
		}
		if exists != f.existed || mode != f.mode || knowledgebundle.Hash(data) != knowledgebundle.Hash(f.before) {
			return fmt.Errorf("%s changed since the preview; preview again", f.destination)
		}
		return nil
	}
	preflight := func() error {
		for _, f := range p.files {
			if err := verify(f); err != nil {
				return err
			}
		}
		dir := filepath.Join(p.library.Data, "knowledge-restores")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		result.Journal = filepath.Join(dir, hex.EncodeToString(nonce[:]))
		if err := os.Mkdir(result.Journal, 0700); err != nil {
			return err
		}
		// Complete backups exist before sync/adoption or canonical data changes.
		for i, f := range p.files {
			if f.existed {
				if err := durableFile(filepath.Join(result.Journal, fmt.Sprintf("before-%04d", i)), f.before); err != nil {
					return err
				}
			}
		}
		for name, doc := range map[string]onesource.Document{"sync-before.json": p.sync, "adoption-before.json": p.state} {
			data, _ := json.MarshalIndent(doc, "", "  ")
			if err := durableFile(filepath.Join(result.Journal, name), data); err != nil {
				return err
			}
		}
		if err := saveJournal(); err != nil {
			return err
		}
		return syncDirectory(dir)
	}
	apply := func() error {
		for i, f := range p.files {
			if p.View.Changes[i].Action == "unchanged" {
				continue
			}
			if err := verify(f); err != nil {
				return err
			}
			r, err := openRestoreRoot(f)
			if err != nil {
				return err
			}
			err = writeRestoreFile(r, f)
			r.Close()
			if err != nil {
				return err
			}
			result.Applied++
			journal.Applied = result.Applied
			// Each entry records its state; a crash between rename and journal update
			// leaves an uncertain entry, whose reviewed destination hash can be checked.
			journal.Changes[i].Action = "applied"
			if err = saveJournal(); err != nil {
				return err
			}
		}
		result.Complete = true
		journal.Complete = true
		return saveJournal()
	}
	err := p.library.Engine.RestoreGuard(p.scope, p.sync, p.state, p.paused, preflight, apply)
	if err != nil {
		result.Complete = false
		journal.Complete = false
		result.Error = err.Error()
		journal.Error = err.Error()
		if result.Journal != "" {
			if e := saveJournal(); e != nil {
				result.Error += "; journal update failed: " + e.Error()
			}
		}
		return result, fmt.Errorf("restore stopped: %s", result.Error)
	}
	return result, nil
}
func writeRestoreFile(r *os.Root, f restoreFile) error {
	parent := filepath.Dir(f.relative)
	if err := r.MkdirAll(parent, 0700); err != nil {
		return err
	}
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	tmp := filepath.Join(parent, ".hivemind-restore-"+hex.EncodeToString(nonce[:]))
	defer r.Remove(tmp)
	if f.file.Link != "" {
		if err := r.Symlink(filepath.FromSlash(f.file.Link), tmp); err != nil {
			return err
		}
	} else {
		mode := os.FileMode(0600)
		if f.file.Executable {
			mode = 0700
		}
		fd, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = fd.Write(f.file.Data)
		if err == nil {
			err = fd.Sync()
		}
		err = errors.Join(err, fd.Close())
		if err != nil {
			return err
		}
	}
	// Atomic no-replace creation; replacements are guarded by the reviewed CAS
	// and the shared engine lock. No archive-supplied path reaches outside Root.
	if !f.existed {
		if err := r.Link(tmp, f.relative); err != nil {
			return err
		}
		if err := r.Remove(tmp); err != nil {
			return err
		}
	} else {
		if err := r.Rename(tmp, f.relative); err != nil {
			return err
		}
	}
	dir, err := r.Open(parent)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
