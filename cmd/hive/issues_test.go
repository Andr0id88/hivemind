package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/issues"
	"github.com/Andr0id88/hivemind/internal/overview"
)

func TestAgentSessionSavesIssueDraftWithoutGitHubCLI(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git unavailable")
	}
	data := scratch(t)
	bin := filepath.Join(data, "nobin")
	if err = os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@github.com:owner/repo.git"}} {
		if out, err := exec.Command(git, append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	file := filepath.Join(data, "issue.md")
	body := "## Goal\nFix focus without losing `literal` text or $(shell-like examples)."
	if err = os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	out, stderr, code := hive(t, "issue", "draft", "--repo", repo, "--title", "Restore keyboard focus", "--body-file", file, "--json")
	if code != 0 {
		t.Fatal(out, stderr, code)
	}
	var d issues.Draft
	if err = json.Unmarshal([]byte(out), &d); err != nil || d.Body != body || d.Repository.Name != "owner/repo" {
		t.Fatal(d, err)
	}
	saved, err := issues.OpenDrafts(overview.DefaultPaths().Data).Get(d.ID)
	if err != nil || saved.Title != d.Title {
		t.Fatal(saved, err)
	}
	out, stderr, code = hive(t, "issue", "draft", "--repo", repo, "--title", "Another idea", "--body-file", file)
	if code != 0 || !strings.Contains(out, "Nothing was published") {
		t.Fatal(out, stderr, code)
	}
	_, _, code = hive(t, "issue", "draft", "--repo", repo, "--title", "Missing body")
	if code != exitUsage {
		t.Fatal(code)
	}
}
