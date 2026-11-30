package services

import (
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
)

// BrowserService opens an explicitly chosen web link in Firefox.
type BrowserService struct {
	start func(string, ...string) error
}

func (s *BrowserService) OpenURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(raw, "\r\n\x00") {
		return errors.New("Choose an http or https URL")
	}
	start := s.start
	if start == nil {
		start = func(name string, args ...string) error {
			cmd := exec.Command(name, args...)
			if err := cmd.Start(); err != nil {
				return err
			}
			go func() { _ = cmd.Wait() }()
			return nil
		}
	}
	if err := start("firefox", "--new-tab", raw); err != nil {
		return fmt.Errorf("Could not open Firefox: %w", err)
	}
	return nil
}
