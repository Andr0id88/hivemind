package services

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type buildSourcePaths struct{ builtFrom, executable, cwd string }

// DevelopmentSource keeps the saved choice separate from automatic discovery.
// Merely inspecting or validating it cannot write preferences or start a build.
type DevelopmentSource struct {
	SourceRevision
	Saved      string `json:"saved"`
	Detected   string `json:"detected"`
	Resolved   string `json:"resolved"`
	Executable string `json:"executable"`
	Problem    string `json:"problem"`
}

func (s *DeveloperService) sourceLocked() DevelopmentSource {
	result := DevelopmentSource{Executable: s.sourcePaths.executable}
	if s.prefs != nil {
		result.Saved = s.prefs.All()["developer.source"]
	}
	p := s.sourcePaths
	result.Detected = discoverBuildSource("", p.builtFrom, p.executable, p.cwd)
	if result.Saved != "" {
		if err := validateCheckout(result.Saved); err != nil {
			result.Problem = fmt.Sprintf("Saved source %q is unavailable or invalid: %v. Choose a valid checkout in Development settings or explicitly use automatic source.", result.Saved, err)
			return result
		}
		result.Resolved = filepath.Clean(result.Saved)
	} else {
		result.Resolved = result.Detected
		if result.Resolved == "" {
			result.Problem = "No Hivemind source checkout was found. Choose a source folder in Development settings."
		}
	}
	return result
}

func (s *DeveloperService) Source() DevelopmentSource {
	s.mu.Lock()
	result := s.sourceLocked()
	s.mu.Unlock()
	result.SourceRevision = sourceRevision(result.Resolved)
	return result
}

// ValidateSource reads checkout markers only; it does not execute its Makefile.
func (s *DeveloperService) ValidateSource(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if err := validateCheckout(dir); err != nil {
		return "", err
	}
	return filepath.Clean(dir), nil
}

// SaveSource deliberately does not build. An existing build's artifact is no
// longer eligible for restart after changing its source selection.
func (s *DeveloperService) SaveSource(dir string) (DevelopmentSource, error) {
	clean, err := s.ValidateSource(dir)
	if err != nil {
		return DevelopmentSource{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.canChangeSourceLocked(); err != nil {
		return DevelopmentSource{}, err
	}
	if err := s.prefs.Set("developer.source", clean); err != nil {
		return DevelopmentSource{}, err
	}
	s.state = BuildStatus{}
	return s.sourceLocked(), nil
}

func (s *DeveloperService) ResetSource() (DevelopmentSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.canChangeSourceLocked(); err != nil {
		return DevelopmentSource{}, err
	}
	if err := s.prefs.Delete("developer.source"); err != nil {
		return DevelopmentSource{}, err
	}
	s.state = BuildStatus{}
	return s.sourceLocked(), nil
}

func (s *DeveloperService) canChangeSourceLocked() error {
	if s.state.Phase == "building" || s.state.Phase == "restarting" {
		return errors.New("wait for the current build or restart to finish before changing its source")
	}
	if s.prefs == nil {
		return errors.New("source preferences are unavailable")
	}
	return nil
}
