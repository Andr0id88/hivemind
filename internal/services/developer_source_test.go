package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/prefs"
)

func sourceCheckout(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "frontend"), 0755); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{"go.mod": "module github.com/Andr0id88/hivemind\n", "Makefile": "$(error must never be executed by source settings)\n", "frontend/package.json": "{}"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestDeveloperSourceSettingsNeverBuildAndPreserveExplicitChoice(t *testing.T) {
	root := t.TempDir()
	automatic := sourceCheckout(t, root, "automatic")
	selected := sourceCheckout(t, root, "selected ø checkout")
	prefsPath := filepath.Join(root, "prefs.json")
	p := prefs.Open(prefsPath)
	s := newDeveloperService(p, nil, nil)
	s.sourcePaths = buildSourcePaths{builtFrom: automatic, executable: filepath.Join(root, "installed", "hivemind"), cwd: root}
	got := s.Source()
	if got.Saved != "" || got.Resolved != automatic || got.Detected != automatic || got.Problem != "" {
		t.Fatalf("automatic source: %+v", got)
	}
	if _, err := os.Stat(prefsPath); !os.IsNotExist(err) {
		t.Fatal("Source wrote preferences", err)
	}
	if _, err := s.ValidateSource(selected); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(prefsPath); !os.IsNotExist(err) {
		t.Fatal("validation wrote preferences", err)
	}
	got, err := s.SaveSource(selected)
	if err != nil {
		t.Fatal(err)
	}
	if got.Resolved != selected || got.Saved != selected || got.Detected != automatic {
		t.Fatalf("explicit source: %+v", got)
	}
	if s.Status().Phase != "" || s.done != nil {
		t.Fatal("settings started a build")
	}
	if _, err := os.Stat(filepath.Join(selected, "bin")); !os.IsNotExist(err) {
		t.Fatal("settings created build output", err)
	}
	if _, err := s.SaveSource(root); err == nil {
		t.Fatal("accepted unrelated directory")
	}
	if s.Source().Saved != selected {
		t.Fatal("failed validation changed saved choice")
	}
	if err := os.Rename(selected, selected+" moved"); err != nil {
		t.Fatal(err)
	}
	got = s.Source()
	if got.Saved != selected || got.Resolved != "" || got.Detected != automatic || !strings.Contains(got.Problem, "Saved source") {
		t.Fatalf("silently fell back: %+v", got)
	}
	if st := s.Status(); st.Directory != "" || st.SourceError == "" {
		t.Fatalf("build status hid invalid source: %+v", st)
	}
	got, err = s.ResetSource()
	if err != nil {
		t.Fatal(err)
	}
	if got.Saved != "" || got.Resolved != automatic || got.Problem != "" {
		t.Fatalf("reset: %+v", got)
	}
	if prefs.Open(prefsPath).All()["developer.source"] != "" {
		t.Fatal("reset did not persist")
	}
}

func TestDeveloperSourceChangesRejectActiveBuildAndInvalidateOldArtifact(t *testing.T) {
	root := t.TempDir()
	dir := sourceCheckout(t, root, "checkout")
	s := newDeveloperService(prefs.Open(filepath.Join(root, "prefs.json")), nil, nil)
	for _, phase := range []string{"building", "restarting"} {
		s.state = BuildStatus{Phase: phase}
		if _, err := s.SaveSource(dir); err == nil {
			t.Fatalf("changed source during %s", phase)
		}
		if _, err := s.ResetSource(); err == nil {
			t.Fatalf("reset during %s", phase)
		}
	}
	s.state = BuildStatus{Phase: "ready", Binary: "old-artifact"}
	if _, err := s.SaveSource(dir); err != nil {
		t.Fatal(err)
	}
	if s.state.Phase != "" || s.state.Binary != "" {
		t.Fatal("old build remained eligible for restart")
	}
	if _, err := s.ValidateSource("relative/path"); err == nil {
		t.Fatal("accepted relative path")
	}
}

func TestDeveloperSourceResetCanReportMissingAutomaticCheckout(t *testing.T) {
	root := t.TempDir()
	dir := sourceCheckout(t, root, "chosen")
	s := newDeveloperService(prefs.Open(filepath.Join(root, "prefs.json")), nil, nil)
	s.sourcePaths = buildSourcePaths{}
	if _, err := s.SaveSource(dir); err != nil {
		t.Fatal(err)
	}
	got, err := s.ResetSource()
	if err != nil {
		t.Fatal(err)
	}
	if got.Saved != "" || got.Resolved != "" || got.Problem == "" {
		t.Fatalf("missing automatic source hidden: %+v", got)
	}
}
