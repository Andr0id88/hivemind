package timeline

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Andr0id88/hivemind/internal/pricing"
)

func read(t *testing.T, agent string) []Row {
	t.Helper()
	rows, dropped, err := Read(agent, "testdata/"+agent+".jsonl", "/home/u/proj", pricing.Default())
	if err != nil || dropped != 0 {
		t.Fatal(err, dropped)
	}
	return rows
}

func kinds(rows []Row) string {
	var k []string
	for _, r := range rows {
		k = append(k, string(r.Kind))
	}
	return strings.Join(k, " ")
}

func TestClaude(t *testing.T) {
	rows := read(t, "claude")
	// One turn per API message however many lines it streamed over; meta,
	// slash commands and subagents are not the session's steps.
	// m1 said something, so it stays a turn with its own tokens; a peer's
	// message and a task notification are no prompts; a prompt queued
	// while Claude was busy is one.
	if got := kinds(rows); got != "prompt turn tool tool turn prompt prompt tool" {
		t.Fatalf("kinds = %s", got)
	}
	if rows[6].Text != "and add a test" {
		t.Errorf("queued prompt = %+v", rows[6])
	}
	if rows[7].Detail != "" {
		t.Errorf("a file read keeps no detail: %q", rows[7].Detail)
	}
	turn := rows[1]
	if turn.Text != "Let me look at the store." || turn.Output != 200 || turn.CacheRead != 1000 || !turn.HasCost || turn.Cost <= 0 {
		t.Errorf("turn = %+v (the last streamed line's usage, priced)", turn)
	}
	edit, cmd := rows[2], rows[3]
	if edit.Text != "editing store.go" || len(edit.Files) != 1 || edit.Files[0] != "internal/store/store.go" || edit.Failed {
		t.Errorf("edit = %+v", edit)
	}
	if !cmd.Failed || cmd.Tool != "Bash" || !strings.Contains(cmd.Text, "go test") {
		t.Errorf("command = %+v", cmd)
	}
	if strings.Contains(cmd.Detail, "hunter2") || !strings.HasPrefix(cmd.Detail, "FAIL store_test.go:12") {
		t.Errorf("detail is the first lines only: %q", cmd.Detail)
	}
	if rows[5].Text != "fix it" {
		t.Errorf("a prompt in text parts = %+v", rows[5])
	}
}

func TestATurnOfOnlyToolCallsFoldsIntoItsFirstCall(t *testing.T) {
	rows, _, err := Read("claude", "testdata/claude-fold.jsonl", "/home/u/proj", pricing.Default())
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(rows); got != "prompt tool tool turn" {
		t.Fatalf("kinds = %s", got)
	}
	if rows[1].Output != 40 || !rows[1].HasCost || rows[2].Output != 0 || rows[3].Output != 7 {
		t.Errorf("rows = %+v", rows)
	}
}

func TestCodex(t *testing.T) {
	rows := read(t, "codex")
	if got := kinds(rows); got != "prompt tool tool tool turn" {
		t.Fatalf("kinds = %s", got)
	}
	if rows[0].Text != "make the store faster" {
		t.Errorf("prompt = %q (not the injected context)", rows[0].Text)
	}
	if len(rows[1].Files) != 1 || rows[1].Failed {
		t.Errorf("patch = %+v", rows[1])
	}
	// exec_command's exit is in its header; exec's script failed on its
	// second command although the first exited 0.
	if !rows[2].Failed || !rows[3].Failed {
		t.Errorf("exit codes: %+v / %+v", rows[2], rows[3])
	}
	if !strings.HasPrefix(rows[2].Detail, "FAIL store_test.go:12") || rows[3].Detail == "" {
		t.Errorf("details: %q / %q (the output after the header; exec's input_text parts)", rows[2].Detail, rows[3].Detail)
	}
	// Tokens are the change in the running total, reported after a call:
	// on the step it made. A repeated total is no new call.
	if rows[3].Input != 1000 || rows[3].CacheRead != 2000 || rows[3].Output != 100 || rows[3].HasCost {
		t.Errorf("tokens = %+v (input is net of the cache; no cost for Codex)", rows[3])
	}
	if rows[4].Input != 100 || rows[4].CacheRead != 400 || rows[4].Output != 30 {
		t.Errorf("second call = %+v", rows[4])
	}
}

func TestCopilot(t *testing.T) {
	rows := read(t, "copilot")
	if got := kinds(rows); got != "prompt turn tool tool tool tool turn" {
		t.Fatalf("kinds = %s (an empty message is no turn)", got)
	}
	// A shell command that exited 1 reports success: it failed.
	if rows[2].Files[0] != "internal/store/store.go" || rows[2].Failed || !rows[3].Failed {
		t.Errorf("tools = %+v / %+v", rows[2], rows[3])
	}
	if strings.Contains(rows[3].Detail, "SECRET") || rows[4].Detail != "" || rows[5].Detail != "command not found: make" || !rows[5].Failed {
		t.Errorf("details = %q / %q / %q", rows[3].Detail, rows[4].Detail, rows[5].Detail)
	}
	// The usage comes before the turn its call made; a call without an id
	// is not counted.
	if rows[1].Input != 1000 || rows[1].CacheRead != 3000 || rows[1].Output != 50 || rows[6].Output != 0 {
		t.Errorf("tokens = %+v / %+v", rows[1], rows[6])
	}
}

func TestDetailIsShort(t *testing.T) {
	long := strings.Repeat("x", 1000) + "\nb\nc\nd\ne"
	if d := firstLines(long); len(d) > maxDetail+8 || strings.Contains(d, "\nd") {
		t.Errorf("detail = %d bytes: %q", len(d), d)
	}
}

func TestTheNewestStepsAreKept(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < maxRows+10; i++ {
		fmt.Fprintf(&b, `{"type":"user.message","data":{"content":"prompt %d"},"timestamp":"2026-10-01T10:00:00Z"}`+"\n", i)
	}
	f := filepath.Join(dir, "events.jsonl")
	os.WriteFile(f, []byte(b.String()), 0o600)
	rows, dropped, err := Read("copilot", f, dir, nil)
	if err != nil || dropped != 10 || len(rows) != maxRows || rows[len(rows)-1].Text != fmt.Sprintf("prompt %d", maxRows+9) {
		t.Errorf("rows %d, dropped %d, last %q, %v", len(rows), dropped, rows[len(rows)-1].Text, err)
	}
}
