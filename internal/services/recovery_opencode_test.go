package services

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/agent/opencode/octest"
	"github.com/Andr0id88/hivemind/internal/agent/sqlsnap"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/store"
)

// An opencode session id read from the process's own command line is kept;
// a process without one is matched, like the other agents' (not agy's), to
// the one opencode session in its folder.
func TestRecoveryMatchesOpencodeSessions(t *testing.T) {
	now := time.Now()
	const named = "ses_da893ce6effe1hA1QN0nYNBHz0"
	rows := []store.SessionInfo{
		{Agent: "opencode", ID: "ses_onlyoneinthisfolder0000", Project: "/q", LastPrompt: now},
	}
	procs := []live.Proc{
		{PID: 1, Agent: "opencode", Cwd: "/p", TTY: "/dev/pts/1", Start: now.Add(-time.Minute), Session: named},
		{PID: 2, Agent: "opencode", Cwd: "/q", TTY: "/dev/pts/2", Start: now.Add(-time.Minute)},
	}
	byTTY := matchSessions(procs, rows)
	if got := byTTY["/dev/pts/1"].Session; got != named {
		t.Errorf("from the command line: %q", got)
	}
	if got := byTTY["/dev/pts/2"].Session; got != "ses_onlyoneinthisfolder0000" {
		t.Errorf("by folder: %q", got)
	}
}

// An interrupted opencode terminal resumes its session by id; one whose id
// is unknown offers opencode's own --continue as an explicit choice.
func TestRecoveryOpencodeResumesOrOffersContinue(t *testing.T) {
	s, _ := recoveryFixture(t)
	fakeAgents(t, t.TempDir(), "opencode")
	dir := t.TempDir()
	if it := s.item(recovery.Entry{ID: "oc", Kind: "opencode", Dir: dir, Conversation: "ses_da893ce6effe1hA1QN0nYNBHz0"}, nil, ""); !it.Available {
		t.Errorf("with id: %+v", it)
	}
	if it := s.item(recovery.Entry{ID: "oc", Kind: "opencode", Dir: dir, Conversation: "--help"}, nil, ""); it.Available || it.ContinueLatest != "" {
		t.Errorf("invalid id offered for recovery: %+v", it)
	}
	it := s.item(recovery.Entry{ID: "oc", Kind: "opencode", Dir: dir}, nil, "")
	if it.Available || it.ContinueLatest != "Continue the latest opencode conversation in this folder" {
		t.Errorf("without id: %+v", it)
	}
}

