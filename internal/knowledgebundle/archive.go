// Package knowledgebundle handles portable, versioned local knowledge archives.
// Archive names never become destination paths without validated root mappings.
package knowledgebundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/commands"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

const Version = 1
const MaxFiles = 2000
const MaxFile = 8 << 20
const MaxTotal = 32 << 20
const MaxArchive = 40 << 20
const maxManifest = 1 << 20

type File struct {
	Path       string
	Data       []byte
	Link       string
	Executable bool
}
type Entry struct {
	Path       string `json:"path"`
	Size       int    `json:"size"`
	SHA256     string `json:"sha256"`
	Link       string `json:"link,omitempty"`
	Executable bool   `json:"executable,omitempty"`
}
type Omission struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}
type Manifest struct {
	Version       int            `json:"version"`
	Created       time.Time      `json:"created"`
	Scope         string         `json:"scope"`
	Selections    []string       `json:"selections"`
	Adapters      map[string]int `json:"adapters"`
	SyncRequested bool           `json:"syncRequested"`
	Entries       []Entry        `json:"entries"`
	Omissions     []Omission     `json:"omissions"`
}
type Bundle struct {
	Manifest Manifest
	Files    []File
}

func Hash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func ValidPath(name string) bool {
	if name == "" || len(name) > 1024 || !utf8.ValidString(name) || strings.ContainsAny(name, "\\:\x00\r\n") || strings.HasPrefix(name, "/") || path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
		for _, r := range part {
			if r < 32 || r == 127 {
				return false
			}
		}
	}
	return true
}
func validEntry(name string) bool {
	if !ValidPath(name) {
		return false
	}
	parts := strings.Split(name, "/")
	switch parts[0] {
	case "instructions":
		return name == "instructions/source.md"
	case "skills":
		return len(parts) >= 3 && !strings.HasPrefix(parts[1], ".")
	case "vault":
		return len(parts) >= 2 && strings.EqualFold(path.Ext(name), ".md")
	}
	return false
}
func entryOf(f File) Entry {
	data := f.Data
	if f.Link != "" {
		data = []byte("link\x00" + f.Link)
	}
	return Entry{Path: f.Path, Size: len(f.Data), SHA256: Hash(data), Link: f.Link, Executable: f.Executable}
}

// adapters is every registered agent, each at adapter version 1.
func adapters() map[string]int {
	m := map[string]int{}
	for _, id := range agent.IDs {
		m[id] = 1
	}
	return m
}

// firstAdapters are the agents every bundle names: versions before Gemini
// wrote exactly these three, and still import.
var firstAdapters = []string{"claude", "codex", "copilot"}

func validAdapters(m map[string]int) bool {
	for _, id := range firstAdapters {
		if m[id] != 1 {
			return false
		}
	}
	for id, v := range m {
		if _, ok := agent.Lookup(id); !ok || v != 1 {
			return false
		}
	}
	return true
}

