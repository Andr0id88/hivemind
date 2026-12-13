// Package pairs remembers which partner pane the Agent menu opened for which
// session: what Hand back pastes into, and where from. Kept in a small file,
// so it outlives an app restart; a pair whose pane is gone is dropped.
package pairs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// Place is where an agent runs: a workspace pane ("%N") or a terminal tab.
type Place struct {
	Kind string `json:"kind"` // "pane" or "tab"
	ID   string `json:"id"`
}

// Pair is a partner agent opened about a session.
type Pair struct {
	Action      string    `json:"action"`
	From        string    `json:"from"`    // the original agent
	Session     string    `json:"session"` // its session
	Dir         string    `json:"dir"`
	Origin      Place     `json:"origin"`
	Partner     string    `json:"partner"` // the partner agent
	PartnerPane string    `json:"partnerPane"`
	Started     time.Time `json:"started"`
	// Server is the tmux server the panes are on ("pid:start"): pane ids
	// start again at %0 on a new server, so a pair from another is stale.
	Server string `json:"server"`
	// Brief is how the partner's first prompt begins: what tells its session
	// from another agent's of the same kind in the same directory.
	Brief string `json:"brief,omitempty"`
}

// Book is the pairs file. The app and the hive handover CLI each open one
// on the same file, so every operation reads the file afresh under a lock
// on a sibling file and writes it back before letting go.
type Book struct {
	path string
	mu   sync.Mutex
}

// Open is the book at path; a missing or broken file is no pairs.
func Open(path string) *Book {
	return &Book{path: path}
}

// locked runs f on the pairs in the file, holding the in-process mutex and a
// flock on <path>.lock (exclusive when f may change them).
func (b *Book) locked(exclusive bool, f func([]Pair) ([]Pair, bool)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(b.path), 0o700); err != nil {
		return err
	}
	lf, err := os.OpenFile(b.path+".lock", os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer lf.Close()
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	for {
		err = syscall.Flock(int(lf.Fd()), how)
		if err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		return err
	}
	defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
	var ps []Pair
	if raw, err := os.ReadFile(b.path); err == nil {
		if json.Unmarshal(raw, &ps) != nil {
			ps = nil
		}
	}
	ps, changed := f(ps)
	if !changed {
		return nil
	}
	return b.write(ps)
}

// write replaces the file through a temporary file in the same directory.
func (b *Book) write(ps []Pair) error {
	raw, err := json.Marshal(ps)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(b.path), filepath.Base(b.path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), b.path)
}

// Add records a pair; a partner pane holds one pair, the newest.
func (b *Book) Add(p Pair) error {
	return b.locked(true, func(ps []Pair) ([]Pair, bool) {
		kept := ps[:0]
		for _, x := range ps {
			if x.PartnerPane != p.PartnerPane {
				kept = append(kept, x)
			}
		}
		return append(kept, p), true
	})
}

func (b *Book) ByPartner(pane string) (Pair, bool) {
	var found Pair
	var ok bool
	b.locked(false, func(ps []Pair) ([]Pair, bool) {
		for _, p := range ps {
			if p.PartnerPane == pane {
				found, ok = p, true
			}
		}
		return ps, false
	})
	return found, ok
}

// Prune keeps the pairs alive says are still there.
func (b *Book) Prune(alive func(Pair) bool) error {
	return b.locked(true, func(ps []Pair) ([]Pair, bool) {
		n := len(ps)
		kept := ps[:0]
		for _, p := range ps {
			if alive(p) {
				kept = append(kept, p)
			}
		}
		return kept, len(kept) != n
	})
}

const briefLimit = 200

// BriefHead is how a brief begins, for telling the partner's session apart.
func BriefHead(brief string) string {
	if len(brief) > briefLimit {
		end := briefLimit
		for end > 0 && !utf8.RuneStart(brief[end]) {
			end--
		}
		return brief[:end]
	}
	return brief
}

// MatchesBrief also recognizes pairs saved by older versions. When the
// byte cut split a rune, JSON expanded each invalid byte to U+FFFD. Only
// such saved heads can exceed the limit. Compare the exact old encoding.
func (p Pair) MatchesBrief(prompt string) bool {
	if len(p.Brief) > briefLimit && len(prompt) > briefLimit {
		return p.Brief == string([]rune(prompt[:briefLimit]))
	}
	return p.Brief == BriefHead(prompt)
}
