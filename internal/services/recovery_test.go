package services

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/workspace"
	"github.com/wailsapp/wails/v3/pkg/application"
)

func recoveryFixture(t *testing.T) (*RecoveryService, *workspace.Workspace) {
	t.Helper()
	if _, err := exec.LookPath("tmux"); err != nil {
		t.Skip("tmux unavailable")
	}
	w := &workspace.Workspace{Socket: fmt.Sprintf("hivemind-recovery-test-%d-%d", os.Getpid(), time.Now().UnixNano()), Config: "/dev/null", Session: "recovery"}
	term := NewTerminalService(w)
	s := newRecoveryService(filepath.Join(t.TempDir(), "workspace.json"), term, nil)
	t.Cleanup(func() { term.ServiceShutdown(); exec.Command("tmux", "-L", w.Socket, "kill-server").Run() })
	return s, w
}
func capture(t *testing.T, s *RecoveryService) {
	t.Helper()
	s.mu.Lock()
	s.captureLocked()
	problem := s.problem
	s.mu.Unlock()
	if problem != "" {
		t.Fatal(problem)
	}
}
func seed(t *testing.T, s *RecoveryService, es ...recovery.Entry) {
	t.Helper()
	snap := recovery.Snapshot{Version: recovery.Version, Entries: es}
	for i := range snap.Entries {
		snap.Entries[i].Pending = true
	}
	rev, err := recovery.Write(s.path, "", snap)
	if err != nil {
		t.Fatal(err)
	}
	s.snap, s.revision = snap, rev
}
func TestRecoverySurvivingTmuxAndStaleChoice(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	if err := w.Ensure(dir); err != nil {
		t.Fatal(err)
	}
	s.decided = true
	capture(t, s)
	old, _, _ := recovery.Read(s.path)
	// A new service models an app crash: no shutdown method was called.
	next := newRecoveryService(s.path, s.t, nil)
	st := next.State()
	if len(st.Items) != 1 || !st.Items[0].Available || !strings.Contains(st.Items[0].Status, "reattach") {
		t.Fatalf("%+v", st)
	}
	before, _ := w.Panes()
	result, err := next.Resume([]string{st.Items[0].ID}, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := w.Panes()
	if len(after) != len(before) || after[0].PID != before[0].PID || len(result.Tabs) != 1 {
		t.Fatalf("duplicated running process: %+v", result)
	}
	if _, err := next.Resume([]string{st.Items[0].ID}, st.Revision); err == nil {
		t.Fatal("stale action accepted")
	}
	got, _, _ := recovery.Read(s.path)
	if got.Entries[0].ID != old.Entries[0].ID {
		t.Fatal("identity lost")
	}
	next.t.ServiceShutdown()
	still, _ := w.Panes()
	if len(still) != len(before) || still[0].PID != before[0].PID {
		t.Fatal("clean close killed surviving tmux")
	}

}
func TestRecoveryRebootPartialAndRetryMissingFolder(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	seed(t, s,
		recovery.Entry{ID: "shell-one", Kind: "shell", Dir: dir, Pane: "%8", SourcePane: "%8", Group: "old/0", Server: "previous-boot", Title: "project", Active: true, WindowActive: true},
		recovery.Entry{ID: "missing", Kind: "shell", Dir: missing, Pane: "%9", SourcePane: "%9", Group: "old/0", Server: "previous-boot", Title: "missing"},
		recovery.Entry{ID: "process", Kind: "interrupted", Dir: dir, Pane: "%10", Server: "previous-boot", Title: "do not replay"})
	st := s.State()
	r, err := s.Resume([]string{"shell-one", "missing", "process"}, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	panes, _ := w.Panes()
	if len(panes) != 1 || len(r.State.Items) != 2 {
		t.Fatalf("%+v %+v", panes, r.State)
	}
	capture(t, s)
	st = s.State()
	if len(st.Items) != 2 {
		t.Fatal("partial save discarded failures")
	}
	if err := os.Mkdir(missing, 0700); err != nil {
		t.Fatal(err)
	}
	r, err = s.Resume([]string{"missing"}, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	panes, _ = w.Panes()
	if len(panes) != 2 || panes[0].Window != panes[1].Window || len(r.State.Items) != 1 {
		t.Fatalf("retry layout %+v %+v", panes, r.State)
	}
	if _, err = s.Remove("process", r.State.Revision); err != nil {
		t.Fatal(err)
	}
}
func TestRecoveryNoCommandsOrPromptsPersistedAndCleanClose(t *testing.T) {
	s, _ := recoveryFixture(t)
	s.decided = true
	term, err := s.t.Open(OpenRequest{Kind: "shell", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Remember(recovery.UI{Project: term.Dir, Active: term.ID, Tabs: []string{term.ID}}); err != nil {
		t.Fatal(err)
	}
	capture(t, s)
	b, _ := os.ReadFile(s.path)
	if strings.Contains(string(b), "argv") || strings.Contains(string(b), "prompt") {
		t.Fatalf("launch content persisted: %s", b)
	}
	s.t.ServiceShutdown()
	next := newRecoveryService(s.path, NewTerminalService(s.t.ws), nil)
	t.Cleanup(func() { next.t.ServiceShutdown() })
	st := next.State()
	if len(st.Items) != 1 || st.UI.Active != "tab/"+st.Items[0].ID || st.UI.Project != term.Dir {
		t.Fatalf("clean close lost layout: %+v", st)
	}
}
func TestRecoveryPeriodicCrashSnapshotAndFreshDoesNotKill(t *testing.T) {
	s, w := recoveryFixture(t)
	if err := w.Ensure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if len(st.Items) != 1 {
		t.Fatal(st)
	}
	before, _ := w.Panes()
	if _, err := s.Fresh(st.Revision); err != nil {
		t.Fatal(err)
	}
	after, _ := w.Panes()
	if after[0].PID != before[0].PID {
		t.Fatal("fresh altered a live pane")
	}
	if err := s.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	term, err := s.t.Open(OpenRequest{Kind: "shell", Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		snap, _, err := recovery.Read(s.path)
		if err == nil {
			for _, e := range snap.Entries {
				if e.Tab == term.ID {
					return
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no snapshot during use")
}
func TestRecoveryInvalidSnapshotAndMissingAgent(t *testing.T) {
	s, _ := recoveryFixture(t)
	os.WriteFile(s.path, []byte("broken"), 0600)
	s = newRecoveryService(s.path, s.t, nil)
	st := s.State()
	if !st.Invalid {
		t.Fatal(st)
	}
	if _, err := s.Resume(nil, st.Revision); err == nil {
		t.Fatal("invalid resumed")
	}
	if _, err := s.Fresh(st.Revision); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(s.path + ".invalid-*")
	if len(backups) != 1 {
		t.Fatal("invalid snapshot not preserved")
	}
	e := recovery.Entry{ID: "agent", Kind: "codex", Conversation: "known-id", Dir: t.TempDir()}
	t.Setenv("PATH", t.TempDir())
	it := s.item(e, nil, "")
	if it.Available || !strings.Contains(it.Status, "Agent unavailable") {
		t.Fatal(it)
	}
	e.Conversation = ""
	it = s.item(e, nil, "")
	if it.Available || !strings.Contains(it.Status, "no saved conversation") {
		t.Fatal(it)
	}
}

// An agent the registry does not know is reported as not restorable, never
// resumed with an empty command.
func TestRecoveryUnknownAgentIsNotRestorable(t *testing.T) {
	s, _ := recoveryFixture(t)
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "not-an-agent"), []byte("#!/bin/sh\n"), 0700)
	t.Setenv("PATH", bin)
	it := s.item(recovery.Entry{ID: "x", Kind: "not-an-agent", Conversation: "known-id", Dir: t.TempDir()}, nil, "")
	if it.Available || it.ContinueLatest != "" || !strings.Contains(it.Status, "cannot be restored") {
		t.Fatalf("%+v", it)
	}
}

func TestRecoveryUsesOnlySupportedConversationArguments(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	bin := t.TempDir()
	// Each resumed CLI writes separately: shell printf may perform multiple
	// writes, so a shared append log can interleave otherwise correct argv.
	logs := map[string]string{}
	// A fake login shell preserves the fixture PATH without sourcing profiles.
	login := filepath.Join(bin, "fixture-shell")
	os.WriteFile(login, []byte("#!/bin/sh\nPATH='"+bin+":/usr/bin:/bin'; export PATH\nexec /bin/sh -c \"$2\"\n"), 0700)
	t.Setenv("SHELL", login)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, kind := range []string{"claude", "codex", "copilot"} {
		log := filepath.Join(dir, kind+"-argv.log")
		logs[kind] = log
		os.WriteFile(filepath.Join(bin, kind), []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" >> '"+log+"'\nexec /bin/cat\n"), 0700)
	}
	seed(t, s,
		recovery.Entry{ID: "claude-chat", Kind: "claude", Dir: dir, Conversation: "saved-claude", Tab: "old-1"},
		recovery.Entry{ID: "codex-chat", Kind: "codex", Dir: dir, Conversation: "saved-codex", Pane: "%42", SourcePane: "%42", Group: "reboot/0", Server: "old-boot", Title: "Code"},
		recovery.Entry{ID: "copilot-chat", Kind: "copilot", Dir: dir, Conversation: "saved-copilot", Tab: "old-3"})
	st := s.State()
	r, err := s.Resume([]string{"claude-chat", "codex-chat", "copilot-chat"}, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.State.Items) != 0 || len(r.Tabs) != 3 {
		t.Fatalf("%+v", r)
	}
	expected := map[string]string{
		"claude":  "claude\n-r\nsaved-claude\n",
		"codex":   "codex\n--no-alt-screen\nresume\nsaved-codex\n",
		"copilot": "copilot\n--resume=saved-copilot\n",
	}
	deadline := time.Now().Add(3 * time.Second)
	for _, kind := range []string{"claude", "codex", "copilot"} {
		var b []byte
		for time.Now().Before(deadline) {
			b, _ = os.ReadFile(logs[kind])
			if strings.Contains(string(b), expected[kind]) {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !strings.Contains(string(b), expected[kind]) {
			out, _ := exec.Command("tmux", "-L", w.Socket, "capture-pane", "-p", "-t", "="+w.Session).CombinedOutput()
			t.Fatalf("missing %q in %s; pane: %s", expected[kind], b, out)
		}
	}
	panes, _ := w.Panes()
	if len(panes) != 1 {
		t.Fatal(panes)
	}
	// Simulate an app crash after tmux creation but before the success snapshot:
	// the old pending snapshot still recognizes the pane's durable marker.
	pending, _, _ := recovery.Read(s.path)
	for i := range pending.Entries {
		if pending.Entries[i].ID == "codex-chat" {
			pending.Entries[i].Pending = true
			pending.Entries[i].Server = "old-boot"
			pending.Entries[i].Pane = "%42"
		}
	}
	s.snap = pending
	r, err = s.Resume([]string{"codex-chat"}, s.revision)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := w.Panes()
	if len(after) != 1 || after[0].PID != panes[0].PID {
		t.Fatal("crash retry launched duplicate")
	}
}

func TestRecoveryShutdownIsIdempotent(t *testing.T) {
	s, _ := recoveryFixture(t)
	s.decided = true
	if _, err := s.t.Open(OpenRequest{Kind: "shell", Dir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	s.t.ServiceShutdown()
	s.ServiceShutdown()
	snap, _, err := recovery.Read(s.path)
	if err != nil || len(snap.Entries) != 1 {
		t.Fatalf("second shutdown lost saved tab: %+v %v", snap, err)
	}
}

func TestRecoveryCrossProcessLease(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	seed(t, s, recovery.Entry{ID: "one", Kind: "shell", Dir: dir, Pane: "%1", SourcePane: "%1", Group: "reboot/0", Server: "old"})
	release, err := recovery.Lease(s.path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Resume([]string{"one"}, s.revision)
	release()
	if err == nil {
		t.Fatal("concurrent recovery admitted")
	}
	panes, _ := w.Panes()
	if len(panes) != 0 {
		t.Fatal("started before recovery lease")
	}
}

func TestRecoveryRebootRestoresWindowsLayoutAndSelection(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	if err := w.Ensure(dir); err != nil {
		t.Fatal(err)
	}
	before, _ := w.Panes()
	first := before[0].ID
	if _, err := w.RunID(workspace.Place{Where: workspace.Right, Dir: dir, Target: first}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.RunID(workspace.Place{Where: workspace.Window, Dir: dir, Name: "second project"}); err != nil {
		t.Fatal(err)
	}
	if err := w.Select(first); err != nil {
		t.Fatal(err)
	}
	if _, err := s.t.OpenWorkspace(dir); err != nil {
		t.Fatal(err)
	}
	// The attached PTY reserves tmux's status row; use the same viewport on
	// both sides of the simulated reboot rather than comparing detached size.
	time.Sleep(50 * time.Millisecond)
	s.decided = true
	capture(t, s)
	saved, _, err := recovery.Read(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("tmux", "-L", w.Socket, "kill-server").Run(); err != nil {
		t.Fatal(err)
	}
	next := newRecoveryService(s.path, s.t, nil)
	st := next.State()
	ids := []string{}
	for _, e := range st.Items {
		ids = append(ids, e.ID)
	}
	r, err := next.Resume(ids, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.State.Items) != 0 {
		t.Fatal(r.State)
	}
	after, _ := w.Panes()
	if len(after) != 3 {
		t.Fatal(after)
	}
	mapped := map[string]string{}
	for _, old := range saved.Entries {
		for _, p := range after {
			if old.ID == p.Recovery {
				mapped[old.Pane] = p.ID
			}
		}
	}
	for _, old := range saved.Entries {
		for _, p := range after {
			if p.Recovery != old.ID {
				continue
			}
			expected, err := workspace.RemapLayout(old.Layout, mapped)
			if err != nil {
				t.Fatal(err)
			}
			if expected != p.Layout {
				t.Fatalf("layout = %s, want %s", p.Layout, expected)
			}
			if p.Active != old.Active || p.WindowActive != old.WindowActive {
				t.Fatalf("selection = %+v, was %+v", p, old)
			}
		}
	}
}

func TestRecoveryFailedAgentCanRetryWithoutDuplicatePane(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	bin := t.TempDir()
	fake := filepath.Join(bin, "codex")
	login := filepath.Join(bin, "fixture-shell")
	os.WriteFile(login, []byte("#!/bin/sh\nPATH='"+bin+":/usr/bin:/bin'; export PATH\nexec /bin/sh -c \"$2\"\n"), 0700)
	os.WriteFile(fake, []byte("#!/bin/sh\nexit 7\n"), 0700)
	t.Setenv("SHELL", login)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	seed(t, s, recovery.Entry{ID: "failed", Kind: "codex", Dir: dir, Conversation: "saved-id", Pane: "%42", SourcePane: "%42", Group: "old/0", Server: "old"})
	_, err := s.Resume([]string{"failed"}, s.revision)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		p, _ := w.Panes()
		if len(p) == 1 && p[0].Dead {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	capture(t, s)
	st := s.State()
	if len(st.Items) != 1 {
		t.Fatalf("failed launch vanished: %+v", st)
	}
	os.WriteFile(fake, []byte("#!/bin/sh\nexec /bin/cat\n"), 0700)
	_, err = s.Resume([]string{"failed"}, st.Revision)
	if err != nil {
		t.Fatal(err)
	}
	panes, _ := w.Panes()
	if len(panes) != 1 || panes[0].Dead {
		t.Fatalf("retry duplicated or left dead: %+v", panes)
	}
}

func TestRecoveryStableTabSelectionAcrossFreshRuntimeIDs(t *testing.T) {
	s, _ := recoveryFixture(t)
	dir := t.TempDir()
	seed(t, s, recovery.Entry{ID: "previous-tab", Kind: "shell", Dir: dir, Tab: "term-1"})
	st := s.State()
	if _, err := s.Fresh(st.Revision); err != nil {
		t.Fatal(err)
	}
	tab, err := s.t.Open(OpenRequest{Kind: "shell", Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if tab.ID != "term-1" {
		t.Fatal("fixture must reuse the old runtime ID")
	}
	if err := s.Remember(recovery.UI{Tabs: []string{tab.ID}, Active: tab.ID, Project: dir}); err != nil {
		t.Fatal(err)
	}
	capture(t, s)
	snap, _, err := recovery.Read(s.path)
	if err != nil {
		t.Fatal(err)
	}
	if snap.UI.Active == "tab/previous-tab" || snap.UI.Active == "term-1" {
		t.Fatal("new selection collides with deferred tab")
	}
	current := s.Current()
	if len(current.Tabs) != 1 || current.Tabs[0].SavedTab != snap.UI.Active {
		t.Fatalf("frontend reconnect lost selection: %+v", current)
	}
}

func TestRecoveryPollsTmuxWithoutFrontend(t *testing.T) {
	s, w := recoveryFixture(t)
	if err := w.Ensure(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	st := s.State()
	if _, err := s.Fresh(st.Revision); err != nil {
		t.Fatal(err)
	}
	if err := s.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	// A tmux keybinding or external tmux client changes layout without an RPC,
	// mutation wakeup or any frontend being connected.
	id, err := w.RunID(workspace.Place{Where: workspace.Window, Dir: t.TempDir(), Name: "external change"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		snap, _, err := recovery.Read(s.path)
		if err == nil {
			for _, e := range snap.Entries {
				if e.Pane == id {
					return
				}
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("tmux change was not persisted without a frontend")
}
