package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPublicationSnapshotReadsRawFilesWithoutConfiguredFilters(t *testing.T) {
	s, task := checkedTask(t)
	snap, dirty, err := s.PublicationSnapshot(task.ID)
	if err != nil || dirty || snap.Head == "" {
		t.Fatal(snap, dirty, err)
	}
	marker := filepath.Join(t.TempDir(), "executed")
	run(t, task.Worktree, "git", "config", "filter.hostile.clean", "touch "+marker)
	if err = os.WriteFile(filepath.Join(task.Repo, ".git/info/attributes"), []byte("*.txt filter=hostile\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(task.Worktree, "a.txt"), []byte("uncommitted"), 0644); err != nil {
		t.Fatal(err)
	}
	_, dirty, err = s.PublicationSnapshot(task.ID)
	if err != nil || !dirty {
		t.Fatal(dirty, err)
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("filter executed", err)
	}
}
