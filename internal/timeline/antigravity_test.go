package timeline

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
	"github.com/Andr0id88/hivemind/internal/pricing"
)

var agyT0 = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

func agyConversation(t *testing.T, steps ...agytest.Step) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "conversations", "conv-1.db")
	agytest.WriteConversation(t, path, steps, [][]byte{agytest.GenMeta("gemini-test-model", 1)})
	return path
}

// An Antigravity conversation's prompts and replies are its steps; a turn
// that only called a tool and a tool's result are not read (their payload
// is not decoded), so they are no rows.
func TestAntigravity(t *testing.T) {
	steps := agytest.Exchange("conv-1", "/work/repo", agyT0, [2]string{"fix the parser", "Done: the parser reads both forms."})
	steps = append(steps,
		agytest.Step{Type: agytest.TypeReply, Payload: agytest.ToolCallStep("conv-1", agyT0.Add(time.Minute))},
		agytest.Step{Type: agytest.TypeResult, Payload: agytest.ToolResultStep("conv-1", agyT0.Add(time.Minute))})
	steps = append(steps, agytest.Exchange("conv-1", "/work/repo", agyT0.Add(2*time.Minute), [2]string{"and add a test", "Added parser_test.go."})...)
	rows, dropped, err := Read("gemini", agyConversation(t, steps...), "/work/repo", pricing.Default())
	if err != nil || dropped != 0 {
		t.Fatal(err, dropped)
	}
	if got := kinds(rows); got != "prompt turn prompt turn" {
		t.Fatalf("kinds = %s", got)
	}
	if rows[0].Text != "fix the parser" || rows[1].Text != "Done: the parser reads both forms." || rows[3].Text != "Added parser_test.go." {
		t.Errorf("rows = %+v", rows)
	}
	if !rows[0].At.Equal(agyT0) || !rows[1].At.Equal(agyT0.Add(5*time.Second)) {
		t.Errorf("times = %v %v", rows[0].At, rows[1].At)
	}
	if rows[1].HasCost || rows[1].Input != 0 {
		t.Errorf("Gemini reports no tokens or cost: %+v", rows[1])
	}
}

// agy writing the conversation through every copy is an error that says
// so, never an empty timeline.
func TestAntigravityBeingWrittenIsAnErrorNotAnEmptyTimeline(t *testing.T) {
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	rows, _, err := Read("gemini", "/work/none.db", "", nil)
	if !errors.Is(err, agent.ErrRetry) || rows != nil {
		t.Fatalf("rows %v err %v", rows, err)
	}
}

// A step that cannot be decoded is left out, as a line that does not parse
// is for the other agents; the rest of the timeline stays.
func TestAntigravityUndecodableStepLeavesTheRest(t *testing.T) {
	steps := agytest.Exchange("conv-1", "/work/repo", agyT0, [2]string{"hi", "hello"})
	steps = append(steps, agytest.Step{Type: agytest.TypeReply, Payload: []byte{0xff, 0xff}})
	rows, _, err := Read("gemini", agyConversation(t, steps...), "/work/repo", nil)
	if err != nil || kinds(rows) != "prompt turn" {
		t.Fatalf("rows %v err %v", kinds(rows), err)
	}
}

// A file that is no conversation database is an error.
func TestAntigravityUnreadableDatabase(t *testing.T) {
	if _, _, err := Read("gemini", filepath.Join(t.TempDir(), "missing.db"), "", nil); err == nil {
		t.Fatal("a missing database read as a timeline")
	}
}

// A read that failed partway is an error, not a shorter timeline.
func TestAntigravityReadFailedPartwayIsAnError(t *testing.T) {
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{Steps: 2, Next: 2, Turns: []antigravity.Turn{{Index: 0, User: true, At: agyT0, Text: "hi"}}}, errors.New("database disk image is malformed")
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	if rows, _, err := Read("gemini", "/work/none.db", "", nil); err == nil || rows != nil {
		t.Fatalf("rows %v err %v", rows, err)
	}
}

// Tool-only turns and tool results are not rows, and the timeline says so
// in one note instead of leaving them out silently.
func TestAntigravityNotesOmittedToolSteps(t *testing.T) {
	steps := agytest.Exchange("conv-1", "/work/repo", agyT0, [2]string{"fix the parser", "Done."})
	steps = append(steps,
		agytest.Step{Type: agytest.TypeReply, Payload: agytest.ToolCallStep("conv-1", agyT0.Add(time.Minute))},
		agytest.Step{Type: agytest.TypeResult, Payload: agytest.ToolResultStep("conv-1", agyT0.Add(time.Minute))})
	r, err := ReadSteps("gemini", agyConversation(t, steps...), "/work/repo", nil)
	if err != nil || kinds(r.Rows) != "prompt turn" {
		t.Fatalf("rows %v err %v", kinds(r.Rows), err)
	}
	want := "Only prompts and replies are shown for Gemini conversations: 2 other steps (tool calls, their output, and steps Hivemind does not read) are not in this timeline."
	if r.Note != want {
		t.Errorf("note = %q", r.Note)
	}
	// Nothing left out: no note.
	r, err = ReadSteps("gemini", agyConversation(t, agytest.Exchange("conv-1", "/work/repo", agyT0, [2]string{"hi", "hello"})...), "/work/repo", nil)
	if err != nil || r.Note != "" {
		t.Errorf("note %q err %v", r.Note, err)
	}
}
