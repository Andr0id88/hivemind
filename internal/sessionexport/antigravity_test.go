package sessionexport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity/agytest"
)

var agyT0 = time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)

func agyDB(t *testing.T, steps ...agytest.Step) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "conversations", "conv-1.db")
	agytest.WriteConversation(t, path, steps, nil)
	return path
}

func agyExchange(pairs ...[2]string) []agytest.Step {
	return agytest.Exchange("conv-1", "/work/repo", agyT0, pairs...)
}

func TestAntigravityIsExportable(t *testing.T) {
	if !Supports("gemini") || Supports("not-an-agent") {
		t.Fatal("Supports")
	}
	for _, id := range []string{"claude", "codex", "copilot"} {
		if !Supports(id) {
			t.Errorf("%s no longer exportable", id)
		}
	}
}

// An Antigravity conversation exports its prompts and replies in full, and
// says what it leaves out: tool calls and their output are not decoded.
func TestExportAntigravity(t *testing.T) {
	long := strings.Repeat("ordinary text ", 900) + "END-OF-FULL-TEXT"
	steps := agyExchange([2]string{"fix the parser", "Looking."}, [2]string{"go on", long})
	steps = append(steps, agytest.Step{Type: agytest.TypeReply, Payload: agytest.ToolCallStep("conv-1", agyT0.Add(3*time.Minute))},
		agytest.Step{Type: agytest.TypeResult, Payload: agytest.ToolResultStep("conv-1", agyT0.Add(3*time.Minute))},
		agytest.Step{Type: 999, Payload: agytest.Concat(agytest.Uint(1, 999), agytest.Meta("conv-1", agyT0))})
	s, err := Read("gemini", "conv-1", agyDB(t, steps...))
	if err != nil {
		t.Fatal(err)
	}
	if s.Agent != "gemini" || s.ID != "conv-1" || s.Project != "/work/repo" || len(s.Entries) != 4 {
		t.Fatalf("session = %+v", s)
	}
	want := []Entry{{At: agyT0, Kind: "prompt", Text: "fix the parser"}, {At: agyT0.Add(5 * time.Second), Kind: "answer", Text: "Looking."},
		{At: agyT0.Add(time.Minute), Kind: "prompt", Text: "go on"}, {At: agyT0.Add(time.Minute + 5*time.Second), Kind: "answer", Text: long}}
	for i, e := range want {
		g := s.Entries[i]
		if !g.At.Equal(e.At) || g.Kind != e.Kind || g.Text != e.Text {
			t.Errorf("entry %d = %+v, want %+v", i, g, e)
		}
	}
	if len(s.Notes) != 1 || !strings.Contains(s.Notes[0], "3 other steps") || !strings.Contains(s.Notes[0], "tool calls") {
		t.Errorf("notes = %q", s.Notes)
	}
	p, err := Render(s)
	if err != nil || !strings.Contains(p.Markdown, "END-OF-FULL-TEXT") || !strings.Contains(p.Markdown, "Export note") {
		t.Errorf("render: %v\n%s", err, p.Markdown)
	}
}

// A step that should hold text but cannot be read aborts the export, as an
// invalid record does for the other agents: no partial export.
func TestExportAntigravityRejectsIncompleteConversations(t *testing.T) {
	bad := append(agyExchange([2]string{"hi", "hello"}), agytest.Step{Type: agytest.TypeReply, Payload: []byte{0xff, 0xff}})
	noText := append(agyExchange([2]string{"hi", "hello"}), agytest.Step{Type: agytest.TypeUser, Payload: agytest.Concat(agytest.Uint(1, 14), agytest.Meta("conv-1", agyT0))})
	for name, path := range map[string]string{
		"undecodable step":     agyDB(t, bad...),
		"prompt without text":  agyDB(t, noText...),
		"no conversation text": agyDB(t, agytest.Step{Type: agytest.TypeResult, Payload: agytest.ToolResultStep("conv-1", agyT0)}),
		"missing database":     filepath.Join(t.TempDir(), "missing.db"),
		"no file known":        "",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Read("gemini", "conv-1", path); err == nil {
				t.Fatal("reported complete export")
			}
		})
	}
}

func TestExportAntigravityOverTheSizeLimitIsRefused(t *testing.T) {
	path := agyDB(t, agyExchange([2]string{"hi", "hello"})...)
	if err := os.Truncate(path, maxTranscriptBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := Read("gemini", "conv-1", path); err == nil || !strings.Contains(err.Error(), "128 MiB") {
		t.Fatalf("err = %v", err)
	}
}

// agy writing the conversation is an error that says so, never an empty
// export.
func TestExportAntigravityBeingWritten(t *testing.T) {
	path := agyDB(t, agyExchange([2]string{"hi", "hello"})...)
	readAgy = func(string) (antigravity.Conversation, error) {
		return antigravity.Conversation{}, antigravity.ErrBeingWritten
	}
	t.Cleanup(func() { readAgy = antigravity.ReadForView })
	if _, err := Read("gemini", "conv-1", path); !errors.Is(err, agent.ErrRetry) || !strings.Contains(err.Error(), "try again") {
		t.Fatalf("err = %v", err)
	}
}

func TestExportAntigravityRejectsWrongSession(t *testing.T) {
	path := agyDB(t, agyExchange([2]string{"hi", "hello"})...)
	got, err := Read("gemini", "conv-other", path)
	if err == nil || len(got.Entries) != 0 {
		t.Fatalf("exported %d entries from a different conversation, err = %v", len(got.Entries), err)
	}
}
