package services

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/term"
)

func TestReviewedRestartClosesOnlySeparateTerminalsAndForgetsRecovery(t *testing.T) {
	s := NewTerminalService(nil)
	t.Cleanup(s.mgr.CloseAll)
	open := func(title string) term.Session {
		t.Helper()
		x, err := s.mgr.Open(term.Spec{Dir: t.TempDir(), Title: title, Argv: []string{"/bin/sh", "-c", "sleep 60"}})
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	attach := open("Workspace")
	s.wsTab.id = attach.ID
	shell := open("Shell · fixture")
	r := newRecoveryService(filepath.Join(t.TempDir(), "workspace.json"), s, nil)
	r.decided = true
	s.recovery = r
	seed(t, r, recovery.Entry{ID: "saved-shell", Tab: shell.ID, Kind: "shell", Dir: shell.Dir})
	r.tabs[shell.ID] = "saved-shell"
	review := s.RestartTerminals()
	if len(review) != 1 || review[0].ID != shell.ID {
		t.Fatalf("workspace included or shell missing: %+v", review)
	}
	if err := s.CloseRestartTerminals(review, false); err == nil {
		t.Fatal("closed without confirmation")
	}
	newer := open("New unreviewed shell")
	if err := s.CloseRestartTerminals(review, true); err == nil {
		t.Fatal("accepted stale terminal set")
	}
	if len(s.mgr.List()) != 3 {
		t.Fatal("stale review closed a terminal")
	}
	review = s.RestartTerminals()
	changed := append([]RestartTerminal(nil), review...)
	changed[0].PID++
	if err := s.CloseRestartTerminals(changed, true); err == nil {
		t.Fatal("accepted changed process identity")
	}
	if err := s.CloseRestartTerminals(review, true); err != nil {
		t.Fatal(err)
	}
	remaining := s.mgr.List()
	if len(remaining) != 1 || remaining[0].ID != attach.ID {
		t.Fatalf("workspace attachment was not retained: %+v", remaining)
	}
	snap, _, err := recovery.Read(r.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 0 {
		t.Fatal("closed shell remains recoverable")
	}
	if _, ok := r.tabs[shell.ID]; ok {
		t.Fatal("retained closed shell tab mapping")
	}
	if err := s.mgr.Send(newer.ID, []byte("ignored")); err == nil {
		t.Fatal("reviewed second terminal still open")
	}
	resume, err := s.mgr.PrepareRestart(attach.ID)
	if err != nil {
		t.Fatal(err)
	}
	resume()
}

func TestReviewedRestartKeepsTerminalsWhenRecoveryCannotBeSaved(t *testing.T) {
	s := NewTerminalService(nil)
	t.Cleanup(s.mgr.CloseAll)
	shell, err := s.mgr.Open(term.Spec{Dir: t.TempDir(), Title: "Unsaved shell", Argv: []string{"/bin/sh", "-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newRecoveryService(filepath.Join(t.TempDir(), "workspace.json"), s, nil)
	r.decided = true
	s.recovery = r
	seed(t, r, recovery.Entry{ID: "saved-shell", Tab: shell.ID, Kind: "shell", Dir: shell.Dir})
	r.tabs[shell.ID] = "saved-shell"
	block := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(block, []byte("block"), 0600); err != nil {
		t.Fatal(err)
	}
	r.path = filepath.Join(block, "workspace.json")
	if err := s.CloseRestartTerminals(s.RestartTerminals(), true); err == nil {
		t.Fatal("ignored failed recovery write")
	}
	if len(s.mgr.List()) != 1 || len(r.snap.Entries) != 1 || r.tabs[shell.ID] != "saved-shell" {
		t.Fatal("failed save changed terminals or recovery")
	}
}

func TestReviewedRestartPreservesUnrelatedPendingRecovery(t *testing.T) {
	s := NewTerminalService(nil)
	t.Cleanup(s.mgr.CloseAll)
	shell, err := s.mgr.Open(term.Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	r := newRecoveryService(filepath.Join(t.TempDir(), "workspace.json"), s, nil)
	s.recovery = r
	// A pending entry from an earlier process may have the same short PTY ID.
	seed(t, r, recovery.Entry{ID: "pending-old", Tab: shell.ID, Kind: "shell", Dir: shell.Dir}, recovery.Entry{ID: "current", Tab: shell.ID, Kind: "shell", Dir: shell.Dir})
	r.tabs[shell.ID] = "current"
	if err := s.CloseRestartTerminals(s.RestartTerminals(), true); err != nil {
		t.Fatal(err)
	}
	if len(r.snap.Entries) != 1 || r.snap.Entries[0].ID != "pending-old" {
		t.Fatal("removed unrelated saved recovery")
	}
}
