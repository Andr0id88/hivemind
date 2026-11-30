package publication

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/issues"
)

func TestPublicationRemoteRejectsCredentialsAndUnreviewedTransports(t *testing.T) {
	for _, raw := range []string{"https://secret@github.com/a/b", "https://u:secret@github.com/a/b", "ssh://root@github.com/a/b", "ssh://git@github.com:443/a/b", "https://github.com:443/a/b", "file:///a/b"} {
		if _, err := publicationRemote(raw); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	for _, raw := range []string{"git@github.com:a/b.git", "ssh://git@github.com/a/b.git", "https://github.com/a/b.git"} {
		if got, err := publicationRemote(raw); err != nil || got != "a/b" {
			t.Fatal(got, err)
		}
	}
}
func TestPublicationHostileGitConfigCannotExecuteOrRedirect(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "executed")
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatal(args, string(out), err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-b", "main")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.test")
	git("-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "fixture")
	git("remote", "add", "origin", "git@github.com:fixture/repo.git")
	attack := "touch '" + marker + "'"
	git("config", "core.sshCommand", attack)
	git("config", "credential.helper", "!"+attack)
	git("config", "core.hooksPath", dir)
	if err := os.WriteFile(filepath.Join(dir, "pre-push"), []byte("#!/bin/sh\n"+attack+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	git("config", "url.ssh://attacker.invalid/.insteadOf", "https://github.com/")
	git("config", "url.https://github.com/other/repo.pushInsteadOf", "git@github.com:fixture/repo.git")
	head := git("rev-parse", "HEAD")
	r := Record{Repo: dir, Repository: "fixture/repo", Issue: 7, Branch: "hive/change", Base: "main", Head: head}
	pushes := 0
	failPush := false
	g := GitHub{Client: issues.Client{Run: func(cwd, input, program string, args ...string) ([]byte, error) {
		joined := strings.Join(args, " ")
		if program == "git" {
			if strings.Contains(joined, "ls-remote") {
				t.Fatal("network Git read permitted")
			}
			if strings.Contains(joined, "push --porcelain") {
				pushes++
				if cwd == dir || args[len(args)-2] != "https://github.com/fixture/repo.git" || args[len(args)-1] != head+":refs/heads/hive/change" {
					t.Fatal(cwd, args)
				}
				config, err := os.ReadFile(filepath.Join(cwd, "config"))
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(config), "insteadOf") || strings.Contains(string(config), "helper") || strings.Contains(string(config), "include") {
					t.Fatal("task configuration leaked", string(config))
				}
				if strings.Contains(joined, "attacker") || strings.Contains(joined, marker) || !strings.Contains(joined, "http.followRedirects=false") {
					t.Fatal(args)
				}
				alternate, err := os.ReadFile(filepath.Join(cwd, "objects/info/alternates"))
				if err != nil || strings.TrimSpace(string(alternate)) != filepath.Join(dir, ".git/objects") {
					t.Fatal(string(alternate), err)
				}
				if failPush {
					return nil, errors.New("fixture network failed")
				}
				return []byte("fixture push accepted"), nil
			}
			return (issues.Client{}).Command(cwd, input, program, args...)
		}
		if args[0] == "issue" {
			return []byte(`{"number":7,"state":"OPEN","updatedAt":"2026-11-01T00:00:00Z"}`), nil
		}
		if strings.Contains(joined, "/git/ref/heads/") {
			branch := r.Base
			if strings.Contains(joined, "hive%2Fchange") {
				branch = r.Branch
			}
			return json.Marshal(map[string]any{"ref": "refs/heads/" + branch, "object": map[string]string{"sha": head, "type": "commit"}})
		}
		t.Fatal(program, args)
		return nil, nil
	}}}
	observed, err := g.Observe(r, Push, "")
	if err != nil {
		t.Fatal(err)
	}
	if observed.PushURL != "https://github.com/fixture/repo.git" {
		t.Fatal(observed)
	}
	if _, err = g.Execute(Plan{Action: Push, Record: r, Remote: observed}); err != nil {
		t.Fatal(err)
	}
	failPush = true
	receipt, err := g.Execute(Plan{Action: Push, Record: r, Remote: observed})
	if err == nil || receipt != (Receipt{}) {
		t.Fatal("failed push claimed receipt", receipt, err)
	}
	if pushes != 2 {
		t.Fatal(pushes)
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("untrusted executable ran", err)
	}
}

func TestGitHubObservationsRetainPRCommitAndExactCommentHash(t *testing.T) {
	head := strings.Repeat("a", 40)
	changed := strings.Repeat("b", 40)
	marker := Marker(strings.Repeat("c", 32))
	comment := "Reviewed text\n\n" + marker
	r := Record{Repo: t.TempDir(), Repository: "fixture/repo", Issue: 7, Branch: "hive/change", Base: "main", Head: head}
	g := GitHub{Client: issues.Client{Run: func(_, _, program string, args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		if program == "git" {
			if strings.Contains(command, "remote.origin.url") || strings.Contains(command, "remote.origin.pushurl") {
				return []byte("https://github.com/fixture/repo.git"), nil
			}
			return nil, nil
		}
		switch {
		case args[0] == "issue":
			return []byte(`{"number":7,"state":"OPEN"}`), nil
		case strings.Contains(command, "/git/ref/heads/"):
			branch := "main"
			if strings.Contains(command, "hive%2Fchange") {
				branch = "hive/change"
			}
			return json.Marshal(map[string]any{"ref": "refs/heads/" + branch, "object": map[string]string{"sha": head, "type": "commit"}})
		case strings.Contains(command, "/pulls"):
			return json.Marshal([]any{map[string]any{"number": 8, "draft": true, "head": map[string]any{"ref": "hive/change", "sha": changed, "repo": map[string]string{"full_name": "fixture/repo"}}, "base": map[string]string{"ref": "main"}}})
		case strings.Contains(command, "/comments"):
			return json.Marshal([]any{[]any{map[string]any{"id": 9, "body": comment}}})
		default:
			t.Fatal(args)
			return nil, nil
		}
	}}}
	observed, err := g.Observe(r, DraftPR, marker)
	if err != nil || observed.PRHeadSHA != changed {
		t.Fatal(observed, err)
	}
	if _, ok := confirmed(Plan{Action: DraftPR, Record: r}, observed); ok {
		t.Fatal("changed PR head accepted")
	}
	observed, err = g.Observe(r, Comment, marker)
	if err != nil || observed.CommentBodyHash != bodyHash(comment) {
		t.Fatal(observed, err)
	}
	if _, ok := confirmed(Plan{Action: Comment, Record: r, Body: comment}, observed); !ok {
		t.Fatal("exact comment not confirmed")
	}
	if _, ok := confirmed(Plan{Action: Comment, Record: r, Body: "different\n\n" + marker}, observed); ok {
		t.Fatal("marker-only confirmation")
	}
}

func TestGitHubPRTextUpdateSendsOnlyReviewedFieldsAndVerifiesReceipt(t *testing.T) {
	r := Record{Repo: t.TempDir(), Repository: "fixture/repo", Issue: 7, TaskID: "task", State: "open", Branch: "hive/change", Base: "main", Head: strings.Repeat("a", 40), CheckReady: true, CheckID: "check", CheckFingerprint: "revision"}
	currentTitle, currentBody, updated := "Original", "Original description", "2026-11-04T10:00:00Z"
	writes := 0
	badReceipt := false
	g := GitHub{Client: issues.Client{Run: func(_, input, program string, args ...string) ([]byte, error) {
		command := strings.Join(args, " ")
		if program == "git" {
			if strings.Contains(command, "remote.origin.") {
				return []byte("https://github.com/fixture/repo.git"), nil
			}
			return nil, nil
		}
		pr := func(title, body string) map[string]any {
			return map[string]any{"number": 8, "state": "open", "title": title, "body": body, "updated_at": updated, "head": map[string]any{"sha": r.Head, "ref": r.Branch, "repo": map[string]string{"full_name": r.Repository}}, "base": map[string]string{"ref": r.Base}}
		}
		switch {
		case args[0] == "issue":
			return []byte(`{"number":7,"state":"OPEN"}`), nil
		case strings.Contains(command, "/git/ref/heads/"):
			branch := r.Base
			if strings.Contains(command, "hive%2Fchange") {
				branch = r.Branch
			}
			return json.Marshal(map[string]any{"ref": "refs/heads/" + branch, "object": map[string]string{"sha": r.Head, "type": "commit"}})
		case strings.Contains(command, "--method PATCH"):
			writes++
			if !strings.Contains(command, "repos/fixture/repo/pulls/8 --input -") {
				t.Fatal("wrong target", command)
			}
			var fields map[string]string
			if json.Unmarshal([]byte(input), &fields) != nil || len(fields) != 2 || fields["title"] != "Reviewed title" || fields["body"] != "Reviewed body\nwith lines" {
				t.Fatal("unexpected mutation", input)
			}
			result := pr(fields["title"], fields["body"])
			if badReceipt {
				result["number"] = 9
			}
			return json.Marshal(result)
		case strings.Contains(command, "/pulls"):
			return json.Marshal([]any{pr(currentTitle, currentBody)})
		default:
			t.Fatal(program, args)
			return nil, nil
		}
	}}}
	observed, err := g.Observe(r, UpdatePR, "")
	if err != nil || observed.PRTitle != currentTitle || observed.PRBody != currentBody || observed.PRUpdated != updated {
		t.Fatal(observed, err)
	}
	p := Plan{Action: UpdatePR, Record: r, Remote: observed, Title: "Reviewed title", Body: "Reviewed body\nwith lines"}
	currentBody = "Concurrent edit"
	if _, err = g.Execute(p); err == nil || writes != 0 {
		t.Fatal("overwrote concurrent edit", err, writes)
	}
	currentBody = "Original description"
	receipt, err := g.Execute(p)
	if err != nil || writes != 1 || receipt.URL != observed.PRURL {
		t.Fatal(receipt, err, writes)
	}
	badReceipt = true
	if receipt, err = g.Execute(p); err == nil || receipt != (Receipt{}) {
		t.Fatal("accepted wrong receipt", receipt, err)
	}
}
