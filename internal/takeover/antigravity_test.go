package takeover

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
)

var agyT0 = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

// An Antigravity conversation hands on its last reply. Its tool calls are
// not decoded, so it names no changed files and no plan; tool output and
// thinking are never read into the handoff.
func TestAntigravity(t *testing.T) {
	steps := agytest.Exchange("conv-1", "/work/repo", agyT0,
		[2]string{"fix the parser", "Looking at it."}, [2]string{"go on", "The parser reads both forms now; the tests are next."})
	steps = append(steps, agytest.Step{Type: agytest.TypeReply, Payload: agytest.ToolCallStep("conv-1", agyT0.Add(3*time.Minute))},
		agytest.Step{Type: agytest.TypeResult, Payload: agytest.ToolResultStep("conv-1", agyT0.Add(3*time.Minute))})
	path := filepath.Join(t.TempDir(), "conv-1.db")
	agytest.WriteConversation(t, path, steps, nil)
	s, err := Read("gemini", path, "/work/repo")
	if err != nil {
		t.Fatal(err)
	}
	if s.From != "gemini" || s.Dir != "/work/repo" || s.Last != "The parser reads both forms now; the tests are next." {
		t.Errorf("summary = %+v", s)
	}
	if len(s.Files) != 0 || s.Plan != "" || len(s.Prompts) != 0 {
		t.Errorf("files %v plan %q prompts %v: the service adds prompts from the store", s.Files, s.Plan, s.Prompts)
	}
	if !s.FilesUnknown {
		t.Error("the changed files are not known, and the summary must say so")
	}
	review, err := s.Brief(Review, "claude")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []string{s.Markdown("claude"), review} {
		if strings.Contains(b, "thinking about it") || strings.Contains(b, "run_command") {
			t.Errorf("thinking or a tool call reached the handoff:\n%s", b)
		}
		if !strings.Contains(b, "Hivemind cannot tell which files Gemini changed") || !strings.Contains(b, "git status") {
			t.Errorf("the handoff does not say the files are unknown:\n%s", b)
		}
	}
}

// agy writing the conversation is an error that says so, not a handoff
// with no last message.
func TestAntigravityBeingWritten(t *testing.T) {
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	if _, err := Read("gemini", "/work/none.db", "/work/repo"); !errors.Is(err, agent.ErrRetry) {
		t.Fatalf("err = %v", err)
	}
}

func TestAntigravityUnreadableDatabase(t *testing.T) {
	if _, err := Read("gemini", filepath.Join(t.TempDir(), "missing.db"), "/work/repo"); err == nil {
		t.Fatal("a missing database read as a summary")
	}
}

// A read that failed partway is an error, not an older reply handed on as
// the last one.
func TestAntigravityReadFailedPartwayIsAnError(t *testing.T) {
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{Steps: 2, Next: 2, Turns: []antigravity.Turn{{Index: 1, At: agyT0, Text: "an older reply"}}}, errors.New("database disk image is malformed")
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	if s, err := Read("gemini", "/work/none.db", "/work/repo"); err == nil || s.Last != "" {
		t.Fatalf("summary %+v err %v", s, err)
	}
}
