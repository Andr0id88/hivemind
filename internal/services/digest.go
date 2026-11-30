package services

import (
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/analytics"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *AnalyticsService) Digest(day string, week bool, project string) (string, error) {
	period, err := analytics.DigestPeriod(day, week, time.Now())
	if err != nil {
		return "", err
	}
	ts, err := tasks.Open(s.hub.Paths.Data).List()
	if err != nil {
		return "", fmt.Errorf("read task records: %w", err)
	}
	report, err := analytics.BuildDigest(s.hub.Store, ts, period, project)
	if err != nil {
		return "", err
	}
	return analytics.DigestMarkdown(report), nil
}

// SaveDigest creates a private local Markdown file. It never overwrites an
// existing file, follows a shell command, or creates parent directories.
func (s *AnalyticsService) SaveDigest(day string, week bool, project, path string) (string, error) {
	path = strings.TrimSpace(path)
	if !filepath.IsAbs(path) || strings.ToLower(filepath.Ext(path)) != ".md" {
		return "", errors.New("choose an absolute local path ending in .md")
	}
	markdown, err := s.Digest(day, week, project)
	if err != nil {
		return "", err
	}
	path = filepath.Clean(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", fmt.Errorf("save digest: %w", err)
	}
	_, err = f.WriteString(markdown)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
