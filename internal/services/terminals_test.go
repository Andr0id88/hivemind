package services

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/term"
)

// The event only says a terminal has output: it travels on a WebSocket the
// loopback server's key check does not cover. The bytes come from Output,
// a service call, which it does.
func TestTerminalOutputIsFetchedNotBroadcast(t *testing.T) {
	b, _ := json.Marshal(TerminalReady{SessionID: "term-1"})
	if string(b) != `{"sessionId":"term-1"}` {
		t.Fatalf("event payload = %s; it must carry nothing but the id", b)
	}
	s := NewTerminalService(nil)
	defer s.ServiceShutdown()
	sess, err := s.mgr.Open(term.Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "printf secret-output"}})
	if err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	var after uint64
	deadline := time.Now().Add(5 * time.Second)
	for done := false; !done && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, e := range s.Output(sess.ID, after).Entries {
			got.Write(e.Data)
			after, done = e.Seq, done || e.Done
		}
	}
	if !strings.Contains(got.String(), "secret-output") {
		t.Errorf("Output = %q", got.String())
	}
}

// Paste types text at an agent's prompt without Enter: into a tab as a
// bracketed paste, so the agent takes it as one piece; nowhere without one.
func TestPasteIntoATab(t *testing.T) {
	s := NewTerminalService(nil)
	defer s.ServiceShutdown()
	if err := s.Paste("", "", "x"); err == nil {
		t.Error("a paste with no pane or tab went somewhere")
	}
	if err := s.Paste("", "term-404", "x"); err == nil {
		t.Error("a paste into a closed tab succeeded")
	}
	sess, err := s.mgr.Open(term.Spec{Dir: t.TempDir(), Argv: []string{"/bin/sh", "-c", "stty raw -echo; head -c 22 | od -c"}})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := s.Paste("", sess.ID, "review {{x}}"); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	var after uint64
	deadline := time.Now().Add(5 * time.Second)
	for done := false; !done && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, e := range s.Output(sess.ID, after).Entries {
			got.Write(e.Data)
			after, done = e.Seq, done || e.Done
		}
	}
	if !strings.Contains(got.String(), "033   [   2   0   0   ~   r   e   v") {
		t.Errorf("not a bracketed paste: %q", got.String())
	}
}
