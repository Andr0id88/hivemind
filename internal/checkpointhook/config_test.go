package checkpointhook

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigurationDetectsSuppressionAndMainCheckoutDrift(t *testing.T) {
	d := t.TempDir()
	home := filepath.Join(d, "home")
	task := filepath.Join(d, "tasks", "task")
	repo := filepath.Join(d, "repo")
	for _, p := range []string{home, task, filepath.Join(repo, ".claude")} {
		if e := os.MkdirAll(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	before, e := configurationRevision(task, home, nil, repo)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(repo, ".claude", "settings.local.json")
	for _, value := range []string{`{"disableAllHooks":true}`, `{"allowManagedHooksOnly":true}`, `{"strictPluginOnlyCustomization":true}`, `{"strictPluginOnlyCustomization":["hooks"]}`, `{"disableAllHooks":"false"}`, `null`, `broken`} {
		os.WriteFile(p, []byte(value), 0600)
		if _, e := configurationRevision(task, home, nil, repo); e == nil {
			t.Fatalf("accepted %s", value)
		}
	}
	os.WriteFile(p, []byte(`{"disableAllHooks":false}`), 0600)
	after, e := configurationRevision(task, home, nil, repo)
	if e != nil || after == before {
		t.Fatalf("main checkout drift absent: %s %v", after, e)
	}
}
func TestLaunchPruningKeepsCurrentAndOtherFiles(t *testing.T) {
	d := t.TempDir()
	old := "12345678-1234-4234-8234-123456789abc.json"
	keep := "12345678-1234-4234-8234-123456789abd.json"
	for _, n := range []string{old, keep, "user-note.txt"} {
		if e := os.WriteFile(filepath.Join(d, n), []byte("fixture"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := pruneLaunches(d, keep); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(d, old)); !os.IsNotExist(e) {
		t.Fatal("old revoked artifact retained")
	}
	for _, n := range []string{keep, "user-note.txt"} {
		if _, e := os.Stat(filepath.Join(d, n)); e != nil {
			t.Fatal(e)
		}
	}
	os.Symlink(filepath.Join(d, "user-note.txt"), filepath.Join(d, old))
	if e := pruneLaunches(d, keep); e == nil {
		t.Fatal("unexpected symlink accepted")
	}
	if b, e := os.ReadFile(filepath.Join(d, "user-note.txt")); e != nil || string(b) != "fixture" {
		t.Fatal("unrelated data changed")
	}
}

func TestConfigurationIncludesLogicalAndPhysicalAncestors(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	physical := filepath.Join(root, "physical")
	logical := filepath.Join(root, "logical")
	worktree := filepath.Join(physical, "worktree")
	alias := filepath.Join(logical, "worktree")
	for _, p := range []string{home, worktree, filepath.Join(physical, ".claude"), filepath.Join(logical, ".claude")} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(worktree, alias); err != nil {
		t.Fatal(err)
	}
	before, err := configurationRevision(alias, home, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, parent := range []string{physical, logical} {
		path := filepath.Join(parent, ".claude", "settings.json")
		if err := os.WriteFile(path, []byte(`{"disableAllHooks":true}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := configurationRevision(alias, home, nil); err == nil {
			t.Fatalf("suppression in %s was bypassed", parent)
		}
		if err := os.WriteFile(path, []byte(`{"disableAllHooks":false}`), 0600); err != nil {
			t.Fatal(err)
		}
		after, err := configurationRevision(alias, home, nil)
		if err != nil || after == before {
			t.Fatalf("changed ancestor missing from revision: %s %v", parent, err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "missing"), alias); err != nil {
		t.Fatal(err)
	}
	if _, err := configurationRevision(alias, home, nil); err == nil {
		t.Fatal("unresolved worktree identity was accepted")
	}
}
