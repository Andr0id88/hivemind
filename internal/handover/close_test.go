package handover

import "testing"

func TestDecideCloseOnlyClosesFinishedPartnerWithKnownConversation(t *testing.T) {
	for _, c := range []struct {
		name         string
		status       Status
		keep         bool
		conversation string
		close        bool
		reason       string
	}{
		{"finished with conversation", Done, false, "abc", true, ""},
		{"kept on request", Done, true, "abc", false, "kept with --keep"},
		{"conversation unknown", Done, false, "", false, "conversation ID not found; pane left open so the conversation is not lost"},
		{"closed early", Closed, false, "abc", false, "closed before it finished"},
		{"still running", Timeout, false, "abc", false, "still running"},
	} {
		got := DecideClose(c.status, c.keep, c.conversation)
		if got.Close != c.close || got.Reason != c.reason {
			t.Errorf("%s: got %+v, want close=%v reason=%q", c.name, got, c.close, c.reason)
		}
	}
}
