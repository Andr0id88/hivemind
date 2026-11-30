package services

import (
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDigestSavesPrivateMarkdownWithoutOverwrite(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := NewAnalyticsService(&overview.Hub{Store: st, Paths: overview.Paths{Data: dir}})
	path := filepath.Join(dir, "digest.md")
	saved, err := s.SaveDigest("2026-01-01", false, "", path)
	if err != nil || saved != path {
		t.Fatalf("%s %v", saved, err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "No indexed session activity") {
		t.Fatalf("%s %v", b, err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("mode %v", info.Mode())
	}
	if _, err = s.SaveDigest("2026-01-01", false, "", path); err == nil {
		t.Fatal("overwrote existing digest")
	}
	for _, bad := range []string{"digest.md", filepath.Join(dir, "digest.txt")} {
		if _, err = s.SaveDigest("2026-01-01", false, "", bad); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if err = os.WriteFile(filepath.Join(dir, "tasks.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Digest("2026-01-01", false, ""); err == nil {
		t.Fatal("task read failure hidden")
	}
}
