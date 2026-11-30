package services

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/corrections"
	"github.com/Andr0id88/hivemind/internal/instructions"
	"github.com/Andr0id88/hivemind/internal/overview"
)

// CorrectionsService proposes rules from the corrections I repeat. It only
// reads, except two things I do by hand: dismissing a proposal, and adding a
// rule to an instructions file after its preview.
type CorrectionsService struct {
	hub *overview.Hub
	mu  sync.Mutex
	// The last proposals, until a prompt arrives: reading every prompt
	// takes a moment.
	stamp string
	last  []corrections.Proposal
}

func NewCorrectionsService(hub *overview.Hub) *CorrectionsService {
	return &CorrectionsService{hub: hub}
}

func (s *CorrectionsService) file() string {
	return filepath.Join(s.hub.Paths.Data, "corrections.json")
}

// dismissals are the proposals I dismissed or added: by the prompts
// behind them, so they never come back under another word (and, from
// before, by proposal id).
type dismissals struct {
	Dismissed []string `json:"dismissed"`
}

// dismissed reads them. A file that is there but cannot be read is an
// error, not an empty list: that would bring every dismissal back, and the
// next one would write over the rest.
func (s *CorrectionsService) dismissed() (map[string]bool, error) {
	out := map[string]bool{}
	b, err := os.ReadFile(s.file())
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var d dismissals
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("%s cannot be read (%v); move it aside to start over", s.file(), err)
	}
	for _, id := range d.Dismissed {
		out[id] = true
	}
	return out, nil
}

// Proposals are the rules the corrections suggest, most repeated first.
func (s *CorrectionsService) Proposals() ([]corrections.Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.proposals()
}

func (s *CorrectionsService) proposals() ([]corrections.Proposal, error) {
	d, err := s.dismissed()
	if err != nil {
		return nil, err
	}
	stamp, err := s.hub.Store.PromptStamp()
	if err != nil {
		return nil, err
	}
	if stamp == s.stamp && s.last != nil {
		return s.last, nil
	}
	ps, err := s.hub.Store.AllPrompts()
	if err != nil {
		return nil, err
	}
	out := corrections.Find(ps, d)
	if out == nil {
		out = []corrections.Proposal{}
	}
	s.stamp, s.last = stamp, out
	return out, nil
}

// Dismiss hides a proposal for good: the prompts behind it never make a
// proposal again.
func (s *CorrectionsService) Dismiss(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.dismissed()
	if err != nil {
		return err
	}
	ps, err := s.proposals()
	if err != nil {
		return err
	}
	d[id] = true
	for _, p := range ps {
		if p.ID == id {
			for _, h := range p.Hits() {
				d[h] = true
			}
		}
	}
	ids := make([]string, 0, len(d))
	for k := range d {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	b, _ := json.MarshalIndent(dismissals{ids}, "", "  ")
	if err := os.MkdirAll(filepath.Dir(s.file()), 0o700); err != nil {
		return err
	}
	tmp := s.file() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.file()); err != nil {
		return err
	}
	s.last = nil // read again with the dismissal
	return nil
}

// RuleTargets are the global instructions files that exist, with who reads
// each: where a rule can go.
func (s *CorrectionsService) RuleTargets() []instructions.File {
	h := agent.ConfigHomes()
	var out []instructions.File
	for _, f := range instructions.Global(h).Files {
		if f.Exists {
			out = append(out, f)
		}
	}
	return out
}

// RulePreview is the file as adding the rule would leave it, and the diff.
type RulePreview struct {
	Text string                  `json:"text"`
	Diff instructions.DiffResult `json:"diff"`
}

const maxRule = 2 << 10

// target is path when it is one of RuleTargets, a regular file (through a
// link): never another file the window names.
func (s *CorrectionsService) target(path string) error {
	ok := false
	for _, t := range s.RuleTargets() {
		ok = ok || t.Path == filepath.Clean(path)
	}
	if !ok || !inScope(path) {
		return errors.New("not one of the instructions files rules go to")
	}
	if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	return nil
}

func (s *CorrectionsService) PreviewRule(path, rule string) (RulePreview, error) {
	if err := s.target(path); err != nil {
		return RulePreview{}, err
	}
	if len(rule) > maxRule {
		return RulePreview{}, errors.New("a rule is a line or two, not a document")
	}
	text, err := instructions.AppendPreview(path, rule)
	if err != nil {
		return RulePreview{}, err
	}
	old, _ := os.ReadFile(path)
	return RulePreview{Text: text, Diff: instructions.Diff(string(old), text)}, nil
}

// AddRule writes the previewed file, unless it changed since.
func (s *CorrectionsService) AddRule(path, rule, preview string) error {
	if err := s.target(path); err != nil {
		return err
	}
	if len(rule) > maxRule {
		return errors.New("a rule is a line or two, not a document")
	}
	return instructions.AppendTo(path, rule, preview)
}