func Build(scope string, files []File, omissions []Omission, sync bool) (Bundle, error) {
	b := Bundle{Manifest: Manifest{Version: Version, Created: time.Now().UTC(), Scope: scope, Adapters: adapters(), SyncRequested: sync, Entries: []Entry{}, Omissions: omissions}, Files: make([]File, len(files))}
	selectionSet := map[string]bool{}
	for _, f := range files {
		selectionSet[strings.Split(f.Path, "/")[0]] = true
	}
	for _, name := range []string{"instructions", "skills", "vault"} {
		if selectionSet[name] {
			b.Manifest.Selections = append(b.Manifest.Selections, name)
		}
	}
	for i, f := range files {
		f.Data = bytes.Clone(f.Data)
		b.Files[i] = f
		b.Manifest.Entries = append(b.Manifest.Entries, entryOf(f))
	}
	return b, validate(b)
}
func validate(b Bundle) error {
	m := b.Manifest
	if m.Version != Version || m.Created.IsZero() || (m.Scope != "global" && m.Scope != "project") || len(m.Entries) > MaxFiles || len(b.Files) != len(m.Entries) {
		return errors.New("unsupported or malformed knowledge manifest")
	}
	if !validAdapters(m.Adapters) {
		return errors.New("unsupported knowledge adapter metadata")
	}
	if len(m.Omissions) > MaxFiles {
		return errors.New("too many omission records")
	}
	selected := map[string]bool{}
	for _, name := range m.Selections {
		if (name != "instructions" && name != "skills" && name != "vault") || selected[name] {
			return errors.New("invalid category selection")
		}
		selected[name] = true
	}
	seen := map[string]Entry{}
	caseNames := map[string]bool{}
	total := 0
	for i, e := range m.Entries {
		if !validEntry(e.Path) || !selected[strings.Split(e.Path, "/")[0]] || ExcludedName(e.Path) || caseNames[strings.ToLower(e.Path)] {
			return fmt.Errorf("unsafe or duplicate archive path %q", e.Path)
		}
		caseNames[strings.ToLower(e.Path)] = true
		seen[e.Path] = e
		if e.Size < 0 || e.Size > MaxFile {
			return errors.New("knowledge entry exceeds size limit")
		}
		total += e.Size
		if total > MaxTotal {
			return errors.New("knowledge bundle exceeds 32 MiB")
		}
		if (strings.HasPrefix(e.Path, "instructions/") || strings.HasPrefix(e.Path, "vault/")) && (e.Executable || !utf8.Valid(b.Files[i].Data)) {
			return errors.New("instructions and memory must be non-executable UTF-8 Markdown")
		}
		if commands.ContainsCredentialMaterial(string(b.Files[i].Data)) {
			return fmt.Errorf("recognized credential material in %s", e.Path)
		}
		if b.Files[i].Path != e.Path || entryOf(b.Files[i]) != e {
			return fmt.Errorf("size or hash mismatch for %s", e.Path)
		}
		if e.Link != "" && (e.Size != 0 || e.Executable) {
			return errors.New("invalid link metadata")
		}
	}
	for _, e := range m.Entries {
		for parent := path.Dir(e.Path); parent != "."; parent = path.Dir(parent) {
			if _, exists := seen[parent]; exists {
				return errors.New("archive file/link shadows a parent directory")
			}
		}
		if e.Link == "" {
			continue
		}
		visited := map[string]bool{e.Path: true}
		current := e
		for current.Link != "" {
			if strings.HasPrefix(current.Link, "/") || strings.ContainsAny(current.Link, "\\:\x00\r\n") || len(current.Link) > 1024 {
				return errors.New("unsafe archive link")
			}
			target := path.Clean(path.Join(path.Dir(current.Path), current.Link))
			if !validEntry(target) || strings.Split(target, "/")[0] != strings.Split(e.Path, "/")[0] {
				return errors.New("archive link escapes its knowledge root")
			}
			next, exists := seen[target]
			if !exists {
				return fmt.Errorf("archive link target %s is absent", target)
			}
			if visited[target] {
				return errors.New("archive link cycle")
			}
			visited[target] = true
			current = next
		}
	}
	for _, o := range m.Omissions {
		if !ValidPath(o.Path) || len(o.Reason) > 1000 {
			return errors.New("invalid omission metadata")
		}
	}
	return nil
}
func Encode(b Bundle) ([]byte, error) {
	if err := validate(b); err != nil {
		return nil, err
	}
	manifest, err := json.MarshalIndent(b.Manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(manifest) > maxManifest {
		return nil, errors.New("manifest exceeds 1 MiB")
	}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	write := func(name string, data []byte, exec bool) error {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		mode := fs.FileMode(0600)
		if exec {
			mode = 0700
		}
		h.SetMode(mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	if err = write("manifest.json", manifest, false); err != nil {
		return nil, err
	}
	for _, f := range b.Files {
		if f.Link != "" {
			continue
		}
		if err = write(f.Path, f.Data, f.Executable); err != nil {
			return nil, err
		}
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	if buf.Len() > MaxArchive {
		return nil, errors.New("compressed bundle exceeds limit")
	}
	return buf.Bytes(), nil
}
func Decode(data []byte) (Bundle, error) {
	var out Bundle
	if len(data) > MaxArchive {
		return out, errors.New("archive exceeds 40 MiB")
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return out, err
	}
	if len(r.File) > MaxFiles+1 {
		return out, errors.New("too many archive entries")
	}
	entries := map[string]*zip.File{}
	total := uint64(0)
	for _, f := range r.File {
		if (f.Name != "manifest.json" && !validEntry(f.Name)) || !f.Mode().IsRegular() || entries[f.Name] != nil {
			return out, errors.New("unsafe, duplicate or non-regular ZIP entry")
		}
		limit := uint64(MaxFile)
		if f.Name == "manifest.json" {
			limit = maxManifest
		}
		if f.UncompressedSize64 > limit {
			return out, errors.New("archive entry exceeds limit")
		}
		total += f.UncompressedSize64
		if total > MaxTotal+maxManifest {
			return out, errors.New("archive expands beyond limit")
		}
		entries[f.Name] = f
	}
	read := func(f *zip.File, limit int) ([]byte, error) {
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
		if err != nil {
			return nil, err
		}
		if len(b) > limit {
			return nil, errors.New("archive entry expands beyond limit")
		}
		return b, nil
	}
	mf := entries["manifest.json"]
	if mf == nil {
		return out, errors.New("manifest.json missing")
	}
	raw, err := read(mf, maxManifest)
	if err != nil {
		return out, err
	}
	if err = uniqueJSON(raw); err != nil {
		return out, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&out.Manifest); err != nil {
		return out, errors.New("malformed knowledge manifest")
	}
	delete(entries, "manifest.json")
	for _, e := range out.Manifest.Entries {
		f := File{Path: e.Path, Link: e.Link, Executable: e.Executable}
		if e.Link == "" {
			item := entries[e.Path]
			if item == nil {
				return out, fmt.Errorf("missing archive entry %s", e.Path)
			}
			f.Data, err = read(item, MaxFile)
			if err != nil {
				return out, err
			}
			delete(entries, e.Path)
		}
		out.Files = append(out.Files, f)
	}
	if len(entries) != 0 {
		return out, errors.New("ZIP contains unmanifested entries")
	}
	return out, validate(out)
}

// JSON decoders normally accept duplicate keys. Reject ambiguous manifests,
// including duplicates inside entries and adapter metadata, before decoding.
func uniqueJSON(data []byte) error {
	if !json.Valid(data) {
		return errors.New("malformed manifest JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	var walk func(int) error
	walk = func(depth int) error {
		if depth > 32 {
			return errors.New("manifest nesting is too deep")
		}
		token, err := d.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		if delim == '{' {
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return errors.New("duplicate manifest key")
				}
				seen[name] = true
				if err = walk(depth + 1); err != nil {
					return err
				}
			}
		} else if delim == '[' {
			for d.More() {
				if err = walk(depth + 1); err != nil {
					return err
				}
			}
		} else {
			return errors.New("invalid manifest structure")
		}
		_, err = d.Token()
		return err
	}
	return walk(0)
}
