package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/update"
	"github.com/Andr0id88/hivemind/internal/version"
)

type UpdateService struct {
	mu               sync.Mutex
	version          string
	updater          func() (*update.Updater, error)
	state            UpdateStatus
	path, executable string
	runningImage     os.FileInfo
	loaded           bool
	cancel           context.CancelFunc
	done             chan struct{}
	developer        *DeveloperService
	now              func() time.Time
	probe            func(string, string) error
	prepare          func() (func(), error)
	handoff          func(string)
	// automatic reports the updates.check setting; nil means on. Off, the
	// background check asks nothing; Check (the manual one) still works.
	automatic func() bool
}

type UpdateCheck struct {
	Version string `json:"version"`
	Latest  string `json:"latest"`
	URL     string `json:"url"`
	Newer   bool   `json:"newer"`
	Dev     bool   `json:"dev"`
}
type UpdateStatus struct {
	UpdateCheck
	Revision       string   `json:"revision"`
	Installed      string   `json:"installed"`
	PendingRestart bool     `json:"pendingRestart"`
	Phase          string   `json:"phase"`
	Received       int64    `json:"received"`
	Total          int64    `json:"total"`
	CheckedAt      int64    `json:"checkedAt"`
	Error          string   `json:"error"`
	CanRestart     bool     `json:"canRestart"`
	CanCancel      bool     `json:"canCancel"`
	RestartReason  string   `json:"restartReason"`
	Replaced       []string `json:"replaced"`
	Targets        []string `json:"targets"`
	Executable     string   `json:"executable"`
	Partial        bool     `json:"partial"`
	Recovery       string   `json:"recovery"`
}
type UpdateResult struct {
	To       string   `json:"to"`
	Current  bool     `json:"current"`
	Replaced []string `json:"replaced"`
}

func NewUpdateService() *UpdateService {
	return &UpdateService{version: version.Version, updater: update.Default}
}
func newUpdateService(data string, developer *DeveloperService) *UpdateService {
	s := NewUpdateService()
	s.path = filepath.Join(data, "update-state.json")
	s.developer = developer
	// /proc/self/exe identifies the running inode even if its pathname has
	// already been replaced. Stating two version strings are different cannot
	// establish which executable is currently installed.
	s.runningImage, _ = os.Stat("/proc/self/exe")
	s.executable, _ = os.Executable()
	if resolved, err := filepath.EvalSymlinks(s.executable); err == nil {
		s.executable = resolved
	}
	return s
}
func (s *UpdateService) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}
func (s *UpdateService) Version() string { return s.version }
func (s *UpdateService) initLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	s.state.Phase = "idle"
	if s.path != "" {
		data, err := os.ReadFile(s.path)
		if err == nil {
			if err = json.Unmarshal(data, &s.state); err != nil {
				s.state = UpdateStatus{Phase: "failed", Error: "Saved update status is unreadable; check for updates again."}
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			s.state.Error = "Could not read saved update status: " + err.Error()
		}
	}
	if s.state.Executable != "" && s.executable != "" && s.state.Executable != s.executable {
		s.state.Installed = ""
		s.state.PendingRestart = false
		s.state.Replaced = nil
		s.state.Targets = nil
		s.state.Phase = "idle"
	}
	// An external update/rebuild can replace this pathname without updating
	// the updater's receipt. Reconcile only when disk and process are the exact
	// same file. A still-running old process with a replaced file must retain
	// its pending handoff, regardless of version ordering. Leave unknown local
	// versions and interrupted/partial recovery records untouched.
	reconciled := false
	if s.state.Installed != "" && s.state.Installed != s.version && s.version != "" &&
		!s.state.Partial && s.state.Recovery == "" && !busyUpdate(s.state.Phase) && s.runningImage != nil {
		if installed, err := os.Stat(s.executable); err == nil && os.SameFile(s.runningImage, installed) {
			s.state.Installed = s.version
			if s.version == "dev" {
				// The local rebuild superseded the release transaction. Do not
				// advertise that release as installed or reuse its handoff.
				s.clearInstalledReleaseLocked()
				s.state.Phase = "idle"
				s.state.Error = ""
			}
			s.state.Replaced = nil
			reconciled = true
		}
	}
	// Only a process running the installed target confirms the handoff. A check
	// made by the old process never changes this identity or clears the marker.
	s.state.PendingRestart = s.state.Installed != "" && s.state.Installed != s.version
	if s.state.PendingRestart {
		if s.state.Phase == "restarting" {
			s.state.Phase = "failed"
			s.state.Error = "The installed version did not finish restarting. Retry Restart now or launch the executable manually."
		} else if !busyUpdate(s.state.Phase) && s.state.Error == "" {
			s.state.Phase = "ready"
		}
	} else if s.state.Installed == s.version && !s.state.Partial {
		s.state.Phase = "idle"
		s.state.Error = ""
	}
	if busyUpdate(s.state.Phase) {
		s.state.Phase = "failed"
		s.state.Error = "The previous update was interrupted. Check for updates and retry; inspect any reported installation recovery files."
	}
	s.state.CanCancel = false
	s.state.Version = s.version
	s.state.Dev = s.version == "dev" || s.version == ""
	s.state.Newer = !s.state.Dev && update.Newer(s.state.Latest, s.version)
	s.state.Executable = s.executable
	s.state.Revision = ""
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			if setting.Key == "vcs.revision" {
				s.state.Revision = setting.Value
			}
		}
	}
	if reconciled || s.state.Installed == s.version {
		if err := s.saveLocked(); err != nil && reconciled {
			s.state.Phase = "failed"
			s.state.Error = "Could not save reconciled update status: " + err.Error()
		}
	}
}

