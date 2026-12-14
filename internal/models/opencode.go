package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// Model is a model opencode can be given: ID is "provider/model", Name how
// opencode.json titles it (the ID when it gives no name).
type Model struct {
	ID          string `json:"-"`
	Name        string `json:"label"`
	Provider    string `json:"provider,omitempty"`
	Description string `json:"description,omitempty"`
	Context     int    `json:"context,omitempty"`
	Output      int    `json:"output,omitempty"`
}

type opencodeConfig struct {
	Enabled  []string
	Disabled []string
	Model    string
	Provider map[string]opencodeProvider
}

type opencodeProvider struct {
	Name    string
	BaseURL string
	Models  map[string]struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Reasoning   bool   `json:"reasoning"`
		Tools       bool   `json:"tool_call"`
		Modalities  struct {
			Input []string `json:"input"`
		} `json:"modalities"`
		Limit struct {
			Context int `json:"context"`
			Output  int `json:"output"`
		} `json:"limit"`
	}
}

// Match the exact keys used by the runner when pinning provider settings.
// Decoding into a struct would treat baseUrl as baseURL and merge repeated
// options objects, potentially classifying a remote endpoint as local.
func opencodeFields(data []byte, fields map[string]any) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	if obj == nil {
		return errors.New("expected a JSON object")
	}
	for key, dst := range fields {
		raw, ok := obj[key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
	}
	return nil
}

func (c *opencodeConfig) UnmarshalJSON(data []byte) error {
	return opencodeFields(data, map[string]any{
		"enabled_providers":  &c.Enabled,
		"disabled_providers": &c.Disabled,
		"model":              &c.Model,
		"provider":           &c.Provider,
	})
}

func (p *opencodeProvider) UnmarshalJSON(data []byte) error {
	var options map[string]json.RawMessage
	if err := opencodeFields(data, map[string]any{
		"name":    &p.Name,
		"models":  &p.Models,
		"options": &options,
	}); err != nil {
		return err
	}
	if raw, ok := options["baseURL"]; ok {
		return json.Unmarshal(raw, &p.BaseURL)
	}
	return nil
}

func (c opencodeConfig) enabled(p string) bool {
	return !slices.Contains(c.Disabled, p) && (c.Enabled == nil || slices.Contains(c.Enabled, p))
}

func opencodeConfigPath(h agent.Homes) string {
	return filepath.Join(h.OpencodeConfig, "opencode.json")
}

func readOpencodeConfig(h agent.Homes) (opencodeConfig, error) {
	var c opencodeConfig
	if h.OpencodeConfig == "" {
		return c, nil
	}
	p := opencodeConfigPath(h)
	b, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return opencodeConfig{}, fmt.Errorf("%s: %w", p, err)
	}
	return c, nil
}

// opencodeDefault is the "model" opencode.json sets, empty when the file is
// absent, unreadable or sets none.
func opencodeDefault(h agent.Homes) Current {
	c, err := readOpencodeConfig(h)
	if err != nil || c.Model == "" {
		return Current{}
	}
	return Current{c.Model, opencodeConfigPath(h)}
}

// OpencodeCatalog is the models opencode.json declares under provider.<p>.models,
// as "p/m", sorted, the default first. An absent file is an empty catalog;
// one that is not valid JSON is an error naming it. Only opencode.json is
// read: opencode.jsonc is not.
func OpencodeCatalog(h agent.Homes) ([]Model, error) {
	c, err := readOpencodeConfig(h)
	if err != nil {
		return nil, err
	}
	var out []Model
	for p, prov := range c.Provider {
		if !c.enabled(p) {
			continue
		}
		for m, def := range prov.Models {
			id := p + "/" + m
			name := def.Name
			if name == "" {
				name = id
			}
			desc := strings.TrimSpace(def.Description)
			if desc == "" {
				var capabilities []string
				if def.Reasoning {
					capabilities = append(capabilities, "Reasoning")
				}
				if def.Tools {
					capabilities = append(capabilities, "Tools")
				}
				if slices.Contains(def.Modalities.Input, "image") {
					capabilities = append(capabilities, "Image input")
				}
				desc = strings.Join(capabilities, " · ")
			}
			out = append(out, Model{ID: id, Name: name, Provider: prov.Name, Description: desc, Context: def.Limit.Context, Output: def.Limit.Output})
		}
	}
	slices.SortFunc(out, func(a, b Model) int { return strings.Compare(a.ID, b.ID) })
	if i := slices.IndexFunc(out, func(m Model) bool { return m.ID == c.Model }); i > 0 {
		def := out[i]
		out = slices.Insert(slices.Delete(out, i, i+1), 0, def)
	}
	return out, nil
}

// LocalOpencodeModels lists explicit loopback endpoints, not a guarantee
// about where a proxy processes requests or how much it charges.
func LocalOpencodeModels(data []byte) ([]string, error) {
	var c opencodeConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("opencode.json: %w", err)
	}
	var ids []string
	for p, prov := range c.Provider {
		if !c.enabled(p) || p == "" || strings.Contains(p, "/") {
			continue
		}
		u, err := url.Parse(prov.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			continue
		}
		host := u.Hostname()
		if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
			continue
		}
		for name := range prov.Models {
			if name != "" {
				ids = append(ids, p+"/"+name)
			}
		}
	}
	slices.Sort(ids)
	if i := slices.Index(ids, c.Model); i > 0 {
		ids = slices.Insert(slices.Delete(ids, i, i+1), 0, c.Model)
	}
	return ids, nil
}
