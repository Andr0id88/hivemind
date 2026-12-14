// Package settings is how Hivemind looks and behaves, as one typed table.
// A setting's value is its built-in default, overridden by what the
// Settings view saved (prefs.json), overridden by config.toml, which the
// user writes by hand and the app only reads: a value pinned in dotfiles is
// the same on every machine that pulls them.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/Andr0id88/hivemind/internal/prefs"
)

type Kind string

const (
	Bool   Kind = "bool"
	Int    Kind = "int"
	Float  Kind = "float"
	Enum   Kind = "enum"
	String Kind = "string"
	List   Kind = "list" // an ordered list of ids
)

type Choice struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Def is one setting.
type Def struct {
	Key     string   `json:"key"`
	Group   string   `json:"group"`
	Label   string   `json:"label"`
	Help    string   `json:"help,omitempty"`
	Kind    Kind     `json:"kind"`
	Default any      `json:"default"`
	Min     float64  `json:"min,omitempty"`
	Max     float64  `json:"max,omitempty"`
	Step    float64  `json:"step,omitempty"`
	Choices []Choice `json:"choices,omitempty"` // Enum: the values; List: the ids; String: suggested values with labels
	// Legacy are Enum values still accepted from prefs.json and config.toml
	// but no longer offered: a saved one keeps working and shows its label.
	Legacy  []Choice `json:"legacy,omitempty"`
	Pattern string   `json:"pattern,omitempty"`
	Suggest []string `json:"suggest,omitempty"`
	// Placeholder is what an empty String means, shown in the empty field.
	Placeholder string `json:"placeholder,omitempty"`
	// TOML is the setting's path in config.toml: "" for the same as Key,
	// "-" for none (app state, not a choice worth pinning).
	TOML  string `json:"toml"`
	NoRow bool   `json:"noRow,omitempty"` // kept, but not shown as a row of its own
	// When names the setting and values that make this row apply,
	// "terminal.background=live" or "key=a|b": the window hides it otherwise.
	When string `json:"when,omitempty"`
}

func (d Def) tomlPath() string {
	if d.TOML == "" {
		return d.Key
	}
	return d.TOML
}

// Value is a setting's effective value and the layer it came from:
// "default", "ui" (prefs.json) or "toml".
type Value struct {
	Value   any    `json:"value"`
	Source  string `json:"source"`
	Invalid bool   `json:"invalid,omitempty"` // the saved preference could not be read or validated
}

// State is every setting at one moment.
type State struct {
	ConfigError string           `json:"configError,omitempty"` // the whole file was unreadable, so any pin could be missing
	Values      map[string]Value `json:"values"`
	Problems    []string         `json:"problems"` // config.toml values that were not used, and why
	Path        string           `json:"path"`     // config.toml
}

const prefix = "set."

// legacy is where a setting was kept before there were settings: read
// while the Settings view has saved nothing for it, forgotten on reset.
var legacy = map[string]struct {
	key   string
	value func(string) any
}{
	"ui.theme":       {"theme", func(v string) any { return v }},
	"notify.waiting": {"inbox.notify", func(v string) any { return v == "on" }},
}

type Store struct {
	p     *prefs.Prefs
	path  string
	byKey map[string]Def
}

// New reads and writes through p (the process's one prefs.json) and reads
// config.toml at tomlPath on every State.
func New(p *prefs.Prefs, tomlPath string) *Store {
	s := &Store{p: p, path: tomlPath, byKey: map[string]Def{}}
	for _, d := range defs {
		s.byKey[d.Key] = d
	}
	return s
}

func (s *Store) Defs() []Def { return defs }

// Default is key's default value from the schema, nil for an unknown key.
func Default(key string) any {
	for _, d := range defs {
		if d.Key == key {
			return clone(d.Default)
		}
	}
	return nil
}

// Retired themes remain readable for existing preferences and config.toml
// pins. New writes still have to name a current choice.
func normalizeSaved(d Def, raw any) (any, error) {
	if d.Key == "sidebar.theme" {
		switch raw {
		case "core":
			raw = "leaves"
		case "motion":
			raw = "circuit"
		case "spine":
			raw = "living"
		case "prism":
			raw = "tidal"
		}
	}
	return normalize(d, raw)
}

