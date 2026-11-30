package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/prefs"
)

func revisionTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Fixture Developer", "-c", "user.email=fixture@example.invalid", "-c", "core.hooksPath=/dev/null", "-C", dir}, args...)...)
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, b)
	}
	return strings.TrimSpace(string(b))
}
func revisionFixture(t *testing.T) (*DeveloperService, string, string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	main := sourceCheckout(t, root, "main")
	revisionTestGit(t, main, "init", "-b", "main")
	os.WriteFile(filepath.Join(main, "base.txt"), []byte("base\n"), 0644)
	os.WriteFile(filepath.Join(main, ".gitignore"), []byte("bin/\n"), 0644)
	revisionTestGit(t, main, "add", ".")
	revisionTestGit(t, main, "commit", "-m", "base")
	revisionTestGit(t, main, "branch", "saved")
	saved := filepath.Join(root, "saved checkout")
	revisionTestGit(t, main, "worktree", "add", saved, "saved")
	os.WriteFile(filepath.Join(main, "feature.txt"), []byte("selected feature\n"), 0644)
	revisionTestGit(t, main, "add", "feature.txt")
	revisionTestGit(t, main, "commit", "-m", "feature on main")
	revisionTestGit(t, main, "branch", "no-checkout")
	revisionTestGit(t, main, "tag", "reviewed-release")
	os.WriteFile(filepath.Join(main, "base.txt"), []byte("other dirty edit\n"), 0644)
	os.WriteFile(filepath.Join(saved, "base.txt"), []byte("saved dirty edit\n"), 0644)
	os.WriteFile(filepath.Join(saved, "untracked.txt"), []byte("keep draft\n"), 0644)
	bin := filepath.Join(root, "fake-bin")
	os.Mkdir(bin, 0755)
	script := "#!/bin/sh\nout=${3#BIN=}\nif test -e fail-build; then echo fixture-failure >&2; exit 7; fi\nif test -e wait-build; then echo waiting-for-cancel; sleep 30; fi\ncat base.txt > \"$out/hivemind-server\"\nif test -e feature.txt; then cat feature.txt >> \"$out/hivemind-server\"; fi\nprintf '%s\\n' \"$@\" > \"$out/arguments\"\nchmod 755 \"$out/hivemind-server\"\n"
	os.WriteFile(filepath.Join(bin, "make"), []byte(script), 0755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	s := newDeveloperService(prefs.Open(filepath.Join(root, "prefs.json")), nil, nil)
	s.sourcePaths = buildSourcePaths{builtFrom: saved, cwd: saved}
	t.Cleanup(func() { s.ServiceShutdown() })
	return s, main, saved
}
func revisionFinished(t *testing.T, s *DeveloperService) BuildStatus {
	t.Helper()
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("build did not finish")
	}
	return s.Status()
}
func TestRevisionBuildSelectsFeatureWithoutChangingDirtyWorktrees(t *testing.T) {
	s, main, saved := revisionFixture(t)
	beforeMain := revisionTestGit(t, main, "status", "--porcelain")
	beforeSaved := revisionTestGit(t, saved, "status", "--porcelain")
	trees := revisionTestGit(t, saved, "worktree", "list", "--porcelain")
	head := revisionTestGit(t, saved, "rev-parse", "HEAD")
	plan, err := s.PlanRevision(saved, "no-checkout")
	if err != nil {
		t.Fatal(err)
	}
	if !plan.RequiresChoice || len(plan.Exclusions) < 3 {
		t.Fatalf("excluded work not explained: %+v", plan)
	}
	if err := s.BuildRevision(saved, plan.Ref, plan.Commit, plan.SourceHead, false); err == nil {
		t.Fatal("excluded edits without acknowledgment")
	}
	if err := s.BuildRevision(saved, plan.Ref, plan.Commit, plan.SourceHead, true); err != nil {
		t.Fatal(err)
	}
	st := revisionFinished(t, s)
	if st.Phase != "ready" || !st.Isolated || st.IncludesChanges || st.Head != plan.Commit {
		t.Fatalf("%+v", st)
	}
	artifact, err := os.ReadFile(st.Binary)
	if err != nil {
		t.Fatal(err)
	}
	if string(artifact) != "base\nselected feature\n" {
		t.Fatalf("wrong build contents %q", artifact)
	}
	args, _ := os.ReadFile(filepath.Join(filepath.Dir(st.Binary), "arguments"))
	if !strings.Contains(string(args), "SOURCE_DIR="+saved) {
		t.Fatal("disposable checkout stamped as source")
	}
	if revisionTestGit(t, saved, "rev-parse", "HEAD") != head || revisionTestGit(t, main, "status", "--porcelain") != beforeMain || revisionTestGit(t, saved, "status", "--porcelain") != beforeSaved || revisionTestGit(t, saved, "worktree", "list", "--porcelain") != trees {
		t.Fatal("changed active worktree or registration")
	}
	if data, _ := os.ReadFile(filepath.Join(saved, "untracked.txt")); string(data) != "keep draft\n" {
		t.Fatal("dirty draft changed")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(st.Binary)), "checkout")); !os.IsNotExist(err) {
		t.Fatal("disposable checkout retained", err)
	}
	// The original path-based build deliberately still includes its working files.
	if err := s.Build(saved); err != nil {
		t.Fatal(err)
	}
	current := revisionFinished(t, s)
	data, _ := os.ReadFile(current.Binary)
	if string(data) != "saved dirty edit\n" || current.Isolated || !current.IncludesChanges || !current.Dirty {
		t.Fatalf("checkout build changed semantics: %+v %q", current, data)
	}
}
func TestRevisionPlanRejectsMovedRefsAndAcceptsTagsOrCommit(t *testing.T) {
	s, main, saved := revisionFixture(t)
	p, err := s.PlanRevision(saved, "no-checkout")
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"reviewed-release", p.Commit} {
		got, err := s.PlanRevision(saved, ref)
		if err != nil || got.Commit != p.Commit {
			t.Fatalf("%s %+v %v", ref, got, err)
		}
	}
	if _, err := s.PlanRevision(saved, "--help"); err == nil {
		t.Fatal("accepted option-like revision")
	}
	revisionTestGit(t, main, "branch", "-f", "no-checkout", "HEAD~1")
	if err := s.BuildRevision(saved, p.Ref, p.Commit, p.SourceHead, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("moved branch accepted: %v", err)
	}
	p, err = s.PlanRevision(saved, "main")
	if err != nil {
		t.Fatal(err)
	}
	revisionTestGit(t, saved, "add", "base.txt")
	revisionTestGit(t, saved, "commit", "-m", "source advanced")
	if err := s.BuildRevision(saved, p.Ref, p.Commit, p.SourceHead, true); err == nil || !strings.Contains(err.Error(), "changed since review") {
		t.Fatalf("moved source accepted: %v", err)
	}
	if s.done != nil {
		t.Fatal("stale selection started compiler")
	}
}
func TestRevisionBuildFailureKeepsPreviousArtifactAndSource(t *testing.T) {
	s, main, saved := revisionFixture(t)
	plan, _ := s.PlanRevision(saved, "main")
	if err := s.BuildRevision(saved, plan.Ref, plan.Commit, plan.SourceHead, true); err != nil {
		t.Fatal(err)
	}
	previous := revisionFinished(t, s).Binary
	os.WriteFile(filepath.Join(main, "fail-build"), []byte("fail"), 0644)
	revisionTestGit(t, main, "add", "fail-build")
	revisionTestGit(t, main, "commit", "-m", "failing build")
	plan, _ = s.PlanRevision(saved, "main")
	if err := s.BuildRevision(saved, plan.Ref, plan.Commit, plan.SourceHead, true); err != nil {
		t.Fatal(err)
	}
	st := revisionFinished(t, s)
	if st.Phase != "failed" || !strings.Contains(st.Log, "fixture-failure") {
		t.Fatalf("%+v", st)
	}
	if _, err := os.Stat(previous); err != nil {
		t.Fatal("previous artifact lost")
	}
	if _, err := os.Stat(filepath.Dir(filepath.Dir(st.Binary))); !os.IsNotExist(err) {
		t.Fatal("failed isolated root retained", err)
	}
	if data, _ := os.ReadFile(filepath.Join(saved, "base.txt")); string(data) != "saved dirty edit\n" {
		t.Fatal("source changed")
	}
}

