package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/version"
)

// DesktopRestart is supplied by the desktop entry point. The server can build,
// but does not restart itself and invalidate the browser's authentication key.
var DesktopRestart func(string)

type BuildStatus struct {
	SourceRevision
	Selection       string `json:"selection"`
	Isolated        bool   `json:"isolated"`
	IncludesChanges bool   `json:"includesChanges"`
	Directory       string `json:"directory"`
	Phase           string `json:"phase"`
	Log             string `json:"log"`
	Error           string `json:"error"`
	Binary          string `json:"binary"`
	CanRestart      bool   `json:"canRestart"`
	Executable      string `json:"executable"`
	StartedAt       int64  `json:"startedAt"`
	FinishedAt      int64  `json:"finishedAt"`
	LogTruncated    bool   `json:"logTruncated"`
	SourceError     string `json:"sourceError,omitempty"`
}

type DeveloperService struct {
	mu          sync.Mutex
	state       BuildStatus
	prefs       *prefs.Prefs
	terminals   *TerminalService
	runner      *hive.Runner
	cancel      context.CancelFunc
	done        chan struct{}
	sourcePaths buildSourcePaths
}

func newDeveloperService(p *prefs.Prefs, t *TerminalService, r *hive.Runner) *DeveloperService {
	s := &DeveloperService{prefs: p, terminals: t, runner: r}
	cwd, _ := os.Getwd()
	exe, _ := os.Executable()
	s.sourcePaths = buildSourcePaths{builtFrom: version.SourceDir, executable: exe, cwd: cwd}
	return s
}

func discoverBuildSource(saved, builtFrom, executable, cwd string) string {
	// An explicit choice is authoritative even when it has moved. Falling back
	// would build a different checkout without the user's knowledge.
	if saved != "" {
		if validateCheckout(saved) == nil {
			return filepath.Clean(saved)
		}
		return ""
	}
	for _, dir := range []string{builtFrom} {
		if validateCheckout(dir) == nil {
			return filepath.Clean(dir)
		}
	}
	for _, start := range []string{filepath.Dir(executable), cwd} {
		for dir := start; filepath.IsAbs(dir); dir = filepath.Dir(dir) {
			if validateCheckout(dir) == nil {
				return dir
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	return ""
}

func validateCheckout(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("choose an absolute path to the Hivemind source checkout")
	}
	b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || !strings.HasPrefix(string(b), "module github.com/Andr0id88/hivemind\n") {
		return errors.New("this is not a Hivemind source checkout (go.mod does not match)")
	}
	for _, name := range []string{"Makefile", "frontend/package.json"} {
		st, err := os.Stat(filepath.Join(dir, name))
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("checkout is missing %s", name)
		}
	}
	return nil
}

func (s *DeveloperService) Status() BuildStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.state
	state.CanRestart = DesktopRestart != nil
	state.Executable, _ = os.Executable()
	source := s.sourceLocked()
	state.SourceError = source.Problem
	if state.Phase == "" {
		state.Directory = source.Resolved
	}
	return state
}

// Build runs the checkout's reviewed Makefile, never a command supplied by the
// window. Each build gets a private output directory so a failure cannot replace
// either the installed executable or a previous working build.
func (s *DeveloperService) Build(dir string) error { return s.build(dir, nil) }