// State merges the three layers. A config.toml that cannot be read, or one
// value in it that is wrong, is a problem, never a failure: that value
// falls back to the layers below.
func (s *Store) State() State {
	st := State{Values: map[string]Value{}, Problems: []string{}, Path: s.path}
	all, prefErr := s.p.Snapshot()
	if prefErr != nil {
		st.Problems = append(st.Problems, "Could not refresh saved preferences: "+prefErr.Error())
	}
	file, problem := readTOML(s.path)
	if problem != "" {
		st.ConfigError = problem
		st.Problems = append(st.Problems, problem)
	}
	for _, d := range defs {
		v := Value{Value: clone(d.Default), Source: "default", Invalid: s.p.LoadFailed()}
		if raw, ok := all[prefix+d.Key]; ok {
			v.Invalid = true
			var x any
			if json.Unmarshal([]byte(raw), &x) == nil {
				if n, err := normalizeSaved(d, x); err == nil {
					v = Value{Value: n, Source: "ui"}
				}
			}
		} else if l, ok := legacy[d.Key]; ok && all[l.key] != "" {
			if n, err := normalize(d, l.value(all[l.key])); err == nil {
				v = Value{Value: n, Source: "ui"}
			}
		}
		// A stale display value must not authorize a model for Bug hunt.
		// A valid explicit config pin still takes precedence.
		if prefErr != nil {
			v.Invalid = true
		}
		if tp := d.tomlPath(); tp != "-" {
			if raw, ok, err := lookup(file, tp); err != nil {
				st.Problems = append(st.Problems, tp+": "+err.Error())
			} else if ok {
				if n, err := normalizeSaved(d, raw); err == nil {
					v = Value{Value: n, Source: "toml"}
				} else {
					st.Problems = append(st.Problems, tp+": "+err.Error())
				}
			}
		}
		st.Values[d.Key] = v
	}
	// Background was a switch and an image before it was a choice: until it
	// is chosen, in Settings or config.toml, it follows them.
	if v := st.Values["terminal.background"]; v.Source == "default" {
		switch {
		case st.Values["terminal.wallpaper"].Value == false:
			v.Value = "none"
		case st.Values["terminal.wallpaper_image"].Value != "":
			v.Value = "image"
		}
		st.Values["terminal.background"] = v
	}
	// Preserve the old automatic-resume preference until a recovery mode is chosen.
	if v := st.Values["startup.recovery"]; v.Source == "default" && st.Values["startup.restore"].Value == true {
		v.Value = "automatic"
		st.Values["startup.recovery"] = v
	}
	return st
}

func readTOML(path string) (map[string]any, string) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ""
	}
	if err != nil {
		return nil, err.Error()
	}
	var m map[string]any
	if err := toml.Unmarshal(b, &m); err != nil {
		return nil, err.Error()
	}
	return m, ""
}

func lookup(m map[string]any, path string) (any, bool, error) {
	parts := strings.Split(path, ".")
	for i, p := range parts {
		v, ok := m[p]
		if !ok {
			return nil, false, nil
		}
		if i == len(parts)-1 {
			return v, true, nil
		}
		if m, ok = v.(map[string]any); !ok {
			return nil, false, fmt.Errorf("expected a [%s] table", strings.Join(parts[:i+1], "."))
		}
	}
	return nil, false, nil
}

