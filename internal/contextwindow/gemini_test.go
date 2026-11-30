package contextwindow

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
)

// geminiConversation writes a conversation database whose model calls are
// calls, its exchanges a minute apart ending a minute before clock.
func geminiConversation(t *testing.T, calls ...agytest.Call) string {
	t.Helper()
	at := clock.Add(-2 * time.Minute)
	path := filepath.Join(t.TempDir(), "conversations", "conv-ctx.db")
	steps := agytest.Exchange("conv-ctx", "/work/repo", at, [2]string{"first", "one"}, [2]string{"second", "two"})
	var gen [][]byte
	for _, c := range calls {
		gen = append(gen, c.Bytes())
	}
	agytest.WriteConversation(t, path, steps, gen)
	return path
}

func TestGeminiContextIsTheLatestCallsCountedContextAndWindow(t *testing.T) {
	p := geminiConversation(t,
		agytest.Call{Model: "gemini-test-model", Steps: []byte{1}, Input: 9000, Output: 600, Context: 13000, Window: 256000},
		agytest.Call{Model: "gemini-test-model", Steps: []byte{3}, Input: 2800, CacheRead: 7500, Output: 160, Context: 14600, Window: 256000})
	got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 14600 || got.Limit == nil || *got.Limit != 256000 || got.Model != "gemini-test-model" || got.Stale ||
		!got.At.Equal(clock.Add(-time.Minute+5*time.Second)) || got.Source != "Reported active context" || got.Error != "" {
		t.Fatalf("snapshot=%+v", got)
	}
	if !Supports("gemini") {
		t.Error("Supports does not name gemini")
	}
}

// Billing usage is never turned into context: a latest call without
// agy's own context count is no reading, even when an earlier call had one.
func TestGeminiCallWithoutContextCountIsNoReading(t *testing.T) {
	p := geminiConversation(t,
		agytest.Call{Model: "gemini-test-model", Steps: []byte{1}, Input: 9000, Output: 600, Context: 13000, Window: 256000},
		agytest.Call{Model: "gemini-test-model", Steps: []byte{3}, Input: 2800, Output: 160})
	got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock)
	if got.Tokens != nil || got.Reason == "" {
		t.Fatalf("snapshot=%+v", got)
	}
	if got := Read("gemini", geminiConversation(t), "conv-ctx", clock.Add(-time.Hour), clock); got.Tokens != nil || !strings.Contains(got.Reason, "No current context reading") {
		t.Fatalf("no calls: %+v", got)
	}
}

func TestGeminiUnreadableConversationIsAVisibleError(t *testing.T) {
	got := Read("gemini", filepath.Join(t.TempDir(), "missing.db"), "conv-ctx", clock.Add(-time.Hour), clock)
	if got.Error == "" || got.Tokens != nil {
		t.Fatalf("failed read must stay visible: %+v", got)
	}
}

func TestGeminiOldReadingIsStale(t *testing.T) {
	p := geminiConversation(t, agytest.Call{Model: "gemini-test-model", Steps: []byte{3}, Input: 1, Context: 100, Window: 1000})
	got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock.Add(time.Hour))
	if got.Tokens == nil || !got.Stale {
		t.Fatalf("snapshot=%+v", got)
	}
}

// A reading is kept while the database is unchanged and taken again once
// agy writes another call; a latest call that names no model takes the
// last named one.
func TestGeminiReadingFollowsTheNextCall(t *testing.T) {
	p := geminiConversation(t, agytest.Call{Model: "gemini-test-model", Steps: []byte{1}, Input: 1, Context: 100, Window: 1000})
	if got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock); got.Tokens == nil || *got.Tokens != 100 {
		t.Fatalf("first = %+v", got)
	}
	db := agytest.Open(t, p)
	agytest.Exec(t, db, "INSERT INTO gen_metadata(idx,data,size) VALUES(1,?,0)", agytest.Call{Steps: []byte{3}, Input: 1, Context: 250, Window: 1000}.Bytes())
	agytest.Exec(t, db, "PRAGMA wal_checkpoint(TRUNCATE)")
	db.Close()
	got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock)
	if got.Tokens == nil || *got.Tokens != 250 || got.Model != "gemini-test-model" {
		t.Fatalf("after another call = %+v", got)
	}
}

// agy can write a call's gen_metadata row before its usage record: while
// the model runs, the reading is the latest call that has one, not an
// error, and a conversation whose only row has none yet is no reading.
func TestGeminiRowWithoutUsageYetFallsBackToTheLatestCall(t *testing.T) {
	p := geminiConversation(t,
		agytest.Call{Model: "gemini-test-model", Steps: []byte{1}, Input: 9000, Output: 600, Context: 13000, Window: 256000},
		agytest.Call{Model: "gemini-test-model", Steps: []byte{3}, NoUsage: true})
	got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock)
	if got.Error != "" || got.Tokens == nil || *got.Tokens != 13000 || got.Model != "gemini-test-model" {
		t.Fatalf("snapshot=%+v", got)
	}
	p = geminiConversation(t, agytest.Call{Model: "gemini-test-model", Steps: []byte{1}, NoUsage: true})
	if got := Read("gemini", p, "conv-ctx", clock.Add(-time.Hour), clock); got.Error != "" || got.Tokens != nil {
		t.Fatalf("only a row without usage: %+v", got)
	}
}
