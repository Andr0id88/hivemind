// Package worklist orders sessions as the user returns to them: favourites,
// then the sessions they worked in by last activity, then the short and
// automated ones (reviews, specialists, briefs, Codex's own runs).
package worklist

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Andr0id88/hivemind/internal/store"
)

const (
	SessionFavs = "sessions"
	PromptFavs  = "prompts"
	ProjectFavs = "projects"
)

func SessionKey(agent, id string) string { return agent + "/" + id }

// Short is a session the user did not work in: the agent ran it on its own,
// or it has two prompts or fewer.
func Short(s store.SessionInfo) bool { return s.Automated || s.Prompts <= 2 }

type Entry struct {
	store.SessionInfo
	Fav   bool `json:"fav"`
	Short bool `json:"short"`
}

// Arrange orders listed (newest activity first) for the user: favourites in
// the order they were made (looked up when outside listed, and kept only
// in scope), then the rest that are not short, then the short.
func Arrange(listed []store.SessionInfo, favs []string, lookup func(agent, id string) (store.SessionInfo, bool), inScope func(store.SessionInfo) bool) []Entry {
	byKey := map[string]store.SessionInfo{}
	for _, s := range listed {
		byKey[SessionKey(s.Agent, s.ID)] = s
	}
	var out []Entry
	seen := map[string]bool{}
	for _, k := range favs {
		s, ok := byKey[k]
		if !ok && lookup != nil {
			agent, id, cut := strings.Cut(k, "/")
			if cut {
				s, ok = lookup(agent, id)
			}
		}
		if !ok || seen[k] || !inScope(s) {
			continue
		}
		seen[k] = true
		out = append(out, Entry{SessionInfo: s, Fav: true})
	}
	var short []Entry
	for _, s := range listed {
		if seen[SessionKey(s.Agent, s.ID)] {
			continue
		}
		if Short(s) {
			short = append(short, Entry{SessionInfo: s, Short: true})
		} else {
			out = append(out, Entry{SessionInfo: s})
		}
	}
	return append(out, short...)
}

// Marks is what the user marked and used, per machine: favourite sessions
// and prompts, and each saved prompt's last values. A file of its own in
// Hivemind's data directory: prefs.json holds short settings (256 bytes a
// value), and a favourites list or a typed value can be longer.
type Marks struct {
	path string
	mu   sync.Mutex
}

type marksFile struct {
	Favs map[string][]string `json:"favs"`
	Used map[string]used     `json:"used"`
}

type used struct {
	Values map[string]string `json:"values"`
	At     string            `json:"at"`
}

func OpenMarks(path string) *Marks { return &Marks{path: path} }

// read is the file, or empty: losing a mark must not stop the app.
func (m *Marks) read() marksFile {
	f := marksFile{Favs: map[string][]string{}, Used: map[string]used{}}
	if b, err := os.ReadFile(m.path); err == nil {
		json.Unmarshal(b, &f)
	}
	if f.Favs == nil {
		f.Favs = map[string][]string{}
	}
	if f.Used == nil {
		f.Used = map[string]used{}
	}
	return f
}

func (m *Marks) write(f marksFile) error {
	b, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(m.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.path), ".marks-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), 0o600)
	}
	if err == nil {
		err = os.Rename(tmp.Name(), m.path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// Favs is a favourites list, oldest first.
func (m *Marks) Favs(kind string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.read().Favs[kind]
}

// SetFav makes item a favourite (at the end) or not. One already a
// favourite keeps its place: the list does not reshuffle.
func (m *Marks) SetFav(kind, item string, on bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.read()
	favs := f.Favs[kind]
	if on == slices.Contains(favs, item) {
		return nil
	}
	if on {
		favs = append(favs, item)
	} else {
		favs = slices.DeleteFunc(favs, func(x string) bool { return x == item })
	}
	f.Favs[kind] = favs
	return m.write(f)
}

// Used is a saved prompt's last values and when it was used ("" never).
func (m *Marks) Used(id string) (map[string]string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.read().Used[id]
	return u.Values, u.At
}

// SetUsed remembers a saved prompt's values and when it was used.
func (m *Marks) SetUsed(id string, values map[string]string, at string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	f := m.read()
	f.Used[id] = used{Values: values, At: at}
	return m.write(f)
}