func (s *DeveloperService) build(dir string, plan *BuildRevisionPlan) error {
	dir = filepath.Clean(strings.TrimSpace(dir))
	// SourceDir goes through Make expansion, a shell argument, then Go's
	// linker flag parser. Refuse characters those layers cannot safely share.
	// Ordinary spaces are supported and covered by the branch-build tests.
	if strings.ContainsAny(dir, "$`\"'\\\n\r") {
		return errors.New("the source path contains characters that cannot be safely encoded in Make build metadata; choose a path without dollar signs, backticks, quotes, backslashes or line breaks (spaces are supported)")
	}
	if err := validateCheckout(dir); err != nil {
		return err
	}
	metadata := sourceRevision(dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Phase == "building" || s.state.Phase == "restarting" {
		return errors.New("a build or restart is already in progress")
	}
	if plan != nil && s.sourceLocked().Resolved != plan.Source {
		return errors.New("the saved source changed; review the current source before building")
	}
	if err := acquireBinaryOperation(); err != nil {
		return err
	}
	launched := false
	defer func() {
		if !launched {
			binaryOperation.Unlock()
		}
	}()
	privateRoot, checkout := "", dir
	outputParent := filepath.Join(dir, "bin")
	if plan != nil {
		var err error
		privateRoot, err = os.MkdirTemp("", "hivemind-branch-build-")
		if err != nil {
			return err
		}
		checkout = filepath.Join(privateRoot, "checkout")
		outputParent = privateRoot
	}
	if err := os.MkdirAll(outputParent, 0755); err != nil {
		if privateRoot != "" {
			os.RemoveAll(privateRoot)
		}
		return err
	}
	out, err := os.MkdirTemp(outputParent, "rebuild-")
	if err != nil {
		if privateRoot != "" {
			os.RemoveAll(privateRoot)
		}
		return err
	}

	target, binary := "desktop", "hivemind"
	if DesktopRestart == nil {
		target, binary = "server", "hivemind-server"
	}
	started := time.Now()
	args := []string{target, "hive", "BIN=" + out, "--trace", "BUILD_FLAGS=-v"}
	if plan != nil {
		// Older selected commits do not yet know SOURCE_DIR. Keep the source
		// discovery stamp valid even after deleting their private checkout.
		args = append(args, "SOURCE_DIR="+dir, "LDFLAGS=-s -w -X github.com/Andr0id88/hivemind/internal/version.Version=dev -X 'github.com/Andr0id88/hivemind/internal/version.SourceDir="+dir+"'")
	}
	s.state = BuildStatus{Directory: dir, Phase: "building", Binary: filepath.Join(out, binary), StartedAt: started.UnixMilli(), SourceRevision: metadata, IncludesChanges: true}
	if plan != nil {
		s.state.Head = plan.Commit
		s.state.Branch = plan.Ref
		s.state.Selection = plan.Ref
		s.state.Isolated = true
		s.state.IncludesChanges = false
	}
	s.appendLogLocked(fmt.Sprintf("[%s] Starting Hivemind rebuild\nSource: %s\nOutput: %s\n\n$ make %s\n\n", started.Format("15:04:05"), dir, s.state.Binary, strings.Join(args, " ")))
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	s.cancel, s.done = cancel, make(chan struct{})
	done := s.done
	launched = true
	go func() {
		defer binaryOperation.Unlock()
		defer close(done)
		defer cancel()
		cmd := exec.CommandContext(ctx, "make", args...)
		cmd.Dir = checkout
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
		cmd.WaitDelay = 3 * time.Second
		cmd.Stdout, cmd.Stderr = buildLog{s}, buildLog{s}
		var err error
		if plan != nil {
			defer os.RemoveAll(checkout)
			s.mu.Lock()
			s.appendLogLocked("Preparing isolated checkout at " + plan.Commit + ". Uncommitted changes are excluded.\n")
			s.mu.Unlock()
			err = prepareRevision(ctx, dir, checkout, plan.Commit)
		}
		if err == nil {
			err = cmd.Run()
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel = nil
		s.state.FinishedAt = time.Now().UnixMilli()
		if err != nil {
			s.state.Phase, s.state.Error = "failed", err.Error()
			if ctx.Err() != nil {
				s.state.Error = ctx.Err().Error()
			}
			if errors.Is(ctx.Err(), context.Canceled) {
				s.state.Phase, s.state.Error = "cancelled", ""
				s.appendLogLocked("\nBuild cancelled. The running version is unchanged.\n")
			} else {
				s.appendLogLocked(fmt.Sprintf("\nBuild failed: %s\nThe running version is unchanged.\n", s.state.Error))
			}
			os.RemoveAll(out) // only the private directory created above
			if privateRoot != "" {
				os.RemoveAll(privateRoot)
			}
		} else {
			s.state.Phase = "ready"
			s.appendLogLocked(fmt.Sprintf("\nBuild completed in %s.\nBuilt executable: %s\n", time.Since(started).Round(time.Millisecond), s.state.Binary))
		}
	}()
	return nil
}

type buildLog struct{ s *DeveloperService }

func (w buildLog) Write(b []byte) (int, error) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	w.s.appendLogLocked(string(b))
	return len(b), nil
}

func (s *DeveloperService) appendLogLocked(text string) {
	s.state.Log += text
	const limit = 512 << 10
	if len(s.state.Log) > limit {
		s.state.Log = s.state.Log[len(s.state.Log)-limit:]
		s.state.LogTruncated = true
	}
}

func (s *DeveloperService) Cancel() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *DeveloperService) Restart() error {
	if err := acquireBinaryOperation(); err != nil {
		return err
	}
	handedOff := false
	defer func() {
		if !handedOff {
			binaryOperation.Unlock()
		}
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	if DesktopRestart == nil {
		return errors.New("automatic restart is available in the desktop app; restart the server from its launcher")
	}
	if s.state.Phase != "ready" {
		return errors.New("complete a successful build first")
	}
	if st, err := os.Stat(s.state.Binary); err != nil || st.Mode()&0111 == 0 {
		return errors.New("the built executable is missing or not executable; rebuild first")
	}
	resume, err := s.prepareRestart()
	if err != nil {
		return err
	}
	current, err := os.Executable()
	if err == nil {
		current, err = filepath.EvalSymlinks(current)
	}
	if err == nil {
		err = replaceBuiltExecutable(s.state.Binary, current)
	}
	if err != nil {
		resume()
		return fmt.Errorf("could not update the running executable: %w; built version remains at %s", err, s.state.Binary)
	}
	s.state.Phase = "restarting"
	handedOff = true
	s.appendLogLocked("\nInstalled the built executable. Reopening Hivemind…\n")
	binary := current
	// Let the RPC finish before Wails closes its window.
	time.AfterFunc(300*time.Millisecond, func() { DesktopRestart(binary) })
	return nil
}

// prepareRestart is shared by source rebuild and installed-release restart.
// It detaches managed terminal ownership for the next process, with rollback
// if preparation fails. It never stops the tmux agent processes.
func (s *DeveloperService) prepareRestart() (func(), error) {
	if s.runner == nil || s.terminals == nil {
		return nil, errors.New("workspace restart recovery is unavailable; restart from your launcher")
	}
	resume, err := s.runner.PrepareRestart()
	if err != nil {
		return nil, err
	}
	s.terminals.wsTab.mu.Lock()
	resumeTerminals, err := s.terminals.mgr.PrepareRestart(s.terminals.wsTab.id)
	s.terminals.wsTab.mu.Unlock()
	if err != nil {
		resume()
		return nil, err
	}
	return func() { resumeTerminals(); resume() }, nil
}

// Stage on the executable's own filesystem, retain a copy of the previous
// working version in the build directory, then atomically replace it. Normal
// desktop launchers keep opening the updated version after the next login.
func replaceBuiltExecutable(built, current string) error {
	copyTo := func(src string, dst *os.File) error {
		in, err := os.Open(src)
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = io.Copy(dst, in)
		if err != nil {
			return err
		}
		if err = dst.Chmod(0755); err != nil {
			return err
		}
		return dst.Sync()
	}
	previous, err := os.CreateTemp(filepath.Dir(built), "previous-hivemind-")
	if err != nil {
		return err
	}
	err = copyTo(current, previous)
	closeErr := previous.Close()
	if err != nil || closeErr != nil {
		os.Remove(previous.Name())
		return errors.Join(err, closeErr)
	}
	staged, err := os.CreateTemp(filepath.Dir(current), ".hivemind-rebuild-")
	if err != nil {
		return err
	}
	defer os.Remove(staged.Name())
	err = copyTo(built, staged)
	closeErr = staged.Close()
	if err != nil || closeErr != nil {
		return errors.Join(err, closeErr)
	}
	return os.Rename(staged.Name(), current)
}

func (s *DeveloperService) ServiceShutdown() error {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
	return nil
}
