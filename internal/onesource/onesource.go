// Package onesource keeps one source of instructions per scope (global, and
// per repository) and renders it into each agent's own file, so the other
// agents get the rules CLAUDE.md has. It shows when a rendered file has
// drifted from the source (edited by hand, or by an agent), can pull such
// an edit back into the source, and only automatically updates unchanged
// managed targets. Manual sync uses a diff preview; editor saves require
// the revision the user opened and keep the previous version in backups.
//
// The sources are plain files under $XDG_CONFIG_HOME/hivemind/instructions,
// to edit in any editor: global.md, and repos/<the repository's path>.md.
package onesource

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/instructions"
)

// Target is a file the source is rendered into.
type Target struct {
	Name   string   `json:"name"`
	Path   string   `json:"path"`
	ReadBy []string `json:"readBy"`
}

// Scope is a source and its targets.
type Scope struct {
	Name    string   `json:"name"` // "global", or a repository's directory
	Source  string   `json:"source"`
	Targets []Target `json:"targets"`
	// also: a target's path -> another file its agent loads beside it,
	// which Hivemind only mentions and never writes.
	also map[string]alsoLoaded
}

type alsoLoaded struct{ Name, Path, Agent string }

// Global is the user-wide scope: each agent's own file in its home. For
// Gemini that is agy's ~/.gemini/config/GEMINI.md, one of the global rules
// files it reads (internal/instructions), and the one in its own config
// folder rather than the old Gemini CLI's ~/.gemini/GEMINI.md. For opencode
// it is <config>/AGENTS.md, its global rules file.
func Global(dir string, h agent.Homes) Scope {
	sc := Scope{Name: "global", Source: filepath.Join(dir, "global.md"), Targets: []Target{
		{"~/.claude/CLAUDE.md", filepath.Join(h.Claude, "CLAUDE.md"), []string{"claude"}},
		{"~/.codex/AGENTS.md", filepath.Join(h.Codex, "AGENTS.md"), []string{"codex"}},
		{"~/.copilot/copilot-instructions.md", filepath.Join(h.Copilot, "copilot-instructions.md"), []string{"copilot"}},
	}}
	if c := h.GeminiConfig(); c != "" {
		p := filepath.Join(c, "GEMINI.md")
		sc.Targets = append(sc.Targets, Target{"~/.gemini/config/GEMINI.md", p, []string{"gemini"}})
		sc.also = map[string]alsoLoaded{p: {"~/.gemini/GEMINI.md", filepath.Join(h.GeminiDir(), "GEMINI.md"), "gemini"}}
	}
	if c := h.OpencodeConfig; c != "" {
		sc.Targets = append(sc.Targets, Target{"~/.config/opencode/AGENTS.md", filepath.Join(c, "AGENTS.md"), []string{"opencode"}})
	}
	return sc
}

// Repo is a repository's scope: AGENTS.md, which every agent reads there. Its
// source is named after the path, readably, with a short hash of it so two
// paths never share one ("foo-bar" and "foo/bar").
func Repo(dir, repo string) Scope {
	repo = filepath.Clean(repo)
	readable := strings.NewReplacer(string(filepath.Separator), "-", " ", "_").Replace(repo)
	sum := sha256.Sum256([]byte(repo))
	return Scope{Name: repo, Source: filepath.Join(dir, "repos", readable+"-"+hex.EncodeToString(sum[:4])+".md"), Targets: []Target{
		{"AGENTS.md", filepath.Join(repo, "AGENTS.md"), []string{"claude", "codex", "copilot", "gemini", "opencode"}},
	}}
}

type State string

const (
	NoSource  State = "no-source"   // nothing to render yet: import one
	Missing   State = "missing"     // the file is not there
	InSync    State = "in-sync"     // the file is the source, rendered
	OutOfDate State = "out-of-date" // Hivemind wrote it; the source changed since
	Drifted   State = "drifted"     // Hivemind wrote it; the file was edited since
	Conflict  State = "conflict"    // Hivemind wrote it; both changed since
	Unmanaged State = "unmanaged"   // there, and never written from this source
	Outside   State = "outside"     // a link out of its repository: never written
)

