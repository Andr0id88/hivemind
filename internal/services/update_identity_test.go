package services

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func savedUpdateIdentity(t *testing.T, running, installed string, change func(*UpdateService, *UpdateStatus)) *UpdateService {
	t.Helper()
	s := newUpdateService(t.TempDir(), nil)
	s.version = running
	receipt := UpdateStatus{UpdateCheck: UpdateCheck{Version: installed, Latest: running}, Installed: installed, PendingRestart: true, Phase: "ready", Executable: s.executable, Replaced: []string{"hive", "hivemind"}}
	if change != nil {
		change(s, &receipt)
	}
	data, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(s.path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUpdateReceiptReconcilesRunningExecutableAfterExternalReplacement(t *testing.T) {
	s := savedUpdateIdentity(t, "v0.17.0", "v0.16.0", nil)
	st := s.Status()
	if st.Installed != "v0.17.0" || st.PendingRestart || st.Phase != "idle" {
		t.Fatalf("stale receipt still claims an update/restart: %+v", st)
	}
	if len(st.Replaced) != 0 {
		t.Fatal("current build borrowed previous transaction replacement claims")
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved UpdateStatus
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Installed != "v0.17.0" || saved.PendingRestart {
		t.Fatalf("reconciled state was not persisted: %+v", saved)
	}
	if err = s.Restart(); err == nil {
		t.Fatal("stale receipt allowed restart")
	}
}

func TestUpdateReceiptDoesNotGuessDiskIdentityFromVersionOrder(t *testing.T) {
	for _, pair := range [][2]string{{"v0.16.0", "v0.17.0"}, {"v0.17.0", "v0.16.0"}, {"dev", "v0.21.0"}} {
		t.Run(pair[0]+"-disk-"+pair[1], func(t *testing.T) {
			s := savedUpdateIdentity(t, pair[0], pair[1], func(s *UpdateService, receipt *UpdateStatus) {
				s.executable = filepath.Join(t.TempDir(), "hivemind")
				if err := os.WriteFile(s.executable, []byte("different installed image"), 0755); err != nil {
					t.Fatal(err)
				}
				receipt.Executable = s.executable
			})
			st := s.Status()
			if !st.PendingRestart || st.Installed != pair[1] {
				t.Fatalf("version comparison hid a distinct installed image: %+v", st)
			}
		})
	}
}

func TestUpdateReceiptRetainsUnverifiedAndPartialInstallations(t *testing.T) {
	for _, mode := range []string{"missing executable", "unknown version", "partial", "recovery", "interrupted"} {
		t.Run(mode, func(t *testing.T) {
			s := savedUpdateIdentity(t, "v0.17.0", "v0.16.0", func(s *UpdateService, receipt *UpdateStatus) {
				switch mode {
				case "missing executable":
					s.executable = filepath.Join(t.TempDir(), "missing")
					receipt.Executable = s.executable
				case "unknown version":
					s.version = ""
				case "partial":
					receipt.Partial = true
					receipt.Recovery = "restore fixture backups"
				case "recovery":
					receipt.Recovery = "restore fixture backups"
				case "interrupted":
					receipt.Phase = "installing"
				}
			})
			st := s.Status()
			if !st.PendingRestart || st.Installed != "v0.16.0" {
				t.Fatalf("unverified/recovery receipt was cleared: %+v", st)
			}
			if mode == "partial" && (!st.Partial || st.Recovery == "" || st.CanRestart) {
				t.Fatalf("partial recovery hidden: %+v", st)
			}
			if mode == "interrupted" && (st.Phase != "failed" || !strings.Contains(st.Error, "interrupted")) {
				t.Fatalf("interrupted installation hidden: %+v", st)
			}
		})
	}
}

func TestUpdateReceiptReportsReconciliationSaveFailure(t *testing.T) {
	s := savedUpdateIdentity(t, "v0.17.0", "v0.16.0", nil)
	f, err := os.Open(s.path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	// The receipt is readable, but creating an atomic replacement in procfs is
	// impossible. No permission or root assumptions are needed.
	s.path = fmt.Sprintf("/proc/self/fd/%d", f.Fd())
	st := s.Status()
	if st.Installed != "v0.17.0" || st.PendingRestart || st.Phase != "failed" || !strings.Contains(st.Error, "save reconciled") {
		t.Fatalf("reconciliation persistence failure was hidden: %+v", st)
	}
}

func TestUpdateReceiptClearsReleaseReplacedByRunningLocalBuild(t *testing.T) {
	s := savedUpdateIdentity(t, "dev", "v0.21.0", func(_ *UpdateService, receipt *UpdateStatus) {
		receipt.Phase = "failed"
		receipt.Error = "installed executable reports dev, expected v0.21.0"
	})
	st := s.Status()
	if !st.Dev || st.Installed != "" || st.PendingRestart || st.Phase != "idle" || st.Error != "" || len(st.Replaced) != 0 {
		t.Fatalf("local rebuild left a stale release handoff: %+v", st)
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		t.Fatal(err)
	}
	var saved UpdateStatus
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Installed != "" || saved.PendingRestart {
		t.Fatalf("stale receipt persisted: %+v", saved)
	}
}
