package preview

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryKeepsSetsAndSelectionWithoutCompletingPicks(t *testing.T) {
	dir, src := t.TempDir(), filepath.Join(t.TempDir(), "review.md")
	if err := os.WriteFile(src, []byte("# Review"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := PublishSet(dir, []string{src, src}, "Earlier", false, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	b, err := PublishSet(dir, []string{src}, "Newest", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	history, err := ListSets(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Sets) != 2 || history.Sets[0].ID != b.ID || history.Sets[1].ID != a.ID {
		t.Fatalf("history: %+v", history)
	}
	if err := SavePosition(dir, a, Position{Index: 1, Mode: "large"}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadPosition(dir, a)
	if err != nil || got.Index != 1 || got.Mode != "large" {
		t.Fatalf("position: %+v %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, a.ID, "closed")); !os.IsNotExist(err) {
		t.Fatalf("browsing completed review: %v", err)
	}
	if latest, err := LatestSet(dir); err != nil || latest.ID != b.ID {
		t.Fatalf("history moved latest: %v", err)
	}
	if err := SavePosition(dir, a, Position{Index: 2, Mode: "large"}); err == nil {
		t.Fatal("invalid position accepted")
	}
}

func TestHistoryReportsBrokenRecordsAndFailedReads(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "set-20261102-100000-12345678")
	if err := os.Mkdir(bad, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "set.json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ListSets(dir)
	if err != nil || len(got.Problems) != 1 {
		t.Fatalf("missing corrupt record problem: %+v %v", got, err)
	}
	file := filepath.Join(t.TempDir(), "not-dir")
	os.WriteFile(file, []byte("x"), 0600)
	if _, err := ListSets(file); err == nil {
		t.Fatal("failed directory read treated as empty")
	}
	empty, err := ListSets(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(empty.Sets) != 0 {
		t.Fatalf("new install: %+v %v", empty, err)
	}
}

func TestPublishingKeepsOlderSavedSets(t *testing.T) {
	dir, src := t.TempDir(), filepath.Join(t.TempDir(), "report.md")
	if err := os.WriteFile(src, []byte("# Saved review"), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := PublishSet(dir, []string{src}, "Saved", false, time.Now().Add(-72*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	then := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, old.ID), then, then); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishSet(dir, []string{src}, "New", false, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSet(dir, old.ID); err != nil {
		t.Fatalf("new publication removed saved review: %v", err)
	}
}

func TestPositionsAreIndependentAndCorruptionIsReported(t *testing.T) {
	dir, src := t.TempDir(), filepath.Join(t.TempDir(), "report.md")
	os.WriteFile(src, []byte("# Review"), 0600)
	a, _ := PublishSet(dir, []string{src, src}, "A", false, time.Now())
	b, _ := PublishSet(dir, []string{src, src}, "B", false, time.Now())
	if err := SavePosition(dir, a, Position{Index: 1, Mode: "large"}); err != nil {
		t.Fatal(err)
	}
	if p, err := LoadPosition(dir, b); err != nil || p.Index != 0 || p.Mode != "grid" {
		t.Fatalf("another set inherited position: %+v %v", p, err)
	}
	for _, contents := range []string{`broken`, `{"index":5,"mode":"large"}`} {
		if err := os.WriteFile(filepath.Join(dir, a.ID, "position.json"), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if p, err := LoadPosition(dir, a); err == nil || p.Index != 0 || p.Mode != "grid" {
			t.Fatalf("corrupt position: %+v %v", p, err)
		}
	}
}

func TestHistoryRestoresOnlyUnfinishedPickingReviews(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	file := pngFile(t, src, "pick.png", 2, 2)
	a, err := PublishSet(dir, []string{file}, "Pending", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b, err := PublishSet(dir, []string{file}, "Finished", true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := CloseSet(dir, b); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishSet(dir, []string{file}, "No picks", false, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := ListSets(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.PendingReviews) != 1 || got.PendingReviews[0] != a.ID {
		t.Fatalf("pending reviews: %+v", got.PendingReviews)
	}
}
