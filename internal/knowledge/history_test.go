package knowledge

import (
	"github.com/Andr0id88/hivemind/internal/onesource"
	"os"
	"path/filepath"
	"testing"
)

func TestHistoryRestoreUsesNormalRevisionChecks(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	write(t, sc.Source, "first\n")
	d, _ := l.Open("global", sc.Source)
	d, err := l.Save("global", d, "second\n")
	if err != nil {
		t.Fatal(err)
	}
	h, err := l.History("global", sc.Source)
	if err != nil || len(h.Entries) != 1 {
		t.Fatalf("%+v %v", h, err)
	}
	old, err := l.HistoryVersion("global", sc.Source, h.Entries[0].ID)
	if err != nil || old.Text != "first\n" {
		t.Fatalf("%+v %v", old, err)
	}
	review, err := l.ReviewSave("global", d, old.Text)
	if err != nil || review.Diff.Same {
		t.Fatalf("%+v %v", review, err)
	}
	if read(t, sc.Source) != "second\n" {
		t.Fatal("preview changed file")
	}
	write(t, sc.Source, "external\n")
	if _, err = l.Save("global", d, old.Text); err == nil {
		t.Fatal("restore lost external edit")
	}
	d, _ = l.Open("global", sc.Source)
	if _, err = l.Save("global", d, old.Text); err != nil {
		t.Fatal(err)
	}
	h, _ = l.History("global", sc.Source)
	if len(h.Entries) != 2 {
		t.Fatalf("restore did not preserve current file: %+v", h)
	}
}
func TestHistoryRejectsOtherFilesAndTraversal(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	write(t, sc.Source, "one")
	d, _ := l.Open("global", sc.Source)
	l.Save("global", d, "two")
	h, _ := l.History("global", sc.Source)
	other := filepath.Join(l.Homes.Claude, "CLAUDE.md")
	write(t, other, "private")
	if _, err := l.HistoryVersion("global", other, h.Entries[0].ID); err == nil {
		t.Fatal("read different file's backup")
	}
	if _, err := l.HistoryVersion("global", sc.Source, "../../secret"); err == nil {
		t.Fatal("accepted traversal")
	}
	if _, err := l.History("global", filepath.Join(l.Homes.Home, "secret")); err == nil {
		t.Fatal("authorized arbitrary file")
	}
}
func TestHistorySkipsSymlinkAndHandlesRetention(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	write(t, sc.Source, "one")
	d, _ := l.Open("global", sc.Source)
	l.Save("global", d, "two")
	h, _ := l.History("global", sc.Source)
	backup := filepath.Join(l.Data, "instructions-backups", h.Entries[0].ID)
	os.Remove(backup)
	os.Symlink(sc.Source, backup)
	h, err := l.History("global", sc.Source)
	if err != nil || len(h.Entries) != 0 {
		t.Fatalf("followed backup link: %+v %v", h, err)
	}
}

func TestMatchingTargetNeedsAdoptionBeforeSync(t *testing.T) {
	l := fixture(t)
	sc, _ := l.Scope("global")
	write(t, sc.Source, "shared\n")
	target := sc.Targets[0].Path
	// A manual copy can match perfectly without granting sync ownership.
	write(t, target, onesource.Render(sc.Source, "shared\n"))
	state := l.Engine.Status(sc).Targets[0]
	if state.State != onesource.InSync || state.Managed {
		t.Fatalf("unexpected state: %+v", state)
	}
	d, _ := l.Open("global", sc.Source)
	review, err := l.ReviewSave("global", d, "next\n")
	if err != nil || review.Targets[0].Managed {
		t.Fatalf("unadopted preview: %+v %v", review, err)
	}
	plan, err := l.Engine.Preview(sc, target)
	if err != nil {
		t.Fatal(err)
	}
	if err = l.Engine.Write(sc, plan); err != nil {
		t.Fatal(err)
	}
	if !l.Engine.Status(sc).Targets[0].Managed {
		t.Fatal("reviewed target not adopted")
	}
}
