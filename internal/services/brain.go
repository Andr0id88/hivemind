package services

import (
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/brain/commit"
	"github.com/Andr0id88/hivemind/internal/brain/sweep"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// BrainService is the shared vault: browsing it, its health, who wrote
// each note, what each agent reads of it, and notes the other agents'
// sessions suggest. It reads only, except a note I accept after its
// preview. The sweep (brain_sweep.go) reads finished sessions in the
// background and writes notes to the vault, each as a commit.
type BrainService struct {
	hub    *overview.Hub
	runner *hive.Runner
	st     *settings.Store
	mu     sync.Mutex
	// accepting is held while a note is written and committed, so two
	// accepts (or an accept and an undo) cannot race on the vault's git.
	accepting sync.Mutex
	sweepMu   sync.Mutex // guards sweeper
	sweeper   *sweep.Sweeper
	// vaultFn and dataDir stand in for config.toml's vault and the hub's
	// data dir in tests.
	vaultFn func() (string, error)
	dataDir string
}

func NewBrainService(hub *overview.Hub, runner *hive.Runner, st *settings.Store) *BrainService {
	return &BrainService{hub: hub, runner: runner, st: st}
}

func (s *BrainService) open() (*brain.Vault, error) {
	where := func() (string, error) { return existingVault(s.st) }
	if s.vaultFn != nil {
		where = s.vaultFn
	}
	p, err := where()
	if err != nil {
		return nil, err
	}
	return brain.Open(p)
}

func (s *BrainService) maps(v *brain.Vault) []brain.Mapping {
	var dirs []string
	if ss, err := s.hub.Store.Sessions("", 5000); err == nil {
		seen := map[string]bool{}
		for _, x := range ss {
			if x.Project != "" && !seen[x.Project] {
				seen[x.Project] = true
				dirs = append(dirs, x.Project)
			}
		}
	}
	// The repositories of Hivemind's tasks, whose worktrees may be gone:
	// their names are not guessed from Claude Code's encoded ones.
	if ts, err := tasks.Open(s.data()).List(); err == nil {
		for _, t := range ts {
			if t.Repo != "" {
				dirs = append(dirs, t.Repo)
			}
		}
	}
	return brain.Mappings(agent.ConfigHomes().Claude, v.Root, dirs)
}

// NoteView is a note as a list shows it.
type NoteView struct {
	Path        string    `json:"path"`
	Name        string    `json:"name"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Type        string    `json:"type"`
	Modified    time.Time `json:"modified"`
}

func view(n *brain.Note) NoteView {
	return NoteView{Path: n.Path, Name: n.Name, Title: n.Title, Description: n.Description, Type: n.Type, Modified: n.Modified}
}

// BrainStatus is the vault at a glance.
type BrainStatus struct {
	Vault    string          `json:"vault"`
	Notes    int             `json:"notes"`
	Types    map[string]int  `json:"types"`
	Indexes  []brain.Index   `json:"indexes"`
	Mappings []brain.Mapping `json:"mappings"`
}

func (s *BrainService) Status() (BrainStatus, error) {
	v, err := s.open()
	if err != nil {
		return BrainStatus{}, err
	}
	mem := v.Memories()
	st := BrainStatus{Vault: v.Root, Notes: len(mem), Types: map[string]int{}, Indexes: v.Indexes(), Mappings: s.maps(v)}
	for _, n := range mem {
		st.Types[n.Type]++
	}
	return st, nil
}

// Search is the notes with every word of q, best first; all of them,
// newest first, for an empty q.
func (s *BrainService) Search(q string, limit int) ([]NoteView, error) {
	v, err := s.open()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var ns []*brain.Note
	if strings.TrimSpace(q) == "" {
		ns = append(ns, v.Notes...)
		sort.SliceStable(ns, func(i, j int) bool { return ns[i].Modified.After(ns[j].Modified) })
		if len(ns) > limit {
			ns = ns[:limit]
		}
	} else {
		ns = v.Search(q, limit)
	}
	out := []NoteView{}
	for _, n := range ns {
		out = append(out, view(n))
	}
	return out, nil
}

// LinkView is a link in a note: to a note, or to none.
type LinkView struct {
	Name string `json:"name"`
	Path string `json:"path"` // "" for a dead link
}

// NoteDetail is one note with its links, backlinks and who last wrote it.
type NoteDetail struct {
	NoteView
	Text      string       `json:"text"`
	Links     []LinkView   `json:"links"`
	Backlinks []NoteView   `json:"backlinks"`
	LastWrite *brain.Write `json:"lastWrite,omitempty"`
}

func (s *BrainService) Note(path string) (NoteDetail, error) {
	v, err := s.open()
	if err != nil {
		return NoteDetail{}, err
	}
	n := v.Note(path)
	if n == nil {
		return NoteDetail{}, errors.New("no such note")
	}
	d := NoteDetail{NoteView: view(n), Text: n.Text(), Links: []LinkView{}, Backlinks: []NoteView{}}
	for _, l := range n.Links {
		lv := LinkView{Name: l}
		if t := v.Resolve(n, l); t != nil {
			lv.Path = t.Path
		}
		d.Links = append(d.Links, lv)
	}
	for _, b := range v.Backlinks(n.Path) {
		d.Backlinks = append(d.Backlinks, view(b))
	}
	if w, ok := s.provenance(v)[n.Path]; ok {
		d.LastWrite = &w
	}
	return d, nil
}

func (s *BrainService) provenance(v *brain.Vault) map[string]brain.Write {
	prefixes := []string{v.Root + "/"}
	if real, err := filepath.EvalSymlinks(v.Root); err == nil && real != v.Root {
		prefixes = append(prefixes, real+"/")
	}
	// The vault's own paths, and the memory links into it that Claude
	// writes through.
	for _, m := range s.maps(v) {
		prefixes = append(prefixes, m.Link+"/")
	}
	ws, err := s.hub.Store.FileWrites(prefixes, nil)
	if err != nil {
		return nil
	}
	return brain.Provenance(v.Root, ws, s.maps(v))
}

// Health is what makes the vault worse, with the fix for each; nothing is
// changed.
func (s *BrainService) Health() ([]brain.Problem, error) {
	v, err := s.open()
	if err != nil {
		return nil, err
	}
	out := s.health(v)
	if out == nil {
		out = []brain.Problem{}
	}
	return out, nil
}

func (s *BrainService) health(v *brain.Vault) []brain.Problem {
	repos := map[string]string{}
	for _, m := range s.maps(v) {
		if m.Project != "" {
			repos[m.Folder] = m.Project
		}
	}
	return v.Health(repos, time.Now())
}

// Graph is the vault as the Graph tab draws it: notes, their [[links]] and
// MEMORY.md lines, the links that lead nowhere, and each note's problems.
func (s *BrainService) Graph() (brain.Graph, error) {
	v, err := s.open()
	if err != nil {
		return brain.Graph{}, err
	}
	return v.Graph(s.health(v)), nil
}

// For is what each agent gets of the vault in a directory today.
func (s *BrainService) For(dir string) ([]brain.Gets, error) {
	v, err := s.open()
	if err != nil {
		return nil, err
	}
	return v.For(dir, s.maps(v)), nil
}

// data is the app's data dir.
func (s *BrainService) data() string {
	if s.dataDir != "" {
		return s.dataDir
	}
	return s.hub.Paths.Data
}

func (s *BrainService) dismissedFile() string { return filepath.Join(s.data(), "brain.json") }

func (s *BrainService) dismissed() (map[string]bool, error) {
	out := map[string]bool{}
	b, err := os.ReadFile(s.dismissedFile())
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var d struct {
		Dismissed []string `json:"dismissed"`
	}
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, errors.New(s.dismissedFile() + " cannot be read; move it aside to start over")
	}
	for _, id := range d.Dismissed {
		out[id] = true
	}
	return out, nil
}

// Candidates are the notes Codex and Copilot sessions suggest.
func (s *BrainService) Candidates() ([]brain.Candidate, error) {
	v, err := s.open()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	d, err := s.dismissed()
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	ps, err := s.hub.Store.AllPrompts()
	if err != nil {
		return nil, err
	}
	out := v.Candidates(ps, s.maps(v), d)
	if out == nil {
		out = []brain.Candidate{}
	}
	return out, nil
}

// Dismiss turns a suggested note down for good.
func (s *BrainService) Dismiss(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.dismissed()
	if err != nil {
		return err
	}
	d[id] = true
	ids := make([]string, 0, len(d))
	for k := range d {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	b, _ := json.MarshalIndent(map[string][]string{"dismissed": ids}, "", "  ")
	tmp := s.dismissedFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.dismissedFile())
}

// Preview is what accepting a note (possibly edited) writes.
func (s *BrainService) Preview(path, text string) (brain.Plan, error) {
	v, err := s.open()
	if err != nil {
		return brain.Plan{}, err
	}
	return v.Preview(path, text)
}

// Accept writes a previewed note and its MEMORY.md line, commits them to
// the vault's git, then keeps the suggestion from coming back. Once the
// note is written the result is no error: Accepted says what came after.
func (s *BrainService) Accept(id string, p brain.Plan) (Accepted, error) {
	v, err := s.open() // Write holds its own lock, and makes the plan again
	if err != nil {
		return Accepted{}, err
	}
	// The session the suggestion came from, for the commit message.
	var session string
	if id != "" {
		if cs, err := s.Candidates(); err == nil {
			for _, c := range cs {
				if c.ID == id {
					session = c.Session
				}
			}
		}
	}
	msg := "brain: add " + strings.TrimSuffix(path.Base(p.Path), ".md")
	if session != "" {
		msg += " (session " + short(session) + ")"
	}
	s.accepting.Lock()
	defer s.accepting.Unlock()
	want, err := v.Preview(p.Path, p.Text) // Write refuses unless p is this plan
	if err != nil {
		return Accepted{}, err
	}
	held := unsaved(v.Root, noteFiles(want))
	if err := v.Write(p); err != nil {
		return Accepted{}, err
	}
	acc := commitUnlessHeld(v.Root, noteFiles(p), held, msg)
	if id != "" {
		if err := s.Dismiss(id); err != nil {
			acc.Error = join(acc.Error, err.Error())
		}
	}
	return acc, nil
}

// Accepted is a note written to the vault, and its commit.
type Accepted struct {
	Path   string `json:"path"`
	Commit string `json:"commit"` // "" when the vault has no git, or the commit failed
	NoGit  bool   `json:"noGit"`
	Error  string `json:"error,omitempty"` // written, but the commit (or the bookkeeping after it) failed
}

// noteFiles are the files a new note's write touches: the note, and its
// MEMORY.md when it got a line.
func noteFiles(p brain.Plan) []string {
	files := []string{path.Clean(p.Path)}
	if p.Index != "" {
		files = append(files, path.Clean(p.Index))
	}
	return files
}

// unsaved is why the files a write is about to touch must not be committed
// after it, or "": a commit takes a file whole as it is on disk, so one
// with the user's own uncommitted changes would take them too (and Undo
// would then take them back). A vault without git has nothing to keep.
func unsaved(root string, files []string) string {
	dirty, err := commit.Dirty(root, files)
	switch {
	case errors.Is(err, commit.ErrNoGit):
		return ""
	case err != nil:
		return "not committed: could not tell whether you have unsaved changes (" + err.Error() + "); commit it in the vault by hand"
	case len(dirty) > 0:
		return "not committed: you have unsaved changes in " + strings.Join(dirty, ", ") + "; commit them in the vault first"
	}
	return ""
}

// commitUnlessHeld is commitNote, unless held says why not: then the note
// is written and nothing is committed, so there is nothing to undo.
func commitUnlessHeld(root string, files []string, held, msg string) Accepted {
	if held != "" {
		return Accepted{Path: files[0], Error: held}
	}
	return commitNote(root, files, msg)
}

// commitNote commits a written note's files and nothing else. A vault
// without its own git is no error: the note is there, only undo is not.
func commitNote(root string, files []string, msg string) Accepted {
	acc := Accepted{Path: files[0]}
	sha, err := commit.Commit(root, files, msg)
	switch {
	case errors.Is(err, commit.ErrNoGit):
		acc.NoGit = true
	case err != nil:
		acc.Error = "the note is written, but the commit failed: " + err.Error()
	default:
		acc.Commit = sha
	}
	return acc
}

// short is a session id as a commit message names it.
func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
