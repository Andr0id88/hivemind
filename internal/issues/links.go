package issues

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// SessionLink is an association only: it owns neither a session nor a worktree.
type SessionLink struct {
	ID       string    `json:"id"`
	IssueURL string    `json:"issueUrl"`
	Project  string    `json:"project"`
	Agent    string    `json:"agent"`
	Session  string    `json:"session"`
	Created  time.Time `json:"created"`
}
type LinkStore struct{ Dir string }

func OpenLinks(data string) *LinkStore {
	return &LinkStore{Dir: filepath.Join(data, "issue-session-links")}
}

var linkID = regexp.MustCompile(`^[a-f0-9]{64}$`)
var issueURL = regexp.MustCompile(`^https://github\.com/[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+/issues/[1-9][0-9]*$`)

func (s *LinkStore) Save(l SessionLink) (SessionLink, error) {
	l.IssueURL = strings.ToLower(strings.TrimSuffix(l.IssueURL, "/"))
	if !issueURL.MatchString(l.IssueURL) || !filepath.IsAbs(l.Project) || len(l.Project) > 4096 || l.Session == "" || len(l.Session) > 512 || !slices.Contains(agent.IDs, l.Agent) {
		return SessionLink{}, errors.New("invalid issue session association")
	}
	sum := sha256.Sum256([]byte(l.IssueURL + "\x00" + l.Agent + "\x00" + l.Session))
	l.ID = hex.EncodeToString(sum[:])
	l.Created = time.Now()
	if err := os.MkdirAll(s.Dir, 0700); err != nil {
		return SessionLink{}, err
	}
	// Each association has an independent identity; unrelated writes cannot be lost.
	b, err := json.Marshal(l)
	if err != nil {
		return SessionLink{}, err
	}
	f, err := os.CreateTemp(s.Dir, ".link-")
	if err != nil {
		return SessionLink{}, err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err != nil {
		f.Close()
		return SessionLink{}, err
	}
	if err = f.Close(); err != nil {
		return SessionLink{}, err
	}
	if err = os.Rename(f.Name(), filepath.Join(s.Dir, l.ID+".json")); err != nil {
		return SessionLink{}, err
	}
	return l, nil
}
func (s *LinkStore) List() ([]SessionLink, error) {
	out := []SessionLink{}
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if !linkID.MatchString(id) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var l SessionLink
		if err = json.Unmarshal(b, &l); err != nil {
			return nil, fmt.Errorf("read association %s: %w", id, err)
		}
		if l.ID != id {
			return nil, errors.New("association identity mismatch")
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out, nil
}
func (s *LinkStore) Remove(id string) error {
	if !linkID.MatchString(id) {
		return errors.New("invalid association id")
	}
	err := os.Remove(filepath.Join(s.Dir, id+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