// TargetView is a target and its state.
type TargetView struct {
	Target
	State   State  `json:"state"`
	Managed bool   `json:"managed"`
	Note    string `json:"note,omitempty"`
	// Also is a plain note that the agent loads another file beside this
	// one ("Gemini also loads ~/.gemini/GEMINI.md."), shown only while it
	// exists.
	Also     string `json:"also,omitempty"`
	Resolved string `json:"resolved,omitempty"` // where a link points
}

// Status is a scope's source and its targets' states.
type Status struct {
	Scope
	SourceExists bool         `json:"sourceExists"`
	Targets      []TargetView `json:"targets"`
	Error        string       `json:"error,omitempty"` // the record of past writes cannot be read
}

// Engine remembers what it last wrote to each target, from which source,
// to tell an outdated file from one edited since.
type Engine struct {
	State   string // a JSON file in the data directory
	Backups string // where a file's text goes before it is replaced; next to State by default
	mu      sync.Mutex
}

func (e *Engine) backupDir() string {
	if e.Backups != "" {
		return e.Backups
	}
	return filepath.Join(filepath.Dir(e.State), "instructions-backups")
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// record is one write: what was written, from which source, and the
// source's text then.
type record struct {
	Hash       string `json:"hash"`
	Source     string `json:"source"`
	SourceHash string `json:"sourceHash"`
	Resolved   string `json:"resolved,omitempty"`
}

// load is the record of past writes. One that is there and cannot be read
// is an error: every file would look never written, and the next write
// would erase the rest.
func (e *Engine) load() (map[string]record, error) {
	m := map[string]record{}
	b, err := os.ReadFile(e.State)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s cannot be read (%v); move it aside to start over", e.State, err)
	}
	return m, nil
}

func (e *Engine) remember(path, text string, sc Scope, src string) error {
	m, err := e.load()
	if err != nil {
		return err
	}
	m[path] = record{Hash: hash(text), Source: sc.Source, SourceHash: hash(src), Resolved: resolved(path)}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(e.State), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(e.State), ".instructions-state-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	if err := tmp.Close(); werr != nil || err != nil {
		os.Remove(tmp.Name())
		return errors.Join(werr, err)
	}
	return os.Rename(tmp.Name(), e.State)
}

func tilde(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}

const marker = "<!-- Rendered by Hivemind from "

// Render is a target's text: a header naming the source, then the source.
func Render(source, text string) string {
	return marker + tilde(source) + ". Edit that file: a change made here shows in Hivemind as drift. -->\n\n" + text
}

// body is a target's text without the header Render put in front: only a
// first line that is the whole header, and the blank line after it. Any
// other text, a damaged header too, is kept as it is.
func body(text string) string {
	nl := strings.IndexByte(text, '\n')
	if nl < 0 {
		return text
	}
	first := strings.TrimSuffix(text[:nl], "\r")
	if !strings.HasPrefix(first, marker) || !strings.HasSuffix(first, "-->") {
		return text
	}
	rest := text[nl+1:]
	if strings.HasPrefix(rest, "\r\n") {
		return rest[2:]
	}
	return strings.TrimPrefix(rest, "\n")
}

func read(path string) (string, bool) {
	b, err := os.ReadFile(path)
	return string(b), err == nil
}

// resolved is where a target's path leads, through any link (its directory
// when the file is not there yet).
func resolved(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	if d, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(d, filepath.Base(path))
	}
	return path
}

// outside is whether a repository's target leads out of the repository: a
// cloned AGENTS.md that is a link to ~/.bashrc is never written.
func outside(sc Scope, t Target) bool {
	if sc.Name == "global" {
		return false
	}
	root, err := filepath.EvalSymlinks(sc.Name)
	if err != nil {
		return true
	}
	r, err := filepath.Rel(root, resolved(t.Path))
	return err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator))
}

