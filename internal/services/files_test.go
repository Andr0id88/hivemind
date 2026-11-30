package services

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/changes"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/store"
)

func TestSessionFilesDiffOnlyWhatTheSessionWrote(t *testing.T) {
	r := t.TempDir()
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "start"}} {
		cmd := exec.Command("git", append([]string{"-C", r}, a...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
	}
	os.WriteFile(filepath.Join(r, "a.go"), []byte("package a\n"), 0o644)
	os.WriteFile(filepath.Join(r, "secret.env"), []byte("TOKEN=x\n"), 0o644)
	st, err := store.Open(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	at := time.Now().Add(-time.Minute)
	st.Apply("f", store.FileState{Size: 1, Offset: 1}, []agent.Event{
		agent.Prompt{Agent: "claude", Key: "p", Session: "s1", Project: r, At: at, Text: "add a"},
		agent.FileWrite{Agent: "claude", Key: "w1", Session: "s1", Path: filepath.Join(r, "a.go"), At: at, Tool: "Write"},
		agent.FileWrite{Agent: "codex", Key: "c@0", Session: "x9", Path: filepath.Join(r, "a.go"), At: at, Tool: "apply_patch"},
	})
	s := &SessionsService{hub: &overview.Hub{Store: st}}
	repos, err := s.Files("claude", "s1")
	if err != nil || len(repos) != 1 || repos[0].Root != r || repos[0].Files[0].Path != "a.go" {
		t.Fatalf("%v %+v", err, repos)
	}
	d, err := s.FileDiff("claude", "s1", filepath.Join(r, "a.go"))
	if err != nil || d.Kind != changes.Working || !strings.Contains(d.Text, "+package a") {
		t.Errorf("diff %v %+v", err, d)
	}
	// A file the session never wrote is not read, though it is in the repo.
	if _, err := s.FileDiff("claude", "s1", filepath.Join(r, "secret.env")); err == nil {
		t.Error("diffed a file the session never wrote")
	}
	ws, err := s.Writers(filepath.Join(r, "a.go"))
	if err != nil || len(ws) != 2 || ws[0].Project == "" && ws[1].Project == "" {
		t.Errorf("writers %v %+v", err, ws)
	}
}
