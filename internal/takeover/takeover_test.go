package takeover

import (
	"strings"
	"testing"
)

func read(t *testing.T, agent string) Summary {
	t.Helper()
	s, err := Read(agent, "testdata/"+agent+".jsonl", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestClaude(t *testing.T) {
	s := read(t, "claude")
	if got := strings.Join(s.Files, ","); got != "internal/store/store.go,internal/store/index.go,/etc/elsewhere.conf" {
		t.Errorf("files = %s (subagent edits are its own; a file once)", got)
	}
	if s.Plan != "- [x] Add an index\n- [ ] Batch the writes (in progress)\n- [ ] Run the benchmarks" {
		t.Errorf("plan = %q", s.Plan)
	}
	if s.Last != "The index is in. Next I was going to batch the writes in store.go." {
		t.Errorf("last = %q", s.Last)
	}
}

func TestCodex(t *testing.T) {
	s := read(t, "codex")
	if got := strings.Join(s.Files, ","); got != "internal/store/store.go,internal/store/index.go,old.go" {
		t.Errorf("files = %s", got)
	}
	if s.Plan != "- [x] Add an index\n- [ ] Batch the writes (in progress)" {
		t.Errorf("plan = %q", s.Plan)
	}
	if s.Last != "The index is in; batching is next." {
		t.Errorf("last = %q", s.Last)
	}
}

func TestCopilot(t *testing.T) {
	s := read(t, "copilot")
	if got := strings.Join(s.Files, ","); got != "internal/store/store.go,README.md" {
		t.Errorf("files = %s", got)
	}
	if s.Last != "Batched the writes; benchmarks still to run." {
		t.Errorf("last = %q (an empty message is not the last word)", s.Last)
	}
}

// The handoff holds the user's prompts and the agent's own words, never
// tool output, commands or thinking: those are where secrets are.
func TestNoToolOutputOrCommands(t *testing.T) {
	for _, a := range []string{"claude", "codex", "copilot"} {
		s := read(t, a)
		s.From, s.Prompts = a, []string{"make the store faster", "and keep it small"}
		md := s.Markdown("codex")
		for _, bad := range []string{"SECRET", "hunter2", "PASSWORD", "TOKEN", "tool output", "secret thoughts", "subagent", "summary of the conversation"} {
			if strings.Contains(md, bad) {
				t.Errorf("%s: handoff contains %q:\n%s", a, bad, md)
			}
		}
		for _, want := range []string{"make the store faster", "and keep it small", "internal/store/store.go"} {
			if !strings.Contains(md, want) {
				t.Errorf("%s: handoff lacks %q", a, want)
			}
		}
	}
}

func TestMarkdownShape(t *testing.T) {
	s := Summary{From: "claude", Dir: "/w", Prompts: []string{"first", "second", "third"}, Files: []string{"a.go"},
		Plan: "- [ ] x", Last: "done ```so far```"}
	md := s.Markdown("codex")
	for _, want := range []string{"Claude Code was working on", "## The original prompt", "first", "## Later prompts", "second", "third",
		"## Plan", "- [ ] x", "## Files it changed", "- a.go", "## Its last message", "done ```so far```"} {
		if !strings.Contains(md, want) {
			t.Errorf("lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "\n```\ndone") {
		t.Error("a fence the text can close")
	}
	empty := Summary{From: "copilot", Dir: "/w", Prompts: []string{"only"}}.Markdown("claude")
	if strings.Contains(empty, "## Later prompts") || strings.Contains(empty, "## Plan") || strings.Contains(empty, "## Files") {
		t.Errorf("empty sections shown:\n%s", empty)
	}
}

func TestBounded(t *testing.T) {
	big := strings.Repeat("p", 20<<10)
	var ps []string
	for i := 0; i < 50; i++ {
		ps = append(ps, big)
	}
	md := Summary{From: "claude", Dir: "/w", Prompts: ps, Last: strings.Repeat("l", 40<<10)}.Markdown("codex")
	if len(md) > Max {
		t.Errorf("len %d > %d", len(md), Max)
	}
	if !strings.Contains(md, "## The original prompt") || !strings.Contains(md, "## Its last message") {
		t.Error("a section was dropped to fit")
	}
}

func TestClaudeTasksAndTheLimitBanner(t *testing.T) {
	s, err := Read("claude", "testdata/claude-tasks.jsonl", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	if s.Plan != "- [x] Add an index\n- [ ] Batch the writes (in progress)" {
		t.Errorf("plan = %q", s.Plan)
	}
	// The limit that made me switch is not the agent's last word.
	if s.Last != "Index done; batching next." {
		t.Errorf("last = %q", s.Last)
	}
}

func TestCodexPatchesThroughTheShell(t *testing.T) {
	s, err := Read("codex", "testdata/codex-shell.jsonl", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Files, ","); got != "a.go,b.go,c.go,d.go" {
		t.Errorf("files = %s", got)
	}
}

func TestCopilotViewIsNotAChange(t *testing.T) {
	s, err := Read("copilot", "testdata/copilot-view.jsonl", "/home/u/proj")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Files, ","); got != "e.go,f.go" {
		t.Errorf("files = %s", got)
	}
}

func TestManyLongFilesLeaveRoomForTheLastMessage(t *testing.T) {
	var fs []string
	for i := 0; i < 100; i++ {
		fs = append(fs, strings.Repeat("d/", 300)+"f.go")
	}
	md := Summary{From: "claude", Dir: "/w", Prompts: []string{strings.Repeat("p", 20<<10)}, Files: fs, Last: strings.Repeat("l", 40<<10)}.Markdown("codex")
	if len(md) > Max || !strings.Contains(md, "## Its last message") || strings.Count(md, "```")%2 != 0 {
		t.Errorf("len %d, last message kept %v", len(md), strings.Contains(md, "## Its last message"))
	}
}
