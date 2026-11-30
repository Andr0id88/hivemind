package issues

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSessionAssociationsArePersistentIdempotentAndIndependent(t *testing.T) {
	data := t.TempDir()
	s := OpenLinks(data)
	l, err := s.Save(SessionLink{IssueURL: "https://github.com/Owner/Repo/issues/1/", Project: "/repo", Agent: "codex", Session: "session"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Save(l); err != nil {
		t.Fatal(err)
	}
	l2, err := s.Save(SessionLink{IssueURL: l.IssueURL, Project: "/repo", Agent: "claude", Session: "session"})
	if err != nil {
		t.Fatal(err)
	}
	all, err := OpenLinks(data).List()
	if err != nil || len(all) != 2 {
		t.Fatal(all, err)
	}
	if err = s.Remove("../../outside"); err == nil {
		t.Fatal("accepted traversal")
	}
	if err = s.Remove(l.ID); err != nil {
		t.Fatal(err)
	}
	all, err = s.List()
	if err != nil || len(all) != 1 || all[0].ID != l2.ID {
		t.Fatal(all, err)
	}
	if err = os.WriteFile(filepath.Join(s.Dir, l2.ID+".json"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.List(); err == nil {
		t.Fatal("failed read presented as empty")
	}
}
func TestSessionAssociationRejectsInvalidInput(t *testing.T) {
	s := OpenLinks(t.TempDir())
	base := SessionLink{IssueURL: "https://github.com/owner/repo/issues/1", Project: "/repo", Agent: "codex", Session: "session"}
	for _, url := range []string{"https://evil.example/a/b/issues/1", "https://github.com/a/b/issues/0", "file:///tmp/1", "https://github.com/a/b/issues/1?x"} {
		l := base
		l.IssueURL = url
		if _, err := s.Save(l); err == nil {
			t.Fatal(url)
		}
	}
	l := base
	l.Project = "relative"
	if _, err := s.Save(l); err == nil {
		t.Fatal("relative project")
	}
}
