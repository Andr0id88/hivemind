package services

import (
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/commands"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

// CommandsService searches every shell command any agent ran. It reads the
// cache only; the commands it returns are masked.
type CommandsService struct {
	hub *overview.Hub

	// One matcher while the patterns stay the same: it remembers what it
	// has matched, and a month of commands takes seconds the first time.
	mu   sync.Mutex
	m    *commands.Matcher
	pats string
	warm sync.Once
}

func NewCommandsService(hub *overview.Hub) *CommandsService { return &CommandsService{hub: hub} }

// matcher is the matcher for these patterns, made again only when they change.
func (s *CommandsService) matcher(own []string) (*commands.Matcher, error) {
	key := strings.Join(own, "\x00")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m != nil && s.pats == key {
		return s.m, nil
	}
	m, err := commands.NewMatcher(own)
	if err != nil {
		return nil, err
	}
	s.m, s.pats = m, key
	return m, nil
}

// CommandResults are a search's commands and the risky patterns in use.
type CommandResults struct {
	Rows     []commands.View `json:"rows"`
	Counts   commands.Counts `json:"counts"` // the query in each status, its own status left out
	Patterns []string        `json:"patterns"`
	Own      bool            `json:"own"` // the patterns are config.toml's, not the built-in ones
}

func (s *CommandsService) Search(q commands.Query) (CommandResults, error) {
	cfg := userconfig.Load(userconfig.DefaultPath())
	if cfg.Error != "" {
		// Not the built-in patterns in its place: that would say a command
		// is harmless by rules I did not choose.
		return CommandResults{}, errors.New(cfg.Path + ": " + cfg.Error)
	}
	own := cfg.Commands.Risky
	m, err := s.matcher(own)
	if err != nil {
		return CommandResults{}, err
	}
	// The view is open: the last month, matched in the background, so a
	// longer period answers at once when it is asked for.
	s.warm.Do(func() {
		go commands.Count(s.hub.Store, commands.Query{Since: time.Now().AddDate(0, 0, -30)}, m)
	})
	rows, err := commands.Search(s.hub.Store, q, m)
	if err != nil {
		return CommandResults{}, err
	}
	// A next page has the counts already.
	var counts commands.Counts
	if q.Before == nil {
		if counts, err = commands.Count(s.hub.Store, q, m); err != nil {
			return CommandResults{}, err
		}
	}
	pats := own
	if len(pats) == 0 {
		pats = commands.DefaultRisky
	}
	return CommandResults{Rows: rows, Counts: counts, Patterns: pats, Own: len(own) > 0}, nil
}