func TestRevisionCancellationRemovesOnlyPrivateBuild(t *testing.T) {
	s, main, saved := revisionFixture(t)
	os.WriteFile(filepath.Join(main, "wait-build"), []byte("wait"), 0644)
	revisionTestGit(t, main, "add", "wait-build")
	revisionTestGit(t, main, "commit", "-m", "cancellable fixture")
	plan, err := s.PlanRevision(saved, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BuildRevision(saved, plan.Ref, plan.Commit, plan.SourceHead, true); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Status().Log, "waiting-for-cancel") {
		if time.Now().After(until) {
			t.Fatal("compiler did not reach cancellation fixture")
		}
		time.Sleep(time.Millisecond * 5)
	}
	s.Cancel()
	st := revisionFinished(t, s)
	if st.Phase != "cancelled" {
		t.Fatalf("%+v", st)
	}
	if _, err := os.Stat(filepath.Dir(filepath.Dir(st.Binary))); !os.IsNotExist(err) {
		t.Fatal("private build survived cancellation", err)
	}
	if data, _ := os.ReadFile(filepath.Join(saved, "base.txt")); string(data) != "saved dirty edit\n" {
		t.Fatal("cancel changed source")
	}
}

func TestSourceRevisionReadsNeverExecuteConfiguredFSMonitor(t *testing.T) {
	s, main, saved := revisionFixture(t)
	marker := filepath.Join(t.TempDir(), "fsmonitor-ran")
	hook := filepath.Join(t.TempDir(), "fsmonitor")
	os.WriteFile(hook, []byte("#!/bin/sh\nprintf ran > '"+marker+"'\nprintf '\\0'\n"), 0755)
	revisionTestGit(t, main, "config", "core.fsmonitor", hook)
	if source := s.Source(); source.Head == "" {
		t.Fatal(source)
	}
	if _, err := s.Revisions(saved); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("read-only source inspection executed configured fsmonitor")
	}
}
func TestBuildRefusesPathsThatCannotBeEncodedAsMakeMetadata(t *testing.T) {
	for _, name := range []string{"source $(touch marker)", "source `touch marker`", "source ' quote", "source \" quote", "source\nline", "source\\backslash"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir := sourceCheckout(t, root, name)
			s := newDeveloperService(prefs.Open(filepath.Join(root, "prefs.json")), nil, nil)
			t.Cleanup(func() { s.ServiceShutdown() })
			if err := s.Build(dir); err == nil {
				t.Fatal("unsafe source metadata reached Make")
			}
			if s.done != nil {
				t.Fatal("compiler started")
			}
			if _, err := os.Stat(filepath.Join(dir, "marker")); !os.IsNotExist(err) {
				t.Fatal("path executed command")
			}
		})
	}
}

