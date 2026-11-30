package services

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/update"
)

type updateFixture struct {
	service *UpdateService
	hits    atomic.Int32
	offline atomic.Bool
	block   atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func releaseFixture(t *testing.T) *updateFixture {
	t.Helper()
	f := &updateFixture{entered: make(chan struct{}, 1), release: make(chan struct{})}
	dir := t.TempDir()
	for _, name := range []string{"hive", "hivemind"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("old "+name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"hive", "hivemind"} {
		body := "new " + name
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0755, Size: int64(len(body))})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	payload := buf.Bytes()
	sum := sha256.Sum256(payload)
	asset := update.AssetName("v1.1.0", runtime.GOOS, runtime.GOARCH)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.offline.Load() {
			http.Error(w, "fixture unavailable", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/repos/o/r/releases":
			f.hits.Add(1)
			json.NewEncoder(w).Encode([]any{map[string]any{"tag_name": "v1.1.0", "html_url": "https://example.invalid/release", "assets": []any{map[string]any{"id": 1, "name": asset}, map[string]any{"id": 2, "name": "checksums.txt"}}}, map[string]any{"tag_name": "v99.0.0-rc.1", "prerelease": true}})
		case "/repos/o/r/releases/assets/1":
			if f.block.Load() {
				select {
				case f.entered <- struct{}{}:
				default:
				}
				select {
				case <-f.release:
				case <-r.Context().Done():
					return
				}
			}
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			w.Write(payload)
		case "/repos/o/r/releases/assets/2":
			fmt.Fprintf(w, "%x  %s\n", sum, asset)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	s := &UpdateService{version: "v1.0.0", path: filepath.Join(t.TempDir(), "update.json"), executable: filepath.Join(dir, "hivemind"), updater: func() (*update.Updater, error) {
		return &update.Updater{API: srv.URL, Repo: "o/r", Client: srv.Client(), Dir: dir}, nil
	}}
	f.service = s
	return f
}
func waitUpdate(t *testing.T, s *UpdateService) UpdateStatus {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		st := s.Status()
		if !busyUpdate(st.Phase) {
			return st
		}
		time.Sleep(time.Millisecond * 5)
	}
	t.Fatal("update stayed busy")
	return UpdateStatus{}
}

func TestLocalBuildCanExplicitlyInstallStableRelease(t *testing.T) {
	for _, version := range []string{"dev", ""} {
		t.Run("version="+version, func(t *testing.T) {
			f := releaseFixture(t)
			s := f.service
			s.version = version
			if err := s.StartUpdate(); err == nil {
				t.Fatal("ordinary update replaced local build")
			}
			if err := s.StartReleaseUpdate(false); err == nil {
				t.Fatal("replacement accepted without explicit consent")
			}
			if f.hits.Load() != 0 {
				t.Fatal("unconfirmed replacement contacted release server")
			}
			if err := s.StartReleaseUpdate(true); err != nil {
				t.Fatal(err)
			}
			st := waitUpdate(t, s)
			if st.Phase != "ready" || !st.PendingRestart || st.Installed != "v1.1.0" || !st.Dev || st.Version != version || st.Newer {
				t.Fatalf("local identity or stable install wrong: %+v", st)
			}
			for _, name := range []string{"hive", "hivemind"} {
				data, err := os.ReadFile(filepath.Join(filepath.Dir(s.executable), name))
				if err != nil || string(data) != "new "+name {
					t.Fatalf("%s: %q %v", name, data, err)
				}
			}
			restarted := &UpdateService{version: "v1.1.0", path: s.path, executable: s.executable}
			if state := restarted.Status(); state.Dev || state.PendingRestart || state.Installed != "v1.1.0" {
				t.Fatalf("release handoff not reconciled: %+v", state)
			}
		})
	}
}

func TestUpdateFlowRetainsRunningVersionAndPendingAcrossChecksAndReload(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	check, err := s.Check()
	if err != nil || check.Latest != "v1.1.0" || len(check.Targets) != 2 {
		t.Fatalf("%+v %v", check, err)
	}
	if err = s.StartUpdate(); err != nil {
		t.Fatal(err)
	}
	st := waitUpdate(t, s)
	if st.Phase != "ready" || !st.PendingRestart || st.Version != "v1.0.0" || st.Installed != "v1.1.0" || st.CanCancel {
		t.Fatalf("%+v", st)
	}
	check, err = s.Check()
	if err != nil || !check.PendingRestart || check.Version != "v1.0.0" {
		t.Fatalf("check lost old running identity: %+v %v", check, err)
	}
	again := &UpdateService{version: s.version, path: s.path, executable: s.executable, updater: s.updater}
	if state := again.Status(); !state.PendingRestart || state.Installed != "v1.1.0" {
		t.Fatalf("lost saved update: %+v", state)
	}
	// Offline checks preserve the installed result and the running identity.
	f.offline.Store(true)
	if _, err = again.Check(); err == nil {
		t.Fatal("offline check succeeded")
	}
	if state := again.Status(); !state.PendingRestart || state.Error == "" {
		t.Fatalf("offline lost pending: %+v", state)
	}
	restarted := &UpdateService{version: "v1.1.0", path: s.path, executable: s.executable}
	if state := restarted.Status(); state.PendingRestart || state.Version != "v1.1.0" || state.Phase != "idle" {
		t.Fatalf("new process did not confirm installed version: %+v", state)
	}
}
func TestBackgroundCheckCachedDailyIncludingFailuresAndDev(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	now := time.Now()
	s.now = func() time.Time { return now }
	if _, err := s.CheckBackground(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckBackground(); err != nil {
		t.Fatal(err)
	}
	if f.hits.Load() != 1 {
		t.Fatal("duplicate background request")
	}
	reload := &UpdateService{version: s.version, path: s.path, executable: s.executable, updater: s.updater, now: s.now}
	reload.CheckBackground()
	if f.hits.Load() != 1 {
		t.Fatal("cache lost after service reload")
	}
	now = now.Add(25 * time.Hour)
	f.offline.Store(true)
	if _, err := reload.CheckBackground(); err == nil {
		t.Fatal("failure hidden")
	}
	f.offline.Store(false)
	reload.CheckBackground()
	if f.hits.Load() != 1 {
		t.Fatal("failed checks were retried inside one day")
	}
	if _, err := reload.Check(); err != nil {
		t.Fatal(err)
	}
	if f.hits.Load() != 2 {
		t.Fatal("manual check did not bypass cache")
	}
	dev := &UpdateService{version: "dev", updater: func() (*update.Updater, error) {
		t.Fatal("development background check contacted network")
		return nil, nil
	}}
	dev.CheckBackground()
	if err := dev.StartUpdate(); err == nil {
		t.Fatal("development replaced")
	}
}
func TestCancelAndBinaryOperationLock(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	f.block.Store(true)
	if err := s.StartUpdate(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("no download")
	}
	if err := s.StartUpdate(); err == nil {
		t.Fatal("duplicate operation")
	}
	if err := acquireBinaryOperation(); err == nil {
		binaryOperation.Unlock()
		t.Fatal("update did not lock rebuild/restart")
	}
	if !s.Status().CanCancel {
		t.Fatal("download not cancellable")
	}
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	st := waitUpdate(t, s)
	if st.Phase != "failed" || st.PendingRestart {
		t.Fatalf("cancel: %+v", st)
	}
	for _, name := range []string{"hive", "hivemind"} {
		data, _ := os.ReadFile(filepath.Join(filepath.Dir(s.executable), name))
		if string(data) != "old "+name {
			t.Fatal("cancel replaced executable")
		}
	}
	if err := acquireBinaryOperation(); err != nil {
		t.Fatal("operation lock leaked", err)
	}
	binaryOperation.Unlock()
}
func TestUpdateRestartPreflightRecoveryAndHandoff(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	if _, err := s.Update(); err != nil {
		t.Fatal(err)
	}
	prepared := false
	s.prepare = func() (func(), error) { prepared = true; return func() {}, nil }
	called := make(chan string, 1)
	s.handoff = func(path string) { binaryOperation.Unlock(); called <- path }
	s.probe = func(path, target string) error {
		if path != s.executable || target != "v1.1.0" {
			t.Fatal("wrong launch target")
		}
		return errors.New("fixture executable cannot start")
	}
	if err := s.Restart(); err == nil || prepared {
		t.Fatal("failed probe proceeded to workspace handoff")
	}
	if !s.Status().PendingRestart || s.Status().Error == "" {
		t.Fatal("failure lost pending state")
	}
	s.probe = func(string, string) error { return nil }
	if err := s.Restart(); err != nil {
		t.Fatal(err)
	}
	select {
	case path := <-called:
		if path != s.executable || !prepared {
			t.Fatal("bad handoff")
		}
	case <-time.After(time.Second):
		t.Fatal("no handoff")
	}
	// A new service with the old running identity must not claim success.
	old := &UpdateService{version: s.version, path: s.path, executable: s.executable}
	if st := old.Status(); !st.PendingRestart || st.Phase != "failed" {
		t.Fatalf("old process cleared handoff: %+v", st)
	}
}
func TestInstalledVersionProbeUsesOnlyScratchExecutable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hivemind")
	os.WriteFile(path, []byte("#!/bin/sh\nprintf 'hivemind v1.1.0\\n'\n"), 0755)
	if err := probeInstalledVersion(path, "v1.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := probeInstalledVersion(path, "v2.0.0"); err == nil || !strings.Contains(err.Error(), "expected v2.0.0") {
		t.Fatal(err)
	}
}

func TestSavedRevisionNeverBecomesCurrentBuildIdentity(t *testing.T) {
	s := &UpdateService{version: "v1.0.0", path: filepath.Join(t.TempDir(), "update.json")}
	if err := os.WriteFile(s.path, []byte(`{"phase":"idle","revision":"obsolete-revision"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Revision == "obsolete-revision" {
		t.Fatal("saved build identity leaked into running process")
	}
}

func TestUpdateRecoverySaveFailurePreventsInstallation(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	s.path = filepath.Join(t.TempDir(), "not-a-directory", "update.json")
	os.WriteFile(filepath.Dir(s.path), []byte("fixture obstruction"), 0600)
	if err := s.StartUpdate(); err == nil {
		t.Fatal("installed without writable recovery status")
	}
	if f.hits.Load() != 0 {
		t.Fatal("network/install started after recovery save failed")
	}
	if err := acquireBinaryOperation(); err != nil {
		t.Fatal("lock leaked", err)
	}
	binaryOperation.Unlock()
}

func TestUpdateServerRestartIsHonest(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	if _, err := s.Update(); err != nil {
		t.Fatal(err)
	}
	if s.Status().CanRestart || s.Status().RestartReason == "" {
		t.Fatal("server claims desktop restart")
	}
	if err := s.Restart(); err == nil || !strings.Contains(err.Error(), "launcher") {
		t.Fatal(err)
	}
}

func TestPendingUpdateIsBoundToItsExecutable(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	if _, err := s.Update(); err != nil {
		t.Fatal(err)
	}
	other := &UpdateService{version: s.version, path: s.path, executable: filepath.Join(t.TempDir(), "hivemind")}
	if st := other.Status(); st.PendingRestart || st.Installed != "" || st.Phase != "idle" {
		t.Fatalf("borrowed another installation: %+v", st)
	}
}

func TestPartialRecoveryDetailsSurviveChecksAndCannotRestart(t *testing.T) {
	f := releaseFixture(t)
	s := f.service
	s.Status()
	s.state.Partial = true
	s.state.Recovery = "Restore hive from fixture backup"
	s.state.Error = s.state.Recovery
	s.state.Installed = "v1.1.0"
	s.state.PendingRestart = true
	s.handoff = func(string) { t.Fatal("partial install restarted") }
	st, err := s.Check()
	if err != nil || st.CanRestart || !strings.Contains(st.Error, "fixture backup") {
		t.Fatalf("recovery lost: %+v %v", st, err)
	}
	if err := s.Restart(); err == nil {
		t.Fatal("partial restart accepted")
	}
	if _, err := s.Update(); err != nil {
		t.Fatal(err)
	}
	if st := s.Status(); st.Partial || st.Recovery != "" || st.Phase != "ready" {
		t.Fatalf("retry did not repair: %+v", st)
	}
}

// A local rebuild can replace an installed release without changing the updater
// receipt. Both a restarted local process and one still running the previous
// local image must be able to install that same release again.
func TestLocalRebuildCanReinstallReleaseFromStaleReceipt(t *testing.T) {
	for _, restarted := range []bool{true, false} {
		t.Run(fmt.Sprintf("restarted=%t", restarted), func(t *testing.T) {
			f := releaseFixture(t)
			s := f.service
			s.version = "dev"
			if err := os.WriteFile(s.executable, []byte("#!/bin/sh\necho 'hivemind dev'\n"), 0755); err != nil {
				t.Fatal(err)
			}
			if restarted {
				var err error
				s.runningImage, err = os.Stat(s.executable)
				if err != nil {
					t.Fatal(err)
				}
			}
			receipt := UpdateStatus{Installed: "v1.1.0", PendingRestart: true, Phase: "ready", Executable: s.executable}
			data, err := json.Marshal(receipt)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(s.path, data, 0600); err != nil {
				t.Fatal(err)
			}
			if !restarted {
				s.handoff = func(string) { t.Error("mismatched executable was restarted") }
				s.prepare = func() (func(), error) {
					t.Error("workspace was disturbed before version verification")
					return func() {}, nil
				}
				if err := s.Restart(); err == nil {
					t.Fatal("restart accepted the wrong installed version")
				}
			}
			st, err := s.Check()
			if err != nil {
				t.Fatal(err)
			}
			if st.PendingRestart || st.Installed != "" || !st.Dev || st.Phase != "idle" {
				t.Fatalf("release install remains hidden: %+v", st)
			}
			if err := s.StartReleaseUpdate(true); err != nil {
				t.Fatal(err)
			}
			st = waitUpdate(t, s)
			if st.Installed != "v1.1.0" || !st.PendingRestart || st.Phase != "ready" {
				t.Fatalf("release was not installed: %+v", st)
			}
			body, err := os.ReadFile(s.executable)
			if err != nil || string(body) != "new hivemind" {
				t.Fatalf("stale receipt skipped replacement: %q, %v", body, err)
			}
		})
	}
}

func TestLocalBuildRestartKeepsReceiptWhenProbeCannotVerifyLocalReplacement(t *testing.T) {
	for _, output := range []string{"echo 'hivemind v1.0.0'", "echo 'not-hivemind dev'", "echo 'hivemind dev'; exit 1"} {
		t.Run(output, func(t *testing.T) {
			s := savedUpdateIdentity(t, "dev", "v1.1.0", func(s *UpdateService, receipt *UpdateStatus) {
				s.executable = filepath.Join(t.TempDir(), "hivemind")
				if err := os.WriteFile(s.executable, []byte("#!/bin/sh\n"+output+"\n"), 0755); err != nil {
					t.Fatal(err)
				}
				receipt.Executable = s.executable
			})
			s.handoff = func(string) { t.Error("unverified executable was restarted") }
			if err := s.Restart(); err == nil {
				t.Fatal("probe should reject restart")
			}
			st := s.Status()
			if !st.PendingRestart || st.Installed != "v1.1.0" || st.Phase != "failed" {
				t.Fatalf("unverified receipt was discarded: %+v", st)
			}
		})
	}
}