// A new opencode tab starts on a session id Hivemind picked, and recovery
// keeps that id for the tab from the moment it opens.
func TestNewOpencodeTabNamesItsSession(t *testing.T) {
	logs := t.TempDir()
	fakeAgents(t, logs, "opencode")
	s := NewTerminalService(nil)
	defer s.ServiceShutdown()
	sess, err := s.Open(OpenRequest{Kind: "opencode", Dir: t.TempDir(), Prompt: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	s.metadataMu.Lock()
	id := s.metadata[sess.ID].Resume
	s.metadataMu.Unlock()
	if !regexp.MustCompile(`^ses_[A-Za-z0-9]{26}$`).MatchString(id) {
		t.Fatalf("recorded session %q", id)
	}
	file := filepath.Join(logs, "opencode-argv.log")
	deadline := time.Now().Add(3 * time.Second)
	var b []byte
	for time.Now().Before(deadline) {
		if b, _ = os.ReadFile(file); strings.Contains(string(b), "--prompt") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if want := "--session\n" + id + "\n--prompt\nhi\n"; !strings.HasSuffix(string(b), want) {
		t.Errorf("argv %q, want it to end %q", b, want)
	}
}

// OpenCode creates a fresh session for a missing --session ID. Checking
// that the database exists cannot tell us whether Resume will work.
func TestRecoveryOpencodeChecksTheSavedConversation(t *testing.T) {
	hub, dir := agyHub(t)
	s, _ := recoveryFixture(t)
	s.hub = hub
	fakeAgents(t, t.TempDir(), "opencode")
	db := ocIngest(t, hub, dir)
	e := recovery.Entry{ID: "oc", Kind: "opencode", Dir: dir, Conversation: "ses_a"}
	if it := s.item(e, nil, ""); !it.Available {
		t.Fatalf("present: %+v", it)
	}
	conn := octest.Open(t, filepath.Dir(db))
	octest.Exec(t, conn, "DELETE FROM session_v2")
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if it := s.item(e, nil, ""); it.Available || !strings.Contains(it.Status, "unavailable") {
		t.Fatalf("deleted: %+v", it)
	}
}

func TestRecoveryOpencodeUnusableDatabases(t *testing.T) {
	hub, dir := agyHub(t)
	s, _ := recoveryFixture(t)
	s.hub = hub
	fakeAgents(t, t.TempDir(), "opencode")
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", home)
	data := filepath.Join(home, "opencode")
	if err := os.Mkdir(data, 0700); err != nil {
		t.Fatal(err)
	}
	e := recovery.Entry{ID: "oc", Kind: "opencode", Dir: dir, Conversation: "ses_example123"}
	octest.BuildV1DB(t, data)
	if it := s.item(e, nil, ""); it.Available || !strings.Contains(it.Status, "OpenCode 2") || strings.Contains(it.Status, "retry") {
		t.Errorf("incompatible database: %+v", it)
	}
	if err := os.WriteFile(filepath.Join(data, "opencode.db"), []byte("invalid sqlite database"), 0600); err != nil {
		t.Fatal(err)
	}
	if it := s.item(e, nil, ""); it.Available || !strings.Contains(it.Status, "database") || strings.Contains(it.Status, "retry") {
		t.Errorf("corrupt database: %+v", it)
	}
}

func TestRecoveryOpencodeRetriesConcurrentWrites(t *testing.T) {
	hub, dir := agyHub(t)
	s, _ := recoveryFixture(t)
	s.hub = hub
	fakeAgents(t, t.TempDir(), "opencode")
	db := ocIngest(t, hub, dir)
	previous := sqlsnap.AfterCopy
	t.Cleanup(func() { sqlsnap.AfterCopy = previous })
	stamp := time.Now()
	sqlsnap.AfterCopy = func(path string) {
		if path == db {
			stamp = stamp.Add(time.Second)
			if err := os.Chtimes(path, stamp, stamp); err != nil {
				t.Fatal(err)
			}
		}
	}
	sqlsnap.AfterCopy(db) // invalidate the snapshot cached by ingestion
	e := recovery.Entry{ID: "oc", Kind: "opencode", Dir: dir, Conversation: "ses_a"}
	if it := s.item(e, nil, ""); it.Available || !strings.Contains(it.Status, "retry") {
		t.Errorf("database changed during snapshot: %+v", it)
	}
	sqlsnap.AfterCopy = previous
	if it := s.item(e, nil, ""); !it.Available {
		t.Errorf("stable database: %+v", it)
	}
}

// An OpenCode installed by its own installer may be absent from both the
// desktop and the login shell's PATH. Every command should still use the
// executable that Probe advertised.
func TestOpencodeInstallerWithoutPATH(t *testing.T) {
	health, home := healthFixture(t)
	bin := filepath.Join(home, ".opencode", "bin", "opencode")
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
case "$1" in
  --version) echo "opencode v2.5.0"; echo probed > "$HOME/probed" ;;
  run) echo '{"type":"text","part":{"messageID":"msg1","text":"reviewed"}}' ;;
  *) printf '%s\n' "$0" "$@" ;;
esac
`
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("SHELL", "/bin/false")
	item := healthItem(t, health.Get(), "agent-opencode")
	if item.Status != "ok" || item.Path != bin {
		t.Errorf("health: %+v", item)
	}
	if _, err := os.Stat(filepath.Join(home, "probed")); !os.IsNotExist(err) {
		t.Fatal("health executed the installed binary")
	}
	if probe := opencode.New().Probe(t.Context()); probe.Binary != bin || probe.Version != "2.5.0" {
		t.Fatalf("probe: %+v", probe)
	}
	dir := t.TempDir()
	const session = "ses_123456789"
	svc := &RecoveryService{}
	if got := svc.item(recovery.Entry{Kind: "opencode", Dir: dir, Conversation: session}, nil, ""); !got.Available {
		t.Errorf("recovery: %+v", got)
	}
	if got := svc.item(recovery.Entry{Kind: "opencode", Dir: dir}, nil, ""); got.ContinueLatest == "" {
		t.Errorf("continue: %+v", got)
	}
	for _, tc := range []struct {
		request launch.Request
		want    string
	}{
		{launch.Request{Kind: "opencode", Dir: dir, Prompt: "check"}, "--prompt\ncheck"},
		{launch.Request{Kind: "opencode", Dir: dir, Continue: true}, "--continue"},
		{launch.Request{Kind: "opencode", Dir: dir, Resume: session}, "--session\n" + session},
	} {
		spec, err := launch.Terminal(tc.request, "/bin/sh", home)
		if err != nil {
			t.Fatal(err)
		}
		// Exercise the generated shell command without sourcing host profiles.
		out, err := exec.Command("/bin/sh", "-c", spec.Argv[2]).CombinedOutput()
		if err != nil || string(out) != bin+"\n"+tc.want+"\n" {
			t.Errorf("terminal %q: %q, %v", tc.want, out, err)
		}
	}
	runner := &hive.Runner{Store: t.TempDir(), OpencodeConfig: t.TempDir()}
	run, err := runner.Start(hive.Spec{Agent: "opencode", Dir: dir, Model: "local/test", Prompt: "review"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result, err := runner.Wait(ctx, run.ID)
	if err != nil || result.Status != hive.Done || result.Output != "reviewed" || result.Argv[0] != bin {
		t.Fatalf("headless: %+v, %v", result, err)
	}
}