// Check refuses a repository scope whose file is one of the global ones
// (a "repository" at ~/.codex): two sources would take turns writing it.
func (e *Engine) Check(repo, global Scope) error {
	for _, t := range repo.Targets {
		for _, g := range global.Targets {
			if resolved(t.Path) == resolved(g.Path) {
				return fmt.Errorf("%s is the global %s; use the global scope for it", t.Path, g.Name)
			}
		}
	}
	return nil
}

// Status is where each target stands against the source.
func (e *Engine) Status(sc Scope) Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return Status{Scope: sc, Error: lockErr.Error()}
	}
	defer unlock()
	src, ok := read(sc.Source)
	st := Status{Scope: sc, SourceExists: ok}
	last, err := e.load()
	if err != nil {
		st.Error = err.Error()
		last = map[string]record{}
	}
	for _, t := range sc.Targets {
		v := TargetView{Target: t}
		if r := resolved(t.Path); r != t.Path {
			v.Resolved = r
		}
		text, exists := read(t.Path)
		rec, wrote := last[t.Path]
		wrote = wrote && rec.Source == sc.Source
		v.Managed = wrote
		switch {
		case outside(sc, t):
			v.State, v.Note = Outside, "it is a link out of the repository, to "+tilde(resolved(t.Path))+": Hivemind does not write it"
		case wrote && rec.Resolved != "" && rec.Resolved != resolved(t.Path):
			v.State, v.Note = Drifted, "The file now points to a different location; review it before syncing"
		case !ok:
			v.State = NoSource
		case !exists:
			v.State = Missing
		case text == Render(sc.Source, src):
			v.State = InSync
		case wrote && hash(text) == rec.Hash:
			v.State = OutOfDate
		case wrote && hash(src) != rec.SourceHash:
			v.State = Conflict
		case wrote:
			v.State = Drifted
		default:
			v.State = Unmanaged
		}
		if filepath.Base(t.Path) == "AGENTS.md" {
			if _, err := os.Stat(filepath.Join(filepath.Dir(t.Path), "AGENTS.override.md")); err == nil && v.Note == "" {
				v.Note = "Codex reads AGENTS.override.md instead, which hides this file"
			}
		}
		if a, ok := sc.also[t.Path]; ok {
			if _, err := os.Stat(a.Path); err == nil {
				v.Also = agent.DisplayName(a.Agent) + " also loads " + a.Name + "."
			}
		}
		st.Targets = append(st.Targets, v)
	}
	return st
}

// Plan is a previewed write: the text, and what it was made from, so the
// write happens only if nothing changed since.
type Plan struct {
	Target     string                  `json:"target"`
	Text       string                  `json:"text"`       // what will be written
	Before     string                  `json:"before"`     // hash of the file it replaces; "" for none
	SourceHash string                  `json:"sourceHash"` // hash of the source it was made from
	Diff       instructions.DiffResult `json:"diff"`
	Overwrites bool                    `json:"overwrites"` // takes away text Hivemind did not write
	Resolved   string                  `json:"resolved,omitempty"`
}

func (sc Scope) target(path string) (Target, error) {
	for _, t := range sc.Targets {
		if filepath.Clean(path) == t.Path {
			return t, nil
		}
	}
	return Target{}, fmt.Errorf("%s is not rendered from this scope's source", path)
}

func hashOf(text string, exists bool) string {
	if !exists {
		return ""
	}
	return hash(text)
}

// takesAway is whether replacing old with text loses text: lines the diff
// removes, or, too long to diff, any change at all.
func takesAway(old, text string, d instructions.DiffResult) bool {
	return d.Removed > 0 || d.TooLong && old != text
}

