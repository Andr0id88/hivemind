package commands

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestMask(t *testing.T) {
	for in, gone := range map[string]string{
		`curl -H "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abc" https://x`: "eyJhbGci",
		`export GITHUB_TOKEN=ghp_abcdefghijklmnopqrstuvwxyz0123456789`:                       "ghp_abc",
		`mysql --password=hunter2 -u root`:                                                   "hunter2",
		`PASSWORD='s3cr3t pass' ./run`:                                                       "s3cr3t",
		`git clone https://user:tok3n@git.example.com/x.git`:                                 "tok3n",
		`aws s3 ls # AKIAABCDEFGHIJKLMNOP`:                                                   "AKIAABCDEFGHIJKLMNOP",
		`vault login s.Q3k9xLmN2pR8vT4wY7zB1cD5fG0hJ6kE`:                                     "Q3k9xLmN2pR8vT4wY7zB1cD5fG0hJ6kE",
	} {
		out := Mask(in)
		if strings.Contains(out, gone) || !strings.Contains(out, "•••") {
			t.Errorf("Mask(%q) = %q", in, out)
		}
	}
	for _, keep := range []string{"git checkout 3f9a0c1d2e4b5a6f7e8d9c0b1a2f3e4d5c6b7a8f", "kubectl get pods -n kube-system", "go test ./internal/store/...",
		"grep -rn token= internal/", `git commit -m "Fix token: refresh it"`, "git log 3f2a1b9c8d7e6f50..HEAD",
		"cat ~/.codex/sessions/rollout-2026-10-01T10-00-00-0199aaaa-0000-7000-8000-000000000001.jsonl", "docker rm 0199aaaa-0000-7000-8000-000000000001"} {
		if got := Mask(keep); got != keep {
			t.Errorf("Mask(%q) = %q", keep, got)
		}
	}
}

func TestRisky(t *testing.T) {
	m, err := NewMatcher(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"rm -rf build", "rm -fr /tmp/x", "rm -Rf x", "rm -r -f x", "rm --recursive --force x", "kubectl delete pod x",
		"kubectl -n foo apply -f x.yaml", "kubectl --context admin@demo-cluster delete ns x", "k delete pod x", "oc delete project x", "kubectl set image deploy/x a=b",
		"kubectl exec -it x -- sh", "git push --force origin main", "git push -f", "git push origin +main", "sudo dnf install x", `bash -c "sudo reboot"`,
		"cd x && sudo make install", "helm upgrade x y", "talosctl reset -n 10.0.0.1", "git reset --hard HEAD~1", "dd if=/dev/zero of=/dev/sda",
		"find . -name '*.o' -delete", "chmod -R 777 /srv", "tofu apply"} {
		if _, ok := m.Match(s); !ok {
			t.Errorf("%q is risky", s)
		}
	}
	for _, s := range []string{"kubectl get pods", "git push origin main", "rm file.txt", "helm list", "git status", "echo sudoku",
		"kubectl get pods --selector=label=x", "kubectl get pod web-create-1", "kubectl get pods | grep delete", "kubectl auth can-i delete pods",
		"kubectl apply --dry-run=server -f x.yaml", "helm upgrade --dry-run x y", "grep -rn sudo /etc", "man sudo", "kubectl logs x && echo create"} {
		if p, ok := m.Match(s); ok {
			t.Errorf("%q is not risky (matched %s)", s, p)
		}
	}
	// A dry run excuses only its own command, not the rest of the line.
	for _, s := range []string{"kubectl apply --dry-run=server -f x.yaml && rm -rf build", "echo --dry-run && kubectl delete namespace x",
		"helm upgrade --dry-run x y; helm upgrade x y", "kubectl diff -f x.yaml | kubectl apply --dry-run=client -f - ; kubectl delete pod x"} {
		if _, ok := m.Match(s); !ok {
			t.Errorf("%q is risky: the dry run is another command", s)
		}
	}
	for _, s := range []string{"kubectl apply -f x.yaml --dry-run=server && kubectl get pods", "make && kubectl delete pod x --dry-run=client"} {
		if p, ok := m.Match(s); ok {
			t.Errorf("%q is not risky (matched %s)", s, p)
		}
	}
	own2, _ := NewMatcher([]string{`\bterraform\s+destroy\b`})
	if _, ok := own2.Match("echo --dry-run ; terraform destroy"); !ok {
		t.Error("own patterns are not skipped by a dry run elsewhere in the line")
	}
	if _, err := NewMatcher([]string{"("}); err == nil {
		t.Error("a broken pattern")
	}
	own, _ := NewMatcher([]string{`\bterraform\s+destroy\b`})
	if _, ok := own.Match("terraform destroy"); !ok {
		t.Error("own pattern")
	}
	if _, ok := own.Match("rm -rf x"); ok {
		t.Error("own patterns replace the defaults")
	}
}

