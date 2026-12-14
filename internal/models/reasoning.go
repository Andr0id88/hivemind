package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/Andr0id88/hivemind/internal/agent"
	"golang.org/x/sys/unix"
)

type ReasoningChoice struct {
	Effort      string `json:"effort"`
	Description string `json:"description"`
}
type ReasoningInfo struct {
	Model         string            `json:"model"`
	Source        string            `json:"source"`
	FetchedAt     string            `json:"fetchedAt"`
	ClientVersion string            `json:"clientVersion"`
	Default       string            `json:"default"`
	Choices       []ReasoningChoice `json:"choices"`
}

var effortName = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// CodexReasoning reuses the CLI's local model catalogue. It never guesses a
// cross-model effort matrix or contacts the provider. This is advertised cached
// capability, not a claim that the account or a future CLI accepts the request.
func CodexReasoning(h agent.Homes, model string) (ReasoningInfo, error) {
	info := ReasoningInfo{Model: model, Choices: []ReasoningChoice{}}
	if model == "" {
		return info, errors.New("choose an explicit model before overriding reasoning")
	}
	if h.Codex == "" {
		return info, errors.New("the Codex model cache location is unavailable")
	}
	info.Source = filepath.Join(h.Codex, "models_cache.json")
	f, err := os.OpenFile(info.Source, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return info, fmt.Errorf("cannot read Codex model reasoning metadata: %w", err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return info, err
	}
	const limit = 8 << 20
	if !st.Mode().IsRegular() || st.Size() > limit {
		return info, errors.New("the Codex model cache must be a regular file of at most 8 MiB")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return info, err
	}
	if len(b) > limit {
		return info, errors.New("the Codex model cache exceeds 8 MiB")
	}
	var cache struct {
		FetchedAt     string `json:"fetched_at"`
		ClientVersion string `json:"client_version"`
		Models        []struct {
			Slug    string            `json:"slug"`
			Default string            `json:"default_reasoning_level"`
			Choices []ReasoningChoice `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if err = json.Unmarshal(b, &cache); err != nil {
		return info, errors.New("cannot parse reasoning metadata in the Codex model cache")
	}
	info.FetchedAt, info.ClientVersion = cache.FetchedAt, cache.ClientVersion
	matches := 0
	for _, m := range cache.Models {
		if m.Slug != model {
			continue
		}
		matches++
		info.Default = m.Default
		seen := map[string]bool{}
		for _, c := range m.Choices {
			if !effortName.MatchString(c.Effort) || seen[c.Effort] || len(c.Description) > 2048 {
				return info, errors.New("invalid or ambiguous reasoning metadata in the Codex model cache")
			}
			seen[c.Effort] = true
			info.Choices = append(info.Choices, c)
		}
	}
	if matches != 1 || len(info.Choices) == 0 {
		return info, errors.New("this exact model has no unambiguous reasoning choices in the local Codex cache; use provider configuration or refresh the catalogue in Codex")
	}
	return info, nil
}

func ValidateCodexReasoning(h agent.Homes, model, effort string) error {
	if effort == "" {
		return nil
	}
	info, err := CodexReasoning(h, model)
	if err != nil {
		return err
	}
	for _, choice := range info.Choices {
		if choice.Effort == effort {
			return nil
		}
	}
	return errors.New("selected reasoning effort is no longer advertised for this model; review the launch again")
}
