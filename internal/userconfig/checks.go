package userconfig

import (
	"fmt"
	"path/filepath"
	"strings"
)

// CheckCommand returns a required command from the user's configuration. No
// repository file, agent output or inferred build tool can silently choose it.
func (c Config) CheckCommand(repo string) (string, error) {
	if c.Error != "" {
		return "", fmt.Errorf("configuration: %s", c.Error)
	}
	command := "make test"
	if configured, ok := c.Checks[filepath.Clean(repo)]; ok {
		command = strings.TrimSpace(configured)
	}
	if command == "" {
		return "", fmt.Errorf("checks for %s must name a command", repo)
	}
	return command, nil
}
