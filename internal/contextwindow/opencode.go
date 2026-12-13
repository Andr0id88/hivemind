package contextwindow

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
)

// readOpencode is the context of an opencode session's latest model call:
// the input it read (uncached input, cache reads and writes; opencode counts them
// apart), against the window opencode.json configures for its model,
// provider.<providerID>.models.<model id>.limit.context. opencode records
// no window of its own, so a model opencode.json sets no window for gives
// no reading, never a guessed one. A configuration or database that cannot
// be read is an error.
func readOpencode(path string) Snapshot {
	s, err := opencode.ReadSession(path)
	switch {
	case errors.Is(err, agent.ErrRetry):
		return Unknown("opencode was writing this session; the next reading follows shortly")
	case err != nil:
		return Snapshot{Reason: "Context unavailable", Error: fmt.Sprintf("Could not read context: %v", err)}
	}
	for i := len(s.Messages) - 1; i >= 0; i-- {
		m := s.Messages[i]
		if m.Type != "assistant" {
			continue
		}
		r, err := opencode.ParseReply(m)
		if err != nil || r.Tokens == nil {
			continue
		}
		window, err := opencodeWindow(r.Provider, r.Model)
		if err != nil {
			return Snapshot{Reason: "Context unavailable", Error: fmt.Sprintf("Could not read context: %v", err)}
		}
		if window == nil {
			return Unknown(fmt.Sprintf("opencode.json sets no context window (limit.context) for %s/%s", r.Provider, r.Model))
		}
		used := r.Tokens.Input + r.Tokens.CacheRead + r.Tokens.CacheWrite
		if !valid(&used) {
			return Unknown("Latest model call has no usable context token count")
		}
		return Snapshot{Tokens: ptr(used), Limit: window, Model: r.Model, At: m.At, Source: "Latest model call's input; window from opencode.json"}
	}
	return Unknown("No current context reading was found in recent transcript data")
}

// opencodeWindow is the context window opencode.json in opencode's
// configuration folder sets for a provider's model; nil when it sets none
// or there is no opencode.json.
func opencodeWindow(provider, model string) (*int64, error) {
	path := filepath.Join(agent.OpencodeConfigDir(), "opencode.json")
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Provider map[string]struct {
			Models map[string]struct {
				Limit struct {
					Context *int64 `json:"context"`
				} `json:"limit"`
			} `json:"models"`
		} `json:"provider"`
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return limit(cfg.Provider[provider].Models[model].Limit.Context), nil
}