// normalize checks raw against d and returns it in its one Go type: bool,
// int, float64, string or []string. Numbers come as float64 from JSON and
// int64 from TOML.
func normalize(d Def, raw any) (any, error) {
	switch d.Kind {
	case Bool:
		b, ok := raw.(bool)
		if !ok {
			return nil, errors.New("true or false")
		}
		return b, nil
	case Int, Float:
		var f float64
		switch x := raw.(type) {
		case int64:
			f = float64(x)
		case int:
			f = float64(x)
		case float64:
			f = x
		default:
			return nil, errors.New("a number")
		}
		if d.Kind == Int && f != math.Trunc(f) {
			return nil, errors.New("a whole number")
		}
		if math.IsNaN(f) || math.IsInf(f, 0) || f < d.Min || f > d.Max {
			return nil, fmt.Errorf("between %s and %s", num(d.Min), num(d.Max))
		}
		if d.Kind == Int {
			return int(f), nil
		}
		return f, nil
	case Enum:
		str, ok := raw.(string)
		if !ok {
			return nil, errors.New("a string")
		}
		for _, c := range append(append([]Choice{}, d.Choices...), d.Legacy...) {
			if c.Value == str {
				return str, nil
			}
		}
		vals := make([]string, len(d.Choices))
		for i, c := range d.Choices {
			vals[i] = fmt.Sprintf("%q", c.Value)
		}
		return nil, errors.New("one of " + strings.Join(vals, ", "))
	case String:
		str, ok := raw.(string)
		if !ok {
			return nil, errors.New("a string")
		}
		if len(str) > 200 {
			return nil, errors.New("at most 200 characters")
		}
		if d.Pattern != "" && !regexp.MustCompile(d.Pattern).MatchString(str) {
			return nil, errors.New("not in the right form")
		}
		return str, nil
	case List:
		var items []any
		switch x := raw.(type) {
		case []any:
			items = x
		case []string:
			for _, s := range x {
				items = append(items, s)
			}
		default:
			return nil, errors.New("a list of names")
		}
		if len(items) > 32 {
			return nil, errors.New("at most 32 names")
		}
		out := []string{}
		for _, it := range items {
			str, ok := it.(string)
			if !ok || str == "" || len(str) > 64 {
				return nil, errors.New("a list of names")
			}
			out = append(out, str)
		}
		return out, nil
	}
	return nil, errors.New("unknown kind")
}

func num(f float64) string { return fmt.Sprint(f) }

func clone(v any) any {
	if l, ok := v.([]string); ok {
		return append([]string{}, l...)
	}
	return v
}

func (s *Store) Get(key string) any { return s.State().Values[key].Value }

func (s *Store) Bool(key string) bool     { b, _ := s.Get(key).(bool); return b }
func (s *Store) Int(key string) int       { i, _ := s.Get(key).(int); return i }
func (s *Store) Float(key string) float64 { f, _ := s.Get(key).(float64); return f }
func (s *Store) String(key string) string { str, _ := s.Get(key).(string); return str }
func (s *Store) List(key string) []string { l, _ := s.Get(key).([]string); return l }

// Set saves a value from the Settings view. A key config.toml sets is
// refused: the file would win anyway, and saying so beats a change that
// silently does nothing.
func (s *Store) Set(key string, v any) error {
	d, ok := s.byKey[key]
	if !ok {
		return fmt.Errorf("no setting %q", key)
	}
	n, err := normalize(d, v)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	if err := s.checkPin(d); err != nil {
		return err
	}
	b, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return s.p.Set(prefix+key, string(b))
}

// Recheck before both saving and resetting. The file can change after the
// window last read the setting, including during a group reset.
func (s *Store) checkPin(d Def) error {
	if d.tomlPath() != "-" && s.State().Values[d.Key].Source == "toml" {
		return fmt.Errorf("%s is set in config.toml; edit it there", d.tomlPath())
	}
	return nil
}

// Reset forgets what the Settings view saved for key.
func (s *Store) Reset(key string) error {
	d, ok := s.byKey[key]
	if !ok {
		return fmt.Errorf("no setting %q", key)
	}
	if err := s.checkPin(d); err != nil {
		return err
	}
	if l, ok := legacy[key]; ok {
		if err := s.p.Delete(l.key); err != nil {
			return err
		}
	}
	return s.p.Delete(prefix + key)
}

// TOMLSnippet is every value the Settings view saved, as config.toml text,
// to pin them in dotfiles.
func (s *Store) TOMLSnippet() string {
	root := map[string]any{}
	st := s.State()
	for _, d := range defs {
		v := st.Values[d.Key]
		if v.Source != "ui" || d.tomlPath() == "-" {
			continue
		}
		parts := strings.Split(d.tomlPath(), ".")
		m := root
		for _, p := range parts[:len(parts)-1] {
			sub, ok := m[p].(map[string]any)
			if !ok {
				sub = map[string]any{}
				m[p] = sub
			}
			m = sub
		}
		m[parts[len(parts)-1]] = v.Value
	}
	if len(root) == 0 {
		return ""
	}
	b, err := toml.Marshal(root)
	if err != nil {
		return ""
	}
	return string(b)
}
