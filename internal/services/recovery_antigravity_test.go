package services

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/recovery"
	"github.com/Andr0id88/hivemind/internal/store"
)

// fakeAgents puts fake agent CLIs first on PATH, each logging its argv to
// <log>/<name>-argv.log and then waiting, and a login shell that keeps
// that PATH without sourcing a profile.
func fakeAgents(t *testing.T, log string, names ...string) {
	t.Helper()
	fakeAgentsAfter(t, log, "0", names...)
}

// fakeAgentsAfter is fakeAgents whose login shell waits delay seconds
// before it runs the agent, as a slow machine does: meanwhile the pane's
// command is the shell, and no agent process can be observed.
func fakeAgentsAfter(t *testing.T, log, delay string, names ...string) {
	t.Helper()
	bin := t.TempDir()
	login := filepath.Join(bin, "fixture-shell")
	os.WriteFile(login, []byte("#!/bin/sh\nPATH='"+bin+":/usr/bin:/bin'; export PATH\nsleep "+delay+"\nexec /bin/sh -c \"$2\"\n"), 0700)
	for _, n := range names {
		os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" >> '"+filepath.Join(log, n+"-argv.log")+"'\nexec /bin/cat\n"), 0700)
	}
	t.Setenv("SHELL", login)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

func waitArgv(t *testing.T, file, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var b []byte
	for time.Now().Before(deadline) {
		if b, _ = os.ReadFile(file); strings.Contains(string(b), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s holds %q, want %q", file, b, want)
}

// A conversation id Hivemind is certain of is resumed like any other agent's.
func TestRecoveryResumesACertainAntigravityConversation(t *testing.T) {
	s, _ := recoveryFixture(t)
	dir := t.TempDir()
	fakeAgents(t, dir, "agy")
	seed(t, s, recovery.Entry{ID: "agy-chat", Kind: "gemini", Dir: dir, Conversation: "saved-agy", Tab: "old-1"})
	st := s.State()
	if len(st.Items) != 1 || !st.Items[0].Available || st.Items[0].ContinueLatest != "" {
		t.Fatalf("%+v", st.Items)
	}
	r, err := s.Resume([]string{"agy-chat"}, st.Revision)
	if err != nil || len(r.Tabs) != 1 || len(r.State.Items) != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	waitArgv(t, filepath.Join(dir, "agy-argv.log"), "agy\n--conversation\nsaved-agy\n")
}

// Without a certain conversation id, the item says so and
// offers continuing agy's latest conversation in the folder as an explicit
// choice. Resume never runs it, automatic recovery included.
func TestRecoveryAntigravityWithoutCertainIDOffersOnlyAnExplicitContinue(t *testing.T) {
	s, w := recoveryFixture(t)
	dir, other := t.TempDir(), t.TempDir()
	logs := t.TempDir()
	fakeAgents(t, logs, "agy", "claude")
	seed(t, s,
		recovery.Entry{ID: "agy-tab", Kind: "gemini", Dir: dir, Tab: "old-1", Title: "agy tab"},
		recovery.Entry{ID: "agy-pane", Kind: "gemini", Dir: other, Pane: "%42", SourcePane: "%42", Group: "old/0", Server: "old-boot", Title: "agy pane"},
		recovery.Entry{ID: "claude-unknown", Kind: "claude", Dir: dir, Tab: "old-2"})
	st := s.State()
	items := map[string]RecoveryItem{}
	for _, it := range st.Items {
		items[it.ID] = it
	}
	for _, id := range []string{"agy-tab", "agy-pane"} {
		it := items[id]
		if it.Available || it.ContinueLatest != "Continue the latest Gemini conversation in this folder" || !strings.Contains(it.Status, "not known for certain") {
			t.Errorf("%s: %+v", id, it)
		}
	}
	// The other agents' items are unchanged: no continue offered.
	if c := items["claude-unknown"]; c.Available || c.ContinueLatest != "" || c.Status != "Interrupted agent · no saved conversation ID" {
		t.Errorf("claude: %+v", c)
	}
	// Resume, as automatic recovery calls it, starts nothing for them.
	r, err := s.Resume([]string{"agy-tab", "agy-pane", "claude-unknown"}, st.Revision)
	if err != nil || len(r.Tabs) != 0 || len(r.State.Items) != 3 {
		t.Fatalf("resume: %+v %v", r, err)
	}
	if panes, _ := w.Panes(); len(panes) != 0 {
		t.Fatalf("resume started panes: %+v", panes)
	}
	if _, err := os.Stat(filepath.Join(logs, "agy-argv.log")); err == nil {
		t.Fatal("resume ran agy")
	}
	// Continue is refused for an item that does not offer it.
	if _, err := s.ContinueLatest("claude-unknown", r.State.Revision); err == nil {
		t.Fatal("continue accepted for claude")
	}
	// The explicit choice: agy -c, in a tab and in a workspace pane.
	r, err = s.ContinueLatest("agy-tab", s.State().Revision)
	if err != nil || len(r.Tabs) != 1 || r.Tabs[0].Kind != "gemini" {
		t.Fatalf("continue tab: %+v %v", r, err)
	}
	waitArgv(t, filepath.Join(logs, "agy-argv.log"), "agy\n-c\n")
	r, err = s.ContinueLatest("agy-pane", s.State().Revision)
	if err != nil {
		t.Fatalf("continue pane: %v", err)
	}
	panes, _ := w.Panes()
	if len(panes) != 1 {
		t.Fatalf("panes %+v", panes)
	}
	if len(r.State.Items) != 1 || r.State.Items[0].ID != "claude-unknown" {
		t.Fatalf("left %+v", r.State.Items)
	}
	var b []byte
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && strings.Count(string(b), "agy\n-c\n") < 2; time.Sleep(20 * time.Millisecond) {
		b, _ = os.ReadFile(filepath.Join(logs, "agy-argv.log"))
	}
	if strings.Count(string(b), "agy\n-c\n") != 2 || strings.Contains(string(b), "--conversation") {
		t.Fatalf("agy argv log %q", b)
	}
	// Still unknown after a continue: the saved entries keep their kind
	// with no id, so the next recovery offers the same explicit choice.
	capture(t, s)
	snap, _, _ := recovery.Read(s.path)
	kinds := 0
	for _, e := range snap.Entries {
		if e.Kind == "gemini" {
			kinds++
			if e.Conversation != "" {
				t.Errorf("guessed id %+v", e)
			}
		}
	}
	if kinds != 2 {
		t.Fatalf("antigravity entries after capture: %+v", snap.Entries)
	}
}

// Two id-less Gemini items in one folder would both continue the same
// latest conversation, in two agy processes: only one offers it, and the
// other says where it is offered.
func TestRecoveryOffersContinueLatestOncePerFolder(t *testing.T) {
	s, _ := recoveryFixture(t)
	dir, other := t.TempDir(), t.TempDir()
	logs := t.TempDir()
	fakeAgents(t, logs, "agy")
	seed(t, s,
		recovery.Entry{ID: "agy-a", Kind: "gemini", Dir: dir, Tab: "old-1", Title: "agy one"},
		recovery.Entry{ID: "agy-b", Kind: "gemini", Dir: dir + "/", Tab: "old-2", Title: "agy two"},
		recovery.Entry{ID: "agy-c", Kind: "gemini", Dir: other, Tab: "old-3", Title: "agy three"})
	st := s.State()
	items := map[string]RecoveryItem{}
	for _, it := range st.Items {
		items[it.ID] = it
	}
	const offer = "Continue the latest Gemini conversation in this folder"
	if it := items["agy-a"]; it.ContinueLatest != offer {
		t.Errorf("first in the folder: %+v", it)
	}
	if it := items["agy-c"]; it.ContinueLatest != offer {
		t.Errorf("another folder: %+v", it)
	}
	b := items["agy-b"]
	if b.ContinueLatest != "" || b.Available || !strings.Contains(b.Status, `already offered on "agy one"`) {
		t.Errorf("second in the folder: %+v", b)
	}
	if _, err := s.ContinueLatest("agy-b", st.Revision); err == nil {
		t.Fatal("continue accepted for the second item in the folder")
	}
}

// Once one item has continued the folder's latest Gemini conversation, the
// other id-less item there neither offers nor accepts it: it would open
// the same conversation in a second agy process. Its status names the item
// that continued it, and a capture of the running workspace keeps that.
func TestRecoveryContinueLatestOnceAfterTheFirstContinued(t *testing.T) {
	s, _ := recoveryFixture(t)
	dir := t.TempDir()
	logs := t.TempDir()
	fakeAgents(t, logs, "agy")
	seed(t, s,
		recovery.Entry{ID: "agy-a", Kind: "gemini", Dir: dir, Tab: "old-1", Title: "agy one"},
		recovery.Entry{ID: "agy-b", Kind: "gemini", Dir: dir, Tab: "old-2", Title: "agy two"})
	r, err := s.ContinueLatest("agy-a", s.State().Revision)
	if err != nil || len(r.Tabs) != 1 {
		t.Fatalf("continue a: %+v %v", r, err)
	}
	check := func(when, aTitle string, items []RecoveryItem) {
		t.Helper()
		if len(items) != 1 || items[0].ID != "agy-b" {
			t.Fatalf("%s: items %+v", when, items)
		}
		b := items[0]
		if b.ContinueLatest != "" || b.Available || !strings.Contains(b.Status, "already continued on "+strconv.Quote(aTitle)) {
			t.Errorf("%s: b = %+v", when, b)
		}
	}
	check("after continuing a", "agy one", r.State.Items)
	if _, err := s.ContinueLatest("agy-b", r.State.Revision); err == nil {
		t.Fatal("continue accepted for b after a continued the same conversation")
	}
	waitArgv(t, filepath.Join(logs, "agy-argv.log"), "agy\n-c\n")
	// A capture saves the running tab's own title for a: b names that.
	capture(t, s)
	snap, _, _ := recovery.Read(s.path)
	i := slices.IndexFunc(snap.Entries, func(e recovery.Entry) bool { return e.ID == "agy-a" })
	if i < 0 || !snap.Entries[i].ContinuedLatest || snap.Entries[i].Pending {
		t.Fatalf("a after a capture: %+v", snap.Entries)
	}
	check("after a capture", snap.Entries[i].Title, s.State().Items)
	if _, err := s.ContinueLatest("agy-b", s.State().Revision); err == nil {
		t.Fatal("continue accepted for b after a capture")
	}
	if b, _ := os.ReadFile(filepath.Join(logs, "agy-argv.log")); strings.Count(string(b), "agy\n-c\n") != 1 {
		t.Fatalf("agy argv log %q", b)
	}
}

// A capture taken while a pane continued on the latest Gemini conversation
// still runs its login shell (agy not started yet; a slow CI runner) keeps
// the pane's kind: it is not recorded as a shell, so the folder stays held
// and the next recovery offers the same explicit choice, not a shell.
func TestRecoveryCaptureBeforeAgyStartsKeepsTheContinuedKind(t *testing.T) {
	s, w := recoveryFixture(t)
	dir := t.TempDir()
	fakeAgentsAfter(t, t.TempDir(), "3", "agy")
	seed(t, s,
		recovery.Entry{ID: "agy-pane", Kind: "gemini", Dir: dir, Pane: "%42", SourcePane: "%42", Group: "old/0", Server: "old-boot", Title: "agy pane"},
		recovery.Entry{ID: "agy-tab", Kind: "gemini", Dir: dir, Tab: "old-1", Title: "agy tab"})
	if _, err := s.ContinueLatest("agy-pane", s.State().Revision); err != nil {
		t.Fatal(err)
	}
	panes, _ := w.Panes()
	if len(panes) != 1 || panes[0].Command == "cat" {
		t.Fatalf("the pane should still run its login shell: %+v", panes)
	}
	capture(t, s)
	snap, _, _ := recovery.Read(s.path)
	i := slices.IndexFunc(snap.Entries, func(e recovery.Entry) bool { return e.ID == "agy-pane" })
	if i < 0 {
		t.Fatalf("entries %+v", snap.Entries)
	}
	e := snap.Entries[i]
	if e.Kind != "gemini" || e.Conversation != "" || !e.ContinuedLatest || e.Pending {
		t.Fatalf("captured pane = %+v", e)
	}
	// The folder stays held for the other item.
	st := s.State()
	if len(st.Items) != 1 || st.Items[0].ContinueLatest != "" || !strings.Contains(st.Items[0].Status, "already continued on") {
		t.Errorf("other item = %+v", st.Items)
	}
	// After a reboot (no panes) the pane offers the explicit choice again.
	e.Pending = true
	if it := s.item(e, nil, ""); it.ContinueLatest == "" {
		t.Errorf("after a reboot: %+v", it)
	}
}

func TestRecoveryContinueNeedsTheAgentOnPath(t *testing.T) {
	s, _ := recoveryFixture(t)
	t.Setenv("PATH", t.TempDir())
	it := s.item(recovery.Entry{ID: "agy", Kind: "gemini", Dir: t.TempDir()}, nil, "")
	if it.Available || it.ContinueLatest != "" || !strings.Contains(it.Status, "Agent unavailable") {
		t.Fatalf("%+v", it)
	}
}

// The seam for live detection: an id live.Scan reads from the agy process
// itself is kept; the newest-session-in-the-folder match used for other
// agents is never applied to Antigravity.
func TestRecoveryNeverMatchesAntigravitySessionsByFolder(t *testing.T) {
	now := time.Now()
	rows := []store.SessionInfo{
		{Agent: "gemini", ID: "newest-in-folder", Project: "/p", LastPrompt: now},
		{Agent: "codex", ID: "codex-chat", Project: "/p", LastPrompt: now},
	}
	procs := []live.Proc{
		{PID: 1, Agent: "gemini", Cwd: "/p", TTY: "/dev/pts/1", Start: now.Add(-time.Minute)},
		{PID: 2, Agent: "gemini", Cwd: "/p", TTY: "/dev/pts/2", Start: now.Add(-time.Minute), Session: "from-the-process"},
		{PID: 3, Agent: "codex", Cwd: "/p", TTY: "/dev/pts/3", Start: now.Add(-time.Minute)},
	}
	byTTY := matchSessions(procs, rows)
	if got := byTTY["/dev/pts/1"].Session; got != "" {
		t.Errorf("antigravity guessed %q", got)
	}
	if got := byTTY["/dev/pts/2"].Session; got != "from-the-process" {
		t.Errorf("antigravity certain id %q", got)
	}
	if got := byTTY["/dev/pts/3"].Session; got != "codex-chat" {
		t.Errorf("codex match changed: %q", got)
	}
}
