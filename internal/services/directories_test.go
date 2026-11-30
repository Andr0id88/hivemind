package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDirectoryPickerUsesFzfAndPreservesPaths(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip("fzf not installed")
	}
	root := t.TempDir()
	names := []string{"alpha project", "alpha-test", "beta\nproject", "$(touch nope)", ".hidden/alpha"}
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	// Interactive defaults must not override the filter's output or mode.
	t.Setenv("FZF_DEFAULT_OPTS", "--disabled --print-query --accept-nth=1")
	t.Setenv("FZF_DEFAULT_OPTS_FILE", filepath.Join(root, "absent"))
	s := &DirectoryService{}
	got, err := s.Search(root, "'alpha !alpha-test")
	want := filepath.Join(root, "alpha project")
	if err != nil || !reflect.DeepEqual(got.Dirs, []string{want}) {
		t.Fatalf("search: %+v, %v", got, err)
	}
	got, err = s.Search(root, "'beta")
	if err != nil || !reflect.DeepEqual(got.Dirs, []string{filepath.Join(root, "beta\nproject")}) {
		t.Fatalf("newline: %+v, %v", got, err)
	}
	got, err = s.Search(root, "")
	if err != nil || got.Total != len(names) {
		t.Fatalf("directories (including root, excluding hidden): %+v, %v", got, err)
	}
	for _, dir := range got.Dirs {
		if strings.Contains(dir, ".hidden") {
			t.Fatalf("hidden directory: %q", dir)
		}
	}
	got, err = s.Search(root, "no-such-project")
	if err != nil || got.Total != 0 || len(got.Dirs) != 0 {
		t.Fatalf("no matches: %+v, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(root, "nope")); !os.IsNotExist(err) {
		t.Fatal("path was interpreted as a command")
	}
}

func TestDirectoryPickerDefaultRootAndMissingFzf(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip("fzf not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	s := &DirectoryService{}
	got, err := s.Search("", "")
	if err != nil || got.Root != home {
		t.Fatalf("home fallback: %+v, %v", got, err)
	}
	repo := filepath.Join(home, "repo")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	got, err = s.Search("", "")
	if err != nil || got.Root != repo {
		t.Fatalf("repo default: %+v, %v", got, err)
	}
	link := filepath.Join(home, "projects-link")
	if err := os.Symlink(repo, link); err != nil {
		t.Fatal(err)
	}
	got, err = s.Search(link, "")
	if err != nil || got.Root != repo || !reflect.DeepEqual(got.Dirs, []string{repo}) {
		t.Fatalf("symlink root: %+v, %v", got, err)
	}
	if _, err = s.Search(filepath.Join(home, "missing"), ""); err == nil {
		t.Fatal("accepted missing root")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err = s.Search(repo, ""); err == nil || !strings.Contains(err.Error(), "needs fzf") {
		t.Fatalf("missing fzf: %v", err)
	}
}

func TestDirectoryScanHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (&DirectoryService{}).directories(ctx, t.TempDir()); err == nil {
		t.Fatal("cancelled scan succeeded")
	}
}

func TestDirectoryHomeIsTheUsersHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	got, err := (&DirectoryService{}).Home()
	if err != nil || got != home {
		t.Fatalf("Home() = %q, %v; want %q", got, err, home)
	}
}

// projects.root, when set, is where the picker searches with no folder
// given; ~ expands to home. Empty keeps ~/repo, else home.
func TestDirectoryPickerUsesProjectsRootSetting(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip("fzf not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	work := filepath.Join(home, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(home, "repo"), 0700); err != nil {
		t.Fatal(err)
	}
	setting := "~/work"
	s := &DirectoryService{projectsRoot: func() string { return setting }}
	got, err := s.Search("", "")
	if err != nil || got.Root != work {
		t.Fatalf("projects.root ~/work: %+v, %v; want %s", got, err, work)
	}
	setting = ""
	if got, err = s.Search("", ""); err != nil || got.Root != filepath.Join(home, "repo") {
		t.Fatalf("empty projects.root: %+v, %v; want ~/repo", got, err)
	}
	setting = "~/missing"
	if _, err = s.Search("", ""); err == nil {
		t.Fatal("a missing projects folder was accepted silently")
	}
}