// render is the plan to write the source into t, and an error when it may
// not be written at all.
func (e *Engine) render(sc Scope, t Target) (Plan, error) {
	if outside(sc, t) {
		return Plan{}, fmt.Errorf("%s is a link out of the repository; Hivemind does not write it", t.Name)
	}
	src, ok := read(sc.Source)
	if !ok {
		return Plan{}, errors.New("there is no source yet: import one first")
	}
	old, exists := read(t.Path)
	if !exists {
		if _, err := os.Stat(filepath.Dir(resolved(t.Path))); err != nil {
			return Plan{}, fmt.Errorf("%s is not there, so the agent that reads %s is not set up here", filepath.Dir(t.Path), t.Name)
		}
	}
	text := Render(sc.Source, src)
	last, err := e.load()
	if err != nil {
		return Plan{}, err
	}
	rec, wrote := last[t.Path]
	ours := wrote && rec.Source == sc.Source && hash(old) == rec.Hash
	d := instructions.Diff(old, text)
	p := Plan{Target: t.Path, Text: text, Before: hashOf(old, exists), SourceHash: hash(src), Diff: d,
		Overwrites: exists && !ours && takesAway(old, text, d)}
	if r := resolved(t.Path); r != t.Path {
		p.Resolved = r
	}
	return p, nil
}

// Preview is the render of the source into one target, with the diff.
func (e *Engine) Preview(sc Scope, path string) (Plan, error) {
	t, err := sc.target(path)
	if err != nil {
		return Plan{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return Plan{}, lockErr
	}
	defer unlock()
	return e.render(sc, t)
}

// Write writes a previewed render, if the source and the file are both as
// they were when it was previewed. An overwrite too long to show as a diff
// is never written: nobody saw what it takes away.
func (e *Engine) Write(sc Scope, p Plan) error {
	t, err := sc.target(p.Target)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	now, err := e.render(sc, t)
	if err != nil {
		return err
	}
	if now.SourceHash != p.SourceHash || now.Text != p.Text {
		return errors.New("the source changed since the preview; look again")
	}
	if now.Before != p.Before || now.Resolved != p.Resolved {
		return fmt.Errorf("%s changed since the preview; look again", t.Name)
	}
	if now.Overwrites && now.Diff.TooLong {
		return fmt.Errorf("%s is too long to show what writing it takes away; edit it by hand, or take it into the source first", t.Name)
	}
	if err := replace(t.Path, p.Before, p.Text, e.backupDir()); err != nil {
		return err
	}
	src, _ := read(sc.Source)
	return e.remember(t.Path, p.Text, sc, src)
}

// PreviewPull is the source as it would be with a target's text taken into
// it, its header left out: it replaces the source, so it warns when it
// takes away source text (a rule added there since the file was written).
func (e *Engine) PreviewPull(sc Scope, path string) (Plan, error) {
	t, err := sc.target(path)
	if err != nil {
		return Plan{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return Plan{}, lockErr
	}
	defer unlock()
	if outside(sc, t) {
		return Plan{}, fmt.Errorf("%s is a link out of the repository", t.Name)
	}
	text, exists := read(t.Path)
	if !exists {
		return Plan{}, fmt.Errorf("%s is not there", t.Name)
	}
	src, ok := read(sc.Source)
	if !ok {
		return Plan{}, errors.New("there is no source yet: import one first")
	}
	next := body(text)
	d := instructions.Diff(src, next)
	return Plan{Target: t.Path, Text: next, Before: hash(text), SourceHash: hash(src), Diff: d, Overwrites: takesAway(src, next, d)}, nil
}

// Pull writes a previewed pull into the source, if the source and the
// target are both as they were when it was previewed.
func (e *Engine) Pull(sc Scope, p Plan) error {
	t, err := sc.target(p.Target)
	if err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	text, exists := read(t.Path)
	if !exists || hash(text) != p.Before || body(text) != p.Text {
		return fmt.Errorf("%s changed since the preview; look again", t.Name)
	}
	src, ok := read(sc.Source)
	if !ok || hash(src) != p.SourceHash {
		return errors.New("the source changed since the preview; look again")
	}
	if d := instructions.Diff(src, p.Text); d.TooLong && takesAway(src, p.Text, d) {
		return errors.New("the source is too long to show what this takes away; edit it by hand")
	}
	if err := replace(sc.Source, hash(src), p.Text, e.backupDir()); err != nil {
		return err
	}
	// The target is the source now, rendered: in sync, not drifted.
	if Render(sc.Source, p.Text) == text {
		return e.remember(t.Path, text, sc, p.Text)
	}
	return nil
}

// PreviewImport is the source an import would make from an instructions
// file: its text, a header of Hivemind's left out.
func (e *Engine) PreviewImport(sc Scope, from string) (Plan, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return Plan{}, lockErr
	}
	defer unlock()
	if _, err := os.Stat(sc.Source); err == nil {
		return Plan{}, errors.New("the source already exists; Hivemind does not overwrite it")
	}
	text, ok := read(from)
	if !ok {
		return Plan{}, fmt.Errorf("%s is not there", from)
	}
	next := body(text)
	return Plan{Target: from, Text: next, Before: hash(text), Diff: instructions.Diff("", next)}, nil
}

// Import makes the source as previewed, once, if the file it is made from
// is still what the preview showed.
func (e *Engine) Import(sc Scope, p Plan) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	unlock, lockErr := e.processLock()
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	text, ok := read(p.Target)
	if !ok || hash(text) != p.Before || body(text) != p.Text {
		return fmt.Errorf("%s changed since the preview; look again", p.Target)
	}
	if err := os.MkdirAll(filepath.Dir(sc.Source), 0o755); err != nil {
		return err
	}
	return replace(sc.Source, "", p.Text, e.backupDir())
}

