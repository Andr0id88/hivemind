package team

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var teamID = regexp.MustCompile(`^team-[a-zA-Z0-9_-]+$`)

const reportLimit = 512 << 10

type Report struct {
	Name     string `json:"name"`
	Hash     string `json:"hash"`
	Size     int    `json:"size"`
	Reviewed bool   `json:"reviewed"`
	Error    string `json:"error,omitempty"`
}
type History struct {
	Team
	Reports []Report `json:"reports"`
}
type HistoryList struct {
	Teams    []History `json:"teams"`
	Warnings []string  `json:"warnings"`
}

// The manifest's recorded paths are never used to read reports. os.Root
// contains reads in the known data directory, including symlink resolution.
func (l Launcher) root(id string) (*os.Root, error) {
	if !teamID.MatchString(id) {
		return nil, errors.New("invalid team ID")
	}
	root, err := os.OpenRoot(filepath.Join(l.Data, "teams"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.OpenRoot(id)
}
func readSmall(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(b)) > limit {
		return nil, errors.New("file exceeds preview size limit")
	}
	return b, err
}
func (l Launcher) Load(id string) (Team, error) {
	root, err := l.root(id)
	if err != nil {
		return Team{}, err
	}
	defer root.Close()
	b, err := readSmall(root, "team.json", 128<<10)
	if err != nil {
		return Team{}, err
	}
	var t Team
	if err = json.Unmarshal(b, &t); err != nil {
		return t, err
	}
	if t.ID != id || len(t.Members) < 2 || len(t.Members) > MaxMembers || t.Members[0].Role != "lead" {
		return t, errors.New("invalid team manifest")
	}
	seen := map[string]bool{}
	for _, m := range t.Members {
		if role(m.Role).ID == "" || seen[m.Role] {
			return t, errors.New("invalid manifest roles")
		}
		seen[m.Role] = true
	}
	t.Handoffs = filepath.Join(l.Data, "teams", id)
	return t, nil
}
func reportNames(t Team) []string {
	names := []string{"plan.md", "outcome.md"}
	for _, m := range t.Members[1:] {
		names = append(names, m.Role+".md")
	}
	return names
}
func fingerprint(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func (l Launcher) Report(id, name string) (string, string, error) {
	t, err := l.Load(id)
	if err != nil {
		return "", "", err
	}
	valid := false
	for _, n := range reportNames(t) {
		if n == name {
			valid = true
		}
	}
	if !valid {
		return "", "", errors.New("unknown team report")
	}
	root, err := l.root(id)
	if err != nil {
		return "", "", err
	}
	defer root.Close()
	b, err := readSmall(root, name, reportLimit)
	if err != nil {
		return "", "", err
	}
	return string(b), fingerprint(b), nil
}
func reviewed(root *os.Root) (map[string]string, error) {
	m := map[string]string{}
	b, err := readSmall(root, "reviewed.json", 64<<10)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(b, &m)
	if m == nil {
		m = map[string]string{}
	}
	return m, err
}
func (l Launcher) History() (HistoryList, error) {
	out := HistoryList{Teams: []History{}, Warnings: []string{}}
	entries, err := os.ReadDir(filepath.Join(l.Data, "teams"))
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || !teamID.MatchString(entry.Name()) {
			continue
		}
		t, err := l.Load(entry.Name())
		if err != nil {
			out.Warnings = append(out.Warnings, entry.Name()+": "+err.Error())
			continue
		}
		root, err := l.root(t.ID)
		if err != nil {
			return out, err
		}
		marks, markErr := reviewed(root)
		if markErr != nil {
			out.Warnings = append(out.Warnings, t.ID+" review state: "+markErr.Error())
		}
		h := History{Team: t, Reports: []Report{}}
		for _, name := range reportNames(t) {
			r := Report{Name: name}
			b, e := readSmall(root, name, reportLimit)
			if e == nil {
				r.Hash = fingerprint(b)
				r.Size = len(b)
				r.Reviewed = marks[name] == r.Hash
			} else if !errors.Is(e, os.ErrNotExist) {
				r.Error = e.Error()
			}
			h.Reports = append(h.Reports, r)
		}
		root.Close()
		out.Teams = append(out.Teams, h)
	}
	sort.Slice(out.Teams, func(i, j int) bool { return out.Teams[i].Created.After(out.Teams[j].Created) })
	return out, nil
}

// Review markers acknowledge these exact report bytes, not project approval.
func (l Launcher) MarkReviewed(id, name, seen string) error {
	text, hash, err := l.Report(id, name)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" || seen == "" || seen != hash {
		return errors.New("report changed; reopen it before marking it read")
	}
	root, err := l.root(id)
	if err != nil {
		return err
	}
	defer root.Close()
	marks, err := reviewed(root)
	if err != nil {
		return err
	}
	marks[name] = hash
	b, err := json.Marshal(marks)
	if err != nil {
		return err
	}
	// An unpredictable exclusive file avoids following a pre-existing temp link.
	tmp := fmt.Sprintf(".reviewed-%d.tmp", time.Now().UnixNano())
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, w := f.Write(b)
	c := f.Close()
	if err = errors.Join(w, c); err != nil {
		return err
	}
	return root.Rename(tmp, "reviewed.json")
}