// clearInstalledReleaseLocked invalidates a receipt only after the executable's
// identity has been verified. Download/install recovery records are kept separate.
func (s *UpdateService) clearInstalledReleaseLocked() {
	s.state.Installed = ""
	s.state.PendingRestart = false
	s.state.Replaced = nil
	s.state.Received = 0
	s.state.Total = 0
}

func busyUpdate(phase string) bool {
	return phase == "checking" || phase == "downloading" || phase == "verifying" || phase == "installing" || phase == "restarting"
}
func (s *UpdateService) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(s.state)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".update-state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
func (s *UpdateService) statusLocked() UpdateStatus {
	s.initLocked()
	st := s.state
	st.CanRestart = DesktopRestart != nil || s.handoff != nil
	if !st.CanRestart {
		st.RestartReason = "Restart the server from its launcher to use the installed version."
	}
	if st.Partial {
		st.CanRestart = false
		st.RestartReason = "Restore the reported backup files or retry the installation before restarting."
		if !busyUpdate(st.Phase) {
			st.Phase = "failed"
		}
		if st.Recovery != "" && !strings.Contains(st.Error, st.Recovery) {
			st.Error = strings.TrimSpace(st.Error + " " + st.Recovery)
		}
	}
	st.Replaced = append([]string{}, st.Replaced...)
	st.Targets = append([]string{}, st.Targets...)
	return st
}
func (s *UpdateService) Status() UpdateStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}
func (s *UpdateService) Check() (UpdateStatus, error)           { return s.check(false) }
func (s *UpdateService) CheckBackground() (UpdateStatus, error) { return s.check(true) }
func (s *UpdateService) check(background bool) (UpdateStatus, error) {
	s.mu.Lock()
	s.initLocked()
	if background && (s.automatic != nil && !s.automatic() || s.state.Dev || s.state.CheckedAt > 0 && s.clock().UnixMilli()-s.state.CheckedAt < int64((24*time.Hour)/time.Millisecond)) {
		st := s.statusLocked()
		s.mu.Unlock()
		return st, nil
	}
	if busyUpdate(s.state.Phase) {
		st := s.statusLocked()
		s.mu.Unlock()
		return st, errors.New("an update operation is already in progress")
	}
	s.state.Phase = "checking"
	s.state.Error = ""
	s.state.CheckedAt = s.clock().UnixMilli()
	_ = s.saveLocked()
	s.mu.Unlock()
	u, err := s.updater()
	var latest, url string
	var targets []string
	if err == nil {
		u.StableOnly = true
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		rel, e := u.Latest(ctx)
		err = e
		latest, url = rel.Tag, rel.URL
		targets = installedTargets(u.Dir)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.state.Phase = "failed"
		s.state.Error = err.Error()
	} else {
		s.state.Latest = latest
		s.state.URL = url
		s.state.Targets = targets
		s.state.Newer = !s.state.Dev && update.Newer(latest, s.version)
		s.state.Phase = "idle"
		if s.state.PendingRestart {
			s.state.Phase = "ready"
		}
	}
	if saveErr := s.saveLocked(); saveErr != nil {
		err = errors.Join(err, fmt.Errorf("save update status: %w", saveErr))
		s.state.Error = err.Error()
	}
	return s.statusLocked(), err
}
func installedTargets(dir string) []string {
	var names []string
	for _, name := range update.Binaries {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && st.Mode().IsRegular() {
			names = append(names, name)
		}
	}
	return names
}
func (s *UpdateService) beginUpdate(replaceLocal bool) (context.Context, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.initLocked()
	if s.state.Dev && !replaceLocal {
		return nil, errors.New("use Install stable release to explicitly replace this local build")
	}
	if busyUpdate(s.state.Phase) {
		return nil, errors.New("an update operation is already in progress")
	}
	if err := acquireBinaryOperation(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	s.cancel = cancel
	s.state.Phase = "checking"
	s.state.Error = ""
	s.state.CanCancel = true
	s.state.Received = 0
	s.state.Total = 0
	if err := s.saveLocked(); err != nil {
		cancel()
		s.cancel = nil
		binaryOperation.Unlock()
		s.state.Phase = "failed"
		s.state.Error = "Cannot save update recovery status: " + err.Error()
		return nil, errors.New(s.state.Error)
	}
	s.done = make(chan struct{})
	return ctx, nil
}
func (s *UpdateService) StartUpdate() error {
	ctx, err := s.beginUpdate(false)
	if err != nil {
		return err
	}
	go func() { _, _ = s.runUpdate(ctx, false) }()
	return nil
}

// StartReleaseUpdate explicitly opts a local build into stable release replacement.
// Ordinary/background updates retain their local-build protection.
func (s *UpdateService) StartReleaseUpdate(confirmed bool) error {
	if !confirmed {
		return errors.New("confirm replacing this local build with the latest stable release")
	}
	ctx, err := s.beginUpdate(true)
	if err != nil {
		return err
	}
	go func() { _, _ = s.runUpdate(ctx, true) }()
	return nil
}
func (s *UpdateService) Update() (UpdateResult, error) {
	ctx, err := s.beginUpdate(false)
	if err != nil {
		return UpdateResult{}, err
	}
	return s.runUpdate(ctx, false)
}
func (s *UpdateService) runUpdate(ctx context.Context, replaceLocal bool) (UpdateResult, error) {
	defer close(s.done)
	defer binaryOperation.Unlock()
	u, err := s.updater()
	var result update.Result
	if err == nil {
		u.StableOnly = true
		u.Progress = func(p update.Progress) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.state.Phase = p.Phase
			s.state.Received = p.Received
			s.state.Total = p.Total
			s.state.CanCancel = p.Phase != "installing"
		}
		s.mu.Lock()
		s.state.Targets = installedTargets(u.Dir)
		s.mu.Unlock()
		current := s.version
		s.mu.Lock()
		if s.state.PendingRestart && !s.state.Partial {
			current = s.state.Installed
		}
		s.mu.Unlock()
		if current == "" {
			current = "dev"
		}
		result, err = u.Run(ctx, current, replaceLocal)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
	s.cancel = nil
	s.state.CanCancel = false
	if result.To != "" {
		s.state.Latest = result.To
		s.state.URL = result.URL
		s.state.Newer = !s.state.Dev && update.Newer(result.To, s.version)
	}
	s.state.CheckedAt = s.clock().UnixMilli()
	if err != nil {
		s.state.Phase = "failed"
		s.state.Error = err.Error()
		if len(result.Replaced) > 0 {
			s.state.Partial = true
			s.state.Replaced = result.Replaced
			s.state.Error = "Partial installation. " + s.state.Error
			s.state.Recovery = s.state.Error
		}
	}
	if err == nil {
		if len(result.Replaced) > 0 {
			s.state.Partial = false
			s.state.Recovery = ""
			s.state.Installed = result.To
			s.state.Replaced = result.Replaced
			s.state.PendingRestart = result.To != s.version
		}
		s.state.Phase = "idle"
		if s.state.PendingRestart {
			s.state.Phase = "ready"
		}
	}
	if saveErr := s.saveLocked(); saveErr != nil {
		err = errors.Join(err, fmt.Errorf("save installed-version recovery status: %w", saveErr))
		s.state.Phase = "failed"
		s.state.Error = err.Error()
	}
	return UpdateResult{To: result.To, Current: result.Current, Replaced: result.Replaced}, err
}

func (s *UpdateService) ServiceShutdown() error {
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
func (s *UpdateService) Cancel() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.state.CanCancel || s.cancel == nil {
		return errors.New("replacement has started or no cancellable update is running")
	}
	s.cancel()
	return nil
}

type installedVersionMismatch struct {
	output, actual, expected string
}

func (e *installedVersionMismatch) Error() string {
	return fmt.Sprintf("installed executable reports %q, expected %s", e.output, e.expected)
}

func probeInstalledVersion(path, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("installed executable cannot start: %w; launch %s manually after checking permissions and runtime libraries", err, path)
	}
	fields := strings.Fields(string(output))
	if len(fields) == 2 && fields[0] == "hivemind" && fields[1] != target {
		return &installedVersionMismatch{output: strings.TrimSpace(string(output)), actual: fields[1], expected: target}
	}
	if len(fields) != 2 || fields[1] != target {
		return fmt.Errorf("installed executable reports %q, expected %s; check for updates again", strings.TrimSpace(string(output)), target)
	}
	return nil
}
func (s *UpdateService) Restart() error {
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
	s.initLocked()
	if busyUpdate(s.state.Phase) {
		return errors.New("wait for the current update check or installation before restarting")
	}
	if DesktopRestart == nil && s.handoff == nil {
		return errors.New("restart the server from its launcher to use the installed version")
	}
	if !s.state.PendingRestart || s.state.Installed == "" {
		return errors.New("install a release before restarting")
	}
	if s.state.Partial {
		return errors.New("installation rollback was incomplete; restore the reported backups or retry the installation before restarting")
	}
	if len(s.state.Replaced) > 0 {
		found := false
		for _, name := range s.state.Replaced {
			if name == filepath.Base(s.executable) {
				found = true
			}
		}
		if !found {
			return errors.New("the running executable was not among the installed binaries; launch the installed Hivemind application manually")
		}
	}
	fail := func(err error) error {
		s.state.Phase = "failed"
		s.state.Error = err.Error()
		_ = s.saveLocked()
		return err
	}
	probe := s.probe
	if probe == nil {
		probe = probeInstalledVersion
	}
	if err := probe(s.executable, s.state.Installed); err != nil {
		var mismatch *installedVersionMismatch
		if s.state.Dev && s.state.Recovery == "" && errors.As(err, &mismatch) && mismatch.actual == "dev" {
			// A second local rebuild may have replaced the pathname while this
			// process still runs the older inode. The successful version probe
			// proves the saved release is gone even without an inode match.
			s.clearInstalledReleaseLocked()
			err = fmt.Errorf("%w; a local build replaced the installed release. Install the stable release again", err)
		}
		return fail(err)
	}
	prepare := s.prepare
	if prepare == nil && s.developer != nil {
		prepare = s.developer.prepareRestart
	}
	if prepare == nil {
		return fail(errors.New("workspace restart recovery is unavailable; restart from your launcher"))
	}
	resume, err := prepare()
	if err != nil {
		return fail(err)
	}
	s.state.Phase = "restarting"
	s.state.Error = ""
	if err := s.saveLocked(); err != nil {
		resume()
		return fail(fmt.Errorf("save restart recovery: %w", err))
	}
	handoff := s.handoff
	if handoff == nil {
		handoff = DesktopRestart
	}
	binary := s.executable
	handedOff = true
	time.AfterFunc(300*time.Millisecond, func() { handoff(binary) })
	return nil
}