func TestSearch(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	var evs []agent.Event
	for i := 0; i < 50; i++ {
		evs = append(evs, agent.Command{Agent: "codex", Key: fmt.Sprint("s/", i), Session: "s", Dir: "/r", At: at.Add(time.Duration(i) * time.Second), Text: "go test ./...", Tool: "exec_command"})
	}
	evs = append(evs,
		agent.Command{Agent: "claude", Key: "a/1", Session: "a", Dir: "/p", At: at, Text: "kubectl delete pod web-1 --token=abcdef0123456789", Tool: "Bash"},
		agent.CommandResult{Agent: "claude", Key: "a/1", Exit: -1, Failed: true})
	st.Apply("f", store.FileState{Size: 1, Offset: 1}, evs)
	m, _ := NewMatcher(nil)
	risky, _ := Search(st, Query{Risky: true, Limit: 5}, m)
	if len(risky) != 1 || risky[0].Risky == "" || strings.Contains(risky[0].Text, "abcdef0123456789") || risky[0].Failed == nil || !*risky[0].Failed {
		t.Fatalf("risky = %+v (fifty newer harmless commands must not crowd it out; masked)", risky)
	}
	if got, _ := Search(st, Query{Text: `"delete pod"`}, m); len(got) != 1 {
		t.Errorf("phrase = %+v", got)
	}
	if got, _ := Search(st, Query{Text: "pod delete", Agent: "codex"}, m); len(got) != 0 {
		t.Errorf("agent filter = %+v", got)
	}
	if Terms(`kubectl "delete pod" -n x`)[1] != "delete pod" {
		t.Error("terms")
	}
}

func TestRiskyReachesPastManyNewerCommands(t *testing.T) {
	st, _ := store.Open(filepath.Join(t.TempDir(), "c.db"))
	defer st.Close()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	evs := []agent.Event{agent.Command{Agent: "claude", Key: "old", Session: "s", At: at, Text: "kubectl delete ns prod", Tool: "Bash"}}
	for i := 0; i < 25000; i++ {
		evs = append(evs, agent.Command{Agent: "claude", Key: fmt.Sprint("n", i), Session: "s", At: at.Add(time.Duration(i+1) * time.Second), Text: "ls", Tool: "Bash"})
	}
	st.Apply("f", store.FileState{Size: 1, Offset: 1}, evs)
	m, _ := NewMatcher(nil)
	if got, _ := Search(st, Query{Risky: true, Limit: 10}, m); len(got) != 1 || got[0].Text != "kubectl delete ns prod" {
		t.Errorf("= %+v", got)
	}
}

func TestStatusPagesAndCounts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	st.Apply("f", store.FileState{Size: 1, Offset: 1}, []agent.Event{
		agent.Command{Agent: "claude", Key: "old", Session: "s", Dir: "/p", At: at.Add(-48 * time.Hour), Text: "rm -rf old", Tool: "Bash"},
		agent.Command{Agent: "claude", Key: "a", Session: "s", Dir: "/p", At: at, Text: "make", Tool: "Bash"},
		agent.Command{Agent: "claude", Key: "b", Session: "s", Dir: "/p", At: at.Add(time.Second), Text: "go test", Tool: "Bash"},
		agent.Command{Agent: "claude", Key: "c", Session: "s", Dir: "/p", At: at.Add(2 * time.Second), Text: "kubectl delete pod x", Tool: "Bash"},
		agent.Command{Agent: "claude", Key: "d", Session: "s", Dir: "/p", At: at.Add(3 * time.Second), Text: "sudo reboot", Tool: "Bash"},
		agent.CommandResult{Agent: "claude", Key: "b", Exit: 1, Failed: true},
		agent.CommandResult{Agent: "claude", Key: "d", Exit: -1, Blocked: true},
	})
	m, _ := NewMatcher(nil)
	keys := func(vs []View) string {
		var k []string
		for _, v := range vs {
			k = append(k, v.Key)
		}
		return strings.Join(k, ",")
	}
	since := at.Add(-time.Hour)
	for status, want := range map[string]string{"": "d,c,b,a", "failed": "b", "blocked": "d", "risky": "d,c"} {
		if got, _ := Search(st, Query{Since: since, Status: status}, m); keys(got) != want {
			t.Errorf("status %q = %s, want %s", status, keys(got), want)
		}
	}
	// The CLI's --risky is the risky status.
	if got, _ := Search(st, Query{Since: since, Risky: true}, m); keys(got) != "d,c" {
		t.Errorf("risky = %s", keys(got))
	}
	page, _ := Search(st, Query{Since: since, Limit: 3}, m)
	l := page[len(page)-1]
	rest, _ := Search(st, Query{Since: since, Before: &store.CommandCursor{At: l.At, Agent: l.Agent, Key: l.Key}}, m)
	if keys(page) != "d,c,b" || keys(rest) != "a" {
		t.Errorf("pages = %s | %s", keys(page), keys(rest))
	}
	// Counts are for the query without its status, so each can be a filter.
	c, err := Count(st, Query{Since: since, Status: "failed"}, m)
	if err != nil || c != (Counts{Total: 4, Failed: 1, Blocked: 1, Risky: 2}) {
		t.Errorf("counts = %+v, %v", c, err)
	}
	if c, _ := Count(st, Query{}, m); c.Total != 5 || c.Risky != 3 {
		t.Errorf("all-time counts = %+v", c)
	}
	if _, err := Search(st, Query{Status: "nope"}, m); err == nil {
		t.Error("an unknown status is an error")
	}
}

