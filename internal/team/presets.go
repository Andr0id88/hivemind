package team

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Preset struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Members []Member `json:"members"`
}

func (l Launcher) Presets() ([]Preset, error) {
	root, err := os.OpenRoot(l.Data)
	if errors.Is(err, os.ErrNotExist) {
		return []Preset{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	b, err := readSmall(root, "team-presets.json", 256<<10)
	if errors.Is(err, os.ErrNotExist) {
		return []Preset{}, nil
	}
	if err != nil {
		return nil, err
	}
	var ps []Preset
	err = json.Unmarshal(b, &ps)
	if ps == nil {
		ps = []Preset{}
	}
	return ps, err
}
func (l Launcher) SavePreset(p Preset) (Preset, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || len(p.Name) > 80 {
		return p, errors.New("name the preset (up to 80 bytes)")
	}
	// Use the existing launch validation, without preflight or any process launch.
	if _, err := validate(Request{Dir: l.Data, Goal: "Validate team preset", Members: p.Members}); err != nil {
		return p, err
	}
	p.Members = slices.Clone(p.Members)
	for i := range p.Members {
		p.Members[i].Pane = ""
	}
	all, err := l.Presets()
	if err != nil {
		return p, err
	}
	index := -1
	for i, x := range all {
		if x.ID == p.ID && p.ID != "" {
			index = i
		}
		if strings.EqualFold(x.Name, p.Name) && x.ID != p.ID {
			return p, errors.New("a preset already has that name")
		}
	}
	if p.ID != "" && index < 0 {
		return p, errors.New("preset no longer exists")
	}
	if index < 0 {
		if len(all) >= 50 {
			return p, errors.New("remove a preset before adding another (limit 50)")
		}
		p.ID = "preset-" + rand.Text()
		all = append(all, p)
	} else {
		all[index] = p
	}
	return p, l.writePresets(all)
}
func (l Launcher) DeletePreset(id string) error {
	all, err := l.Presets()
	if err != nil {
		return err
	}
	next := slices.DeleteFunc(all, func(p Preset) bool { return p.ID == id })
	return l.writePresets(next)
}
func (l Launcher) writePresets(ps []Preset) error {
	b, err := json.MarshalIndent(ps, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > 256<<10 {
		return errors.New("team preset file is too large")
	}
	if err = os.MkdirAll(l.Data, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(l.Data, ".team-presets-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, w := f.Write(b)
	c := f.Close()
	if err = errors.Join(w, c); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(l.Data, "team-presets.json"))
}
