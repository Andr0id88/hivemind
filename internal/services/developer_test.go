package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/prefs"
)

func TestDeveloperBuildIsStagedAndReportsFailure(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module github.com/Andr0id88/hivemind\n", "Makefile": "all:\n", "frontend/package.json": "{}"} {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0755)
		os.WriteFile(path, []byte(body), 0644)
	}
	bin := t.TempDir()
	// The command's output directory is real; no compiler or agent is invoked.
	script := "#!/bin/sh\nsleep 0.1\nout=${3#BIN=}\nprintf 'argument: %s\\n' \"$@\"\nprintf 'build log\\n'\nprintf '#!/bin/sh\\n' > \"$out/hivemind-server\"\nchmod 755 \"$out/hivemind-server\"\n"
	if err := os.WriteFile(filepath.Join(bin, "make"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	s := newDeveloperService(prefs.Open(filepath.Join(t.TempDir(), "prefs.json")), nil, nil)
	t.Cleanup(func() { s.ServiceShutdown() })
	if err := s.Build(t.TempDir()); err == nil {
		t.Fatal("accepted another project")
	}
	if err := s.Build(dir); err != nil {
		t.Fatal(err)
	}
	if err := s.Build(dir); err == nil {
		t.Fatal("accepted concurrent build")
	}
	wait := func() BuildStatus {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			st := s.Status()
			if st.Phase != "building" {
				return st
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("build did not finish")
		return BuildStatus{}
	}
	st := wait()
	if s.Source().Saved != "" {
		t.Fatal("building implicitly pinned an automatic source")
	}
	if st.Executable == "" || st.Executable == st.Binary {
		t.Fatal("status must distinguish the running executable from the staged build")
	}
	if st.Phase != "ready" || !strings.Contains(st.Log, "build log") || !strings.HasPrefix(st.Binary, filepath.Join(dir, "bin", "rebuild-")) {
		t.Fatalf("unexpected result: %+v", st)
	}
	previous := st.Binary
	for _, want := range []string{"Starting Hivemind rebuild", "Source: " + dir, "argument: --trace", "argument: BUILD_FLAGS=-v", "Build completed", "Built executable:"} {
		if !strings.Contains(st.Log, want) {
			t.Errorf("missing progress output %q", want)
		}
	}
	if st.StartedAt == 0 || st.FinishedAt < st.StartedAt {
		t.Fatalf("invalid build timing: %+v", st)
	}
	if err := os.WriteFile(filepath.Join(bin, "make"), []byte("#!/bin/sh\necho failed >&2\nexit 9\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := s.Build(dir); err != nil {
		t.Fatal(err)
	}
	st = wait()
	if st.Phase != "failed" || st.Error == "" || !strings.Contains(st.Log, "failed") {
		t.Fatalf("failure lost: %+v", st)
	}
	if _, err := os.Stat(previous); err != nil {
		t.Fatal("previous build lost", err)
	}
	if _, err := os.Stat(filepath.Dir(st.Binary)); !os.IsNotExist(err) {
		t.Fatal("failed staging directory retained", err)
	}
	if !strings.Contains(st.Log, "Build failed:") {
		t.Fatal("missing failure summary")
	}

	if err := os.WriteFile(filepath.Join(bin, "make"), []byte("#!/bin/sh\necho waiting-for-cancel\nsleep 30\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := s.Build(dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Status().Log, "waiting-for-cancel") {
		if time.Now().After(deadline) {
			t.Fatal("build did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.Cancel()
	st = wait()
	if st.Phase != "cancelled" || st.Error != "" || !strings.Contains(st.Log, "Build cancelled.") || st.FinishedAt < st.StartedAt {
		t.Fatalf("cancellation should be distinct from failure: %+v", st)
	}
}

func TestDeveloperLogRetainsTailAndReportsTruncation(t *testing.T) {
	s := &DeveloperService{}
	_, err := (buildLog{s}).Write([]byte(strings.Repeat("x", 600<<10) + "\nlast output\n"))
	if err != nil {
		t.Fatal(err)
	}
	st := s.Status()
	if !st.LogTruncated || len(st.Log) != 512<<10 || !strings.HasSuffix(st.Log, "last output\n") {
		t.Fatal("large output must keep its tail and report truncation")
	}
}

func TestDiscoverBuildSourceForInstalledDesktop(t *testing.T) {
	root := t.TempDir()
	checkout := func(name string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Join(dir, "frontend"), 0755); err != nil {
			t.Fatal(err)
		}
		for file, body := range map[string]string{"go.mod": "module github.com/Andr0id88/hivemind\n", "Makefile": "", "frontend/package.json": "{}"} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	saved, source, other := checkout("chosen"), checkout("original checkout"), checkout("other")
	installed := filepath.Join(root, "home", ".local", "bin", "hivemind")
	for _, tc := range []struct{ name, saved, source, executable, cwd, want string }{
		{"desktop launcher", "", source, installed, root, source},
		{"explicit choice wins", saved, source, installed, other, saved},
		{"stale explicit choice blocks fallback", filepath.Join(root, "removed"), source, installed, other, ""},
		{"source beats unrelated working checkout", "", source, installed, other, source},
		{"binary in checkout", "", "", filepath.Join(source, "bin", "hivemind"), root, source},
		{"working checkout fallback", "", "", installed, filepath.Join(other, "frontend"), other},
		{"missing source is not an executable", "", filepath.Join(root, "removed"), installed, root, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := discoverBuildSource(tc.saved, tc.source, tc.executable, tc.cwd); got != tc.want {
				t.Fatalf("source = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRebuildUpdatesLauncherAndRetainsPreviousVersion(t *testing.T) {
	dir := t.TempDir()
	current, built := filepath.Join(dir, "hivemind"), filepath.Join(dir, "new-hivemind")
	os.WriteFile(current, []byte("old working version"), 0755)
	os.WriteFile(built, []byte("new version"), 0755)
	if err := replaceBuiltExecutable(built, current); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(current)
	if string(b) != "new version" {
		t.Fatalf("launcher unchanged: %s", b)
	}
	backups, _ := filepath.Glob(filepath.Join(dir, "previous-hivemind-*"))
	if len(backups) != 1 {
		t.Fatalf("missing backup: %v", backups)
	}
	b, _ = os.ReadFile(backups[0])
	if string(b) != "old working version" {
		t.Fatal("backup lost previous version")
	}
	if err := replaceBuiltExecutable(filepath.Join(dir, "missing"), current); err == nil {
		t.Fatal("accepted missing build")
	}
	b, _ = os.ReadFile(current)
	if string(b) != "new version" {
		t.Fatal("failed copy damaged executable")
	}
}
