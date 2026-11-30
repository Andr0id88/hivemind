package services

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/instructions"
	"github.com/Andr0id88/hivemind/internal/overview"
)

// ConfigService is the Config view: which instructions, MCP servers and
// skills each agent has, and the narrow, previewed writes that fill gaps.
type ConfigService struct{ hub *overview.Hub }

func NewConfigService(hub *overview.Hub) *ConfigService { return &ConfigService{hub: hub} }

// Instructions is the matrix for "global" or a project directory.
func (s *ConfigService) Instructions(scope string) (instructions.Matrix, error) {
	h := agent.ConfigHomes()
	if scope == "global" {
		return instructions.Global(h), nil
	}
	if st, err := os.Stat(scope); err != nil || !st.IsDir() || !filepath.IsAbs(scope) {
		return instructions.Matrix{}, errors.New("not a project directory")
	}
	return instructions.Project(scope), nil
}

// inScope checks a path the window sent against the scopes it can show.
func inScope(path string) bool {
	h := agent.ConfigHomes()
	return instructions.InScope(path, instructions.GlobalDirs(h))
}

func readKnown(path string) (string, error) {
	if !inScope(path) {
		return "", errors.New("not an instructions file")
	}
	b, err := os.ReadFile(path)
	return string(b), err
}

// DiffFiles compares two instructions files.
func (s *ConfigService) DiffFiles(a, b string) (instructions.DiffResult, error) {
	ta, err := readKnown(a)
	if err != nil {
		return instructions.DiffResult{}, err
	}
	tb, err := readKnown(b)
	if err != nil {
		return instructions.DiffResult{}, err
	}
	return instructions.Diff(ta, tb), nil
}

// PreviewCreate is the exact text a create would write.
func (s *ConfigService) PreviewCreate(src, dst string) (string, error) {
	if !inScope(src) || !inScope(dst) {
		return "", errors.New("not an instructions file")
	}
	return instructions.Preview(src, dst)
}

// Create writes dst from src: a new file only, with the previewed text.
func (s *ConfigService) Create(src, dst, preview string) error {
	if !inScope(src) || !inScope(dst) {
		return errors.New("not an instructions file")
	}
	return instructions.CreateFrom(src, dst, preview)
}
