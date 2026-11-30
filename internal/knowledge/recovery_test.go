package knowledge

import (
	"encoding/json"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/onesource"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRecoveryDurableIndependentDrafts(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "recovery")
	s := RecoveryStore{Dir: dir}
	for _, path := range []string{"/fixture/a.md", "/fixture/b.md"} {
		if err := s.Put("global", onesource.Document{Path: path, Resolved: path, Revision: "original", Text: "before"}, "unsaved "+path); err != nil {
			t.Fatal(err)
		}
	}
	// A new store has no in-memory state from the writer. An interrupted next
	// write cannot destroy either committed draft or poison the entire journal.
	if err := os.WriteFile(filepath.Join(dir, ".pending-crash"), []byte(`{"unfinished`), 0600); err != nil {
		t.Fatal(err)
	}
	next := RecoveryStore{Dir: dir}
	got, err := next.List()
	if err != nil || len(got.Drafts) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Drafts[0].Doc.Revision != "original" || !strings.HasPrefix(got.Drafts[0].Text, "unsaved") {
		t.Fatal("lost original or draft")
	}
	st, _ := os.Stat(dir)
	if st.Mode().Perm() != 0700 {
		t.Fatal("directory permissions", st.Mode())
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		st, _ := os.Stat(filepath.Join(dir, f.Name()))
		if st.Mode().Perm() != 0600 {
			t.Fatal("file permissions", f.Name(), st.Mode())
		}
	}
	if err := os.WriteFile(filepath.Join(dir, got.Drafts[0].ID+".json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = next.List()
	if err != nil || len(got.Drafts) != 1 || len(got.Warnings) != 1 {
		t.Fatalf("corruption hid healthy draft: %+v %v", got, err)
	}
	if err = next.Clear(); err != nil {
		t.Fatal(err)
	}
	got, err = next.List()
	if err != nil || len(got.Drafts) != 0 || len(got.Warnings) != 0 {
		t.Fatal(got, err)
	}
}

func TestRecoveryConflictAndMissingPathPreserveDraft(t *testing.T) {
	l := fixture(t)
	p := filepath.Join(l.Homes.Claude, "CLAUDE.md")
	write(t, p, "before")
	d, _ := l.Open("global", p)
	s := RecoveryStore{Dir: filepath.Join(l.Data, "knowledge-recovery")}
	if err := s.Put("global", d, "draft"); err != nil {
		t.Fatal(err)
	}
	write(t, p, "external edit")
	items, _ := s.List()
	view := l.InspectRecovery(items.Drafts[0])
	if !view.Conflict || view.Current == nil || view.Current.Text != "external edit" {
		t.Fatal(view)
	}
	if _, err := l.Save("global", view.Draft.Doc, view.Draft.Text); err == nil {
		t.Fatal("stale recovery overwrote file")
	}
	if read(t, p) != "external edit" {
		t.Fatal("changed target")
	}
	os.Remove(p)
	view = l.InspectRecovery(items.Drafts[0])
	if view.Error == "" || view.Current != nil {
		t.Fatal("missing file silently retargeted", view)
	}
	items, _ = s.List()
	if len(items.Drafts) != 1 {
		t.Fatal("path change lost draft")
	}
}

func TestRecoverySurvivesAbruptTermination(t *testing.T) {
	if dir := os.Getenv("HIVEMIND_RECOVERY_CRASH_FIXTURE"); dir != "" {
		s := RecoveryStore{Dir: dir}
		if err := s.Put("global", onesource.Document{Path: "/fixture/crash.md", Resolved: "/fixture/crash.md", Text: "before", Revision: "r"}, "durable draft"); err != nil {
			os.Exit(12)
		}
		// Leave an unfinished replacement, then die without deferred cleanup.
		_ = os.WriteFile(filepath.Join(dir, ".pending-interrupted"), []byte(`{"text":"torn`), 0600)
		_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
		os.Exit(13)
	}
	dir := filepath.Join(t.TempDir(), "recovery")
	cmd := exec.Command(os.Args[0], "-test.run=^TestRecoverySurvivesAbruptTermination$")
	cmd.Env = append(os.Environ(), "HIVEMIND_RECOVERY_CRASH_FIXTURE="+dir)
	if err := cmd.Run(); err == nil {
		t.Fatal("fixture did not terminate abruptly")
	}
	s := RecoveryStore{Dir: dir}
	got, err := s.List()
	if err != nil || len(got.Drafts) != 1 || got.Drafts[0].Text != "durable draft" {
		t.Fatal(got, err)
	}
}

func TestRecoveryBoundsRetentionAndSafeRemoval(t *testing.T) {
	s := RecoveryStore{Dir: filepath.Join(t.TempDir(), "recovery")}
	doc := onesource.Document{Path: "/fixture/a.md", Resolved: "/fixture/a.md", Text: "base", Revision: "base"}
	if err := s.Put("global", doc, strings.Repeat("x", recoveryText+1)); err == nil {
		t.Fatal("accepted oversized draft")
	}
	if err := s.Put("global", doc, "newer draft"); err != nil {
		t.Fatal(err)
	}
	if err := s.Saved("global", doc.Path, "older draft"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.List()
	if len(got.Drafts) != 1 {
		t.Fatal("saving older window removed newer text")
	}
	old := got.Drafts[0]
	old.Updated = time.Now().Add(-31 * 24 * time.Hour)
	b, _ := json.Marshal(old)
	if err := os.WriteFile(filepath.Join(s.Dir, old.ID+".json"), b, 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.List()
	if err != nil || len(got.Drafts) != 0 {
		t.Fatal("retention", got, err)
	}
	for i := 0; i < recoveryCount; i++ {
		doc.Path = fmt.Sprintf("/fixture/%d.md", i)
		doc.Resolved = doc.Path
		if err := s.Put("global", doc, "draft"); err != nil {
			t.Fatal(err)
		}
	}
	doc.Path = "/fixture/overflow.md"
	doc.Resolved = doc.Path
	if err := s.Put("global", doc, "draft"); err == nil {
		t.Fatal("evicted drafts instead of reporting capacity")
	}
	got, _ = s.List()
	if len(got.Drafts) != recoveryCount {
		t.Fatal("lost older draft")
	}
}

func TestRecoveryRejectsSymlinksAndRetargeting(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(base, "outside")
	if err := os.Mkdir(outside, 0700); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "link")
	if err := os.Symlink(outside, dir); err != nil {
		t.Fatal(err)
	}
	s := RecoveryStore{Dir: dir}
	if _, err := s.List(); err == nil {
		t.Fatal("followed journal-directory symlink")
	}
	l := fixture(t)
	p := filepath.Join(l.Homes.Claude, "CLAUDE.md")
	target := filepath.Join(l.Homes.Home, "original.md")
	write(t, target, "original")
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
	doc, err := l.Open("global", p)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(l.Homes.Home, "other.md")
	write(t, other, "other")
	os.Remove(p)
	os.Symlink(other, p)
	view := l.InspectRecovery(RecoveryDraft{Scope: "global", Doc: doc, Text: "draft"})
	if view.Error == "" || view.Current != nil {
		t.Fatal("allowed retargeted recovery", view)
	}
}
