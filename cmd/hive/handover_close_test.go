package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/handover"
)

type fakePane struct {
	conversation string
	onPane       bool
	killErr      error
	killed       string
}

func (f *fakePane) closer() paneCloser {
	return paneCloser{
		find:   func() (string, error) { return f.conversation, nil },
		onPane: func() (string, bool) { return "codex", f.onPane },
		kill:   func(cmd string) error { f.killed = cmd; return f.killErr },
	}
}

func TestSettlePaneClosesAFinishedPartnerAndSaysHowToResume(t *testing.T) {
	f := &fakePane{conversation: "conv-1", onPane: true}
	r := handover.Result{Agent: "codex", Pane: "%6", Status: handover.Done}
	settlePane(&r, "/work/repo", false, "", f.closer())
	if !r.PaneClosed || f.killed != "codex" || r.Conversation != "conv-1" || !strings.Contains(r.Resume, "conv-1") {
		t.Fatalf("got %+v, killed %q", r, f.killed)
	}
}

func TestSettlePaneKeepsThePaneWhenAskedOrUnsure(t *testing.T) {
	for _, c := range []struct {
		name   string
		status handover.Status
		keep   bool
		f      fakePane
		note   string
	}{
		{"keep", handover.Done, true, fakePane{conversation: "c", onPane: true}, "kept with --keep"},
		{"no conversation", handover.Done, false, fakePane{onPane: true}, "conversation ID not found"},
		{"invalid id", handover.Done, false, fakePane{conversation: "--help", onPane: true}, "invalid conversation ID"},
		{"closed early", handover.Closed, false, fakePane{conversation: "c", onPane: true}, "closed before it finished"},
		{"partner gone from pane", handover.Done, false, fakePane{conversation: "c"}, "no longer runs"},
		{"close failed", handover.Done, false, fakePane{conversation: "c", onPane: true, killErr: errors.New("boom")}, "boom"},
	} {
		f := c.f
		r := handover.Result{Agent: "codex", Pane: "%6", Status: c.status}
		settlePane(&r, "/work/repo", c.keep, "", f.closer())
		if r.PaneClosed || !strings.Contains(r.PaneNote, c.note) {
			t.Errorf("%s: closed=%v note=%q; want kept with note containing %q", c.name, r.PaneClosed, r.PaneNote, c.note)
		}
		if c.name != "close failed" && f.killed != "" {
			t.Errorf("%s: closed the pane", c.name)
		}
	}
}

func TestSettlePaneRefusesWhenTheRecordedConversationDiffers(t *testing.T) {
	f := &fakePane{conversation: "now-on-pane", onPane: true}
	r := handover.Result{Agent: "codex", Pane: "%6", Status: handover.Done}
	settlePane(&r, "/work/repo", false, "recorded-earlier", f.closer())
	if r.PaneClosed || f.killed != "" || !strings.Contains(r.PaneNote, "different conversation") {
		t.Fatalf("closed a pane running another conversation: %+v", r)
	}
}