// failWrite, set by a test, fails a write after the file was truncated.
var failWrite func() error

const keepBackups = 30

// replace writes a file's text in place, if it still hashes to before (""
// for a file that is not there yet, which is then made, never replaced).
// It reads the file again through the open handle just before writing, so
// what is replaced is what was compared, and keeps a copy of it in backups
// first. A write that fails after the truncate puts the old text back. In
// place, the file stays the same file: its mode, a read-only lock, a link
// to it (symbolic or hard) all hold.
func replace(path, before, text, backups string) error {
	if before == "" {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return fmt.Errorf("%s appeared since the preview; look again", path)
			}
			return err
		}
		if _, err := f.WriteString(text); err != nil {
			f.Close()
			os.Remove(path)
			return err
		}
		return f.Close()
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	if hash(string(b)) != before {
		return fmt.Errorf("%s changed since the preview; look again", path)
	}
	if err := backup(backups, path, b); err != nil {
		return fmt.Errorf("keeping a copy of %s first: %w", path, err)
	}
	write := func(data []byte) error {
		if err := f.Truncate(0); err != nil {
			return err
		}
		if failWrite != nil && string(data) == text {
			if err := failWrite(); err != nil {
				return err
			}
		}
		_, err := f.WriteAt(data, 0)
		return err
	}
	if err := write([]byte(text)); err != nil {
		if rerr := write(b); rerr != nil {
			return fmt.Errorf("%v; and putting the old text back failed too (%v): a copy is in %s", err, rerr, backups)
		}
		return err
	}
	return f.Sync()
}

// backup keeps a file's text before it is replaced (0600: instructions
// hold internal names), the newest few.
func backup(dir, path string, b []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := fmt.Sprintf("%s-%s-%s", time.Now().Format("20060102-150405.000000000"), hash(path)[:8], filepath.Base(path))
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
		return err
	}
	es, _ := os.ReadDir(dir)
	for i := 0; i < len(es)-keepBackups; i++ {
		os.Remove(filepath.Join(dir, es[i].Name()))
	}
	return nil
}
