package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/overview"
)

// An agent that keeps no limits says why, and its turns today, instead of
// "no quota observed yet", which would promise a reading that never comes.
func TestStatusSaysWhyAnAgentHasNoQuota(t *testing.T) {
	var out bytes.Buffer
	ov := overview.Overview{GeneratedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), Agents: []overview.Agent{
		{ID: "copilot", Name: "Copilot", Found: true, QuotaFrom: "session files"},
		{ID: "gemini", Name: "Gemini", Found: true, QuotaFrom: overview.QuotaNotAvailable, QuotaReason: "Gemini does not report limits locally",
			Today: overview.Today{Tokens: 1200, Sessions: 1, Turns: 3}},
	}}
	printText(&call{out: &out}, ov, true)
	got := out.String()
	gemini := got[strings.Index(got, "Gemini"):]
	if !strings.Contains(gemini, "Gemini does not report limits locally") || strings.Contains(gemini, "no quota observed") || !strings.Contains(gemini, "3 turns") {
		t.Errorf("gemini:\n%s", gemini)
	}
	copilot := got[:strings.Index(got, "Gemini")]
	if !strings.Contains(copilot, "no quota observed yet") || strings.Contains(copilot, "turn") {
		t.Errorf("copilot changed:\n%s", copilot)
	}
}