func TestRevisionArtifactEmbedsSelectedFeatureAndStableSourceStamp(t *testing.T) {
	realMake, err := exec.LookPath("make")
	if err != nil {
		t.Fatal(err)
	}
	s, main, saved := revisionFixture(t)
	// This intentionally resembles an older selected Makefile without SOURCE_DIR.
	makefile := "server:\n\tCGO_ENABLED=0 go build -ldflags \"$(LDFLAGS)\" -o \"$(BIN)/hivemind-server\" .\nhive:\n\t@:\n"
	os.WriteFile(filepath.Join(main, "Makefile"), []byte(makefile), 0644)
	os.MkdirAll(filepath.Join(main, "internal", "version"), 0755)
	os.WriteFile(filepath.Join(main, "internal", "version", "version.go"), []byte("package version\nvar Version = \"dev\"\nvar SourceDir string\n"), 0644)
	program := "package main\nimport (\"fmt\"; _ \"embed\"; \"strings\"; \"github.com/Andr0id88/hivemind/internal/version\")\n//go:embed feature.txt\nvar feature string\nfunc main(){fmt.Print(version.SourceDir+\"|\"+strings.TrimSpace(feature))}\n"
	os.WriteFile(filepath.Join(main, "main.go"), []byte(program), 0644)
	revisionTestGit(t, main, "add", "Makefile", "main.go", "internal")
	revisionTestGit(t, main, "commit", "-m", "fixture compiler")
	fakeMake, _ := exec.LookPath("make")
	os.Remove(fakeMake)
	if err = os.Symlink(realMake, fakeMake); err != nil {
		t.Fatal(err)
	}
	plan, err := s.PlanRevision(saved, "main")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.BuildRevision(saved, plan.Ref, plan.Commit, plan.SourceHead, true); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("fixture compiler timed out")
	}
	st := s.Status()
	if st.Phase != "ready" {
		t.Fatalf("%+v", st)
	}
	output, err := exec.Command(st.Binary).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(output))
	}
	if string(output) != saved+"|selected feature" {
		t.Fatalf("wrong compiled identity: %q", output)
	}
}