// A command's text never changes, so the matcher remembers its answers: the
// same answer again, from any number of goroutines at once.
func TestMatchRemembersAndIsSafeToShare(t *testing.T) {
	m, _ := NewMatcher(nil)
	lines := []string{"rm -rf build", "ls", "kubectl apply --dry-run=server -f x && kubectl delete pod y", "kubectl get pods"}
	want := map[string]string{}
	for _, l := range lines {
		p, _ := m.Match(l)
		want[l] = p
	}
	if m.Remembered() != len(lines) {
		t.Errorf("remembered %d, want %d", m.Remembered(), len(lines))
	}
	done := make(chan bool)
	for range 8 {
		go func() {
			for range 200 {
				for _, l := range lines {
					if p, ok := m.Match(l); p != want[l] || ok != (want[l] != "") {
						t.Errorf("%q = %q", l, p)
					}
				}
			}
			done <- true
		}()
	}
	for range 8 {
		<-done
	}
}

func TestSearchWithFileWrites(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	st.Apply("f", store.FileState{Size: 1, Offset: 1}, []agent.Event{
		agent.Command{Agent: "claude", Key: "c1", Session: "s", Dir: "/p", At: at, Text: "rm -rf build", Tool: "Bash"},
		agent.FileWrite{Agent: "claude", Key: "w1", Session: "s", Path: "/p/main.go", At: at.Add(time.Second), Tool: "Edit"},
		agent.Command{Agent: "claude", Key: "c2", Session: "s", Dir: "/p", At: at.Add(2 * time.Second), Text: "go test", Tool: "Bash"},
	})
	m, _ := NewMatcher(nil)
	keys := func(vs []View) string {
		var k []string
		for _, v := range vs {
			k = append(k, v.Kind+":"+v.Key)
		}
		return strings.Join(k, ",")
	}
	// Commands only unless asked: the CLI's hive commands stays commands.
	if got, _ := Search(st, Query{}, m); keys(got) != "c:c2,c:c1" {
		t.Errorf("default = %s", keys(got))
	}
	if got, _ := Search(st, Query{Writes: true}, m); keys(got) != "c:c2,w:w1,c:c1" {
		t.Errorf("with writes = %s", keys(got))
	}
	if got, _ := Search(st, Query{Status: "writes"}, m); keys(got) != "w:w1" || got[0].Text != "/p/main.go" {
		t.Errorf("writes = %+v", got)
	}
	// A risky filter is the commands': a write is never risky.
	if got, _ := Search(st, Query{Writes: true, Status: "risky"}, m); keys(got) != "c:c1" {
		t.Errorf("risky = %s", keys(got))
	}
	if c, _ := Count(st, Query{Writes: true}, m); c != (Counts{Total: 2, Risky: 1, Writes: 1}) {
		t.Errorf("counts = %+v", c)
	}
	// Writes are counted even when the rows asked for are commands only.
	if c, _ := Count(st, Query{}, m); c.Writes != 1 {
		t.Errorf("counts without writes = %+v", c)
	}
	page, _ := Search(st, Query{Writes: true, Limit: 2}, m)
	l := page[1]
	rest, _ := Search(st, Query{Writes: true, Before: &store.CommandCursor{At: l.At, Agent: l.Agent, Kind: l.Kind, Key: l.Key}}, m)
	if keys(rest) != "c:c1" {
		t.Errorf("next page = %s", keys(rest))
	}
}
