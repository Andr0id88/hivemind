package sweep

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildClaude(t *testing.T) {
	d, err := Build("claude", "testdata/claude.jsonl", 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"USER: Fix the flaky test in internal/hive",
		"ASSISTANT: Looking at TestCancel.",
		"TOOL Bash: go test ./internal/hive/",
		"ERROR: --- FAIL: TestCancel",
		"TOOL Edit: /home/u/repo/internal/hive/hive_test.go",
		"[you rejected]",
		"[you interrupted]",
		"USER: No, don't touch the test. It's a CI race, just rerun the job. password=[redacted]",
		"ASSISTANT: Understood: rerun the failed job, tag only on green.",
	} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("digest lacks %q\n%s", want, d.Text)
		}
	}
	if !strings.Contains(d.Text, "OUTPUT: SUCCESS OUTPUT KEPT AMONG THE LAST 20") {
		t.Errorf("a successful result among the last 20 is kept")
	}
	for _, bad := range []string{"hidden", "/clear", "partial line"} {
		if strings.Contains(d.Text, bad) {
			t.Errorf("digest has %q", bad)
		}
	}
	if d.Mine != 3 || d.Signals != 3 || d.Entries != 8 {
		t.Errorf("Mine=%d Signals=%d Entries=%d, want 3, 3 and 8", d.Mine, d.Signals, d.Entries)
	}
	if got := d.Day.Format("2006-01-02"); got != "2026-09-20" {
		t.Errorf("Day = %s", got)
	}
	whole, _ := os.ReadFile("testdata/claude.jsonl")
	if d.End != int64(strings.LastIndexByte(string(whole), '\n')+1) {
		t.Errorf("End = %d, want the offset after the last newline", d.End)
	}
}

func TestBuildFromOffsetAndShrunkFile(t *testing.T) {
	whole, _ := os.ReadFile("testdata/claude.jsonl")
	half := int64(strings.Index(string(whole), `"No, don't`))
	half = int64(strings.LastIndexByte(string(whole[:half]), '\n') + 1)
	d, _ := Build("claude", "testdata/claude.jsonl", half, MaxDigest)
	if strings.Contains(d.Text, "Fix the flaky test") || !strings.Contains(d.Text, "rerun the job") {
		t.Fatalf("offset not honoured:\n%s", d.Text)
	}
	// An offset past the end (the file was replaced) reads from the start.
	d, _ = Build("claude", "testdata/claude.jsonl", 1<<40, MaxDigest)
	if !strings.Contains(d.Text, "Fix the flaky test") {
		t.Fatal("a shrunk file must be read from the start")
	}
}

func TestBuildCapsHugeEntriesAndElidesTheMiddle(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	huge := strings.Repeat("x", 3_000_000)
	b.WriteString(`{"type":"user","timestamp":"2026-09-20T10:00:00Z","message":{"role":"user","content":"FIRST ` + huge + `"}}` + "\n")
	for i := 0; i < 6000; i++ {
		b.WriteString(`{"type":"assistant","timestamp":"2026-09-20T10:00:01Z","message":{"content":[{"type":"text","text":"middle turn with some words in it"}]}}` + "\n")
	}
	b.WriteString(`{"type":"user","timestamp":"2026-09-20T11:00:00Z","message":{"role":"user","content":"LAST"}}` + "\n")
	p := filepath.Join(dir, "big.jsonl")
	os.WriteFile(p, []byte(b.String()), 0o600)
	d, err := Build("claude", p, 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Text) > MaxDigest+200 {
		t.Fatalf("digest is %d bytes", len(d.Text))
	}
	if !strings.Contains(d.Text, "USER: FIRST") || !strings.Contains(d.Text, "USER: LAST") || !strings.Contains(d.Text, "turns elided") {
		t.Fatalf("start, end or elision missing")
	}
}

func TestLongKeyOutputIsRedactedBeforeItIsCut(t *testing.T) {
	dir := t.TempDir()
	key := "-----BEGIN PRIVATE KEY-----\n" + strings.Repeat("KEYBODY0123456789abcdef\n", 40) + "-----END PRIVATE KEY-----"
	b, _ := json.Marshal(key)
	line := `{"type":"user","timestamp":"2026-09-20T10:00:01Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":` + string(b) + `}]}}` + "\n"
	p := filepath.Join(dir, "k.jsonl")
	os.WriteFile(p, []byte(line), 0o600)
	d, _ := Build("claude", p, 0, MaxDigest)
	if strings.Contains(d.Text, "KEYBODY") || !strings.Contains(d.Text, "OUTPUT: [redacted]") {
		t.Fatalf("key body leaked:\n%s", d.Text)
	}
}

func TestWorth(t *testing.T) {
	if (Digest{Entries: 7}).Worth() || !(Digest{Entries: 8}).Worth() || !(Digest{Entries: 1, Signals: 1}).Worth() {
		t.Fatal("Worth is: at least 8 entries, or any correction signal")
	}
}

func TestOnlyTheLast20SuccessfulOutputsAreKept(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < 25; i++ {
		fmt.Fprintf(&b, `{"type":"assistant","timestamp":"2026-09-20T10:00:00Z","message":{"content":[{"type":"tool_use","id":"t%d","name":"Bash","input":{"command":"step %d"}}]}}`+"\n", i, i)
		fmt.Fprintf(&b, `{"type":"user","timestamp":"2026-09-20T10:00:01Z","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t%d","content":"result-%02d %s"}]}}`+"\n", i, i, strings.Repeat("y", 500))
	}
	p := filepath.Join(dir, "t.jsonl")
	os.WriteFile(p, []byte(b.String()), 0o600)
	d, _ := Build("claude", p, 0, MaxDigest)
	if strings.Contains(d.Text, "result-04") || !strings.Contains(d.Text, "result-05") || !strings.Contains(d.Text, "result-24") {
		t.Fatalf("keep the last 20 successful outputs only:\n%s", d.Text)
	}
	if strings.Contains(d.Text, strings.Repeat("y", 301)) {
		t.Fatal("a kept output is cut to 300 characters")
	}
	if d.Entries != 25 {
		t.Fatalf("Entries = %d: kept outputs are not entries", d.Entries)
	}
}

func TestBuildCodex(t *testing.T) {
	d, err := Build("codex", "testdata/codex.jsonl", 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"USER: Why does kubectl hang on cluster-a?", "TOOL exec_command: kubectl get nodes",
		"ERROR: Process exited with code 1", "ASSISTANT: The API endpoint times out.", "[you interrupted]"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("lacks %q\n%s", want, d.Text)
		}
	}
	if strings.Contains(d.Text, "AGENTS.md") || strings.Contains(d.Text, "hidden") {
		t.Errorf("injected or reasoning text leaked:\n%s", d.Text)
	}
	if d.Mine != 1 || d.Signals != 2 {
		t.Errorf("Mine=%d Signals=%d", d.Mine, d.Signals)
	}
}

func TestBuildCopilot(t *testing.T) {
	d, err := Build("copilot", "testdata/copilot.jsonl", 0, MaxDigest)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"USER: Rename the Ceph section", "ASSISTANT: I'll edit Ceph.jsx.",
		"TOOL edit: /home/u/web/Ceph.jsx", "ERROR: Error: Failed to find expected lines", "[you rejected]",
		"OUTPUT: 3 files changed", "ERROR: no such host", "ERROR: failed"} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("lacks %q\n%s", want, d.Text)
		}
	}
	if strings.Count(d.Text, "ERROR:") != 3 || d.Signals != 4 {
		t.Errorf("want 3 ERROR entries and 4 signals, got Signals=%d\n%s", d.Signals, d.Text)
	}
}

// A read that fails part way is an error, not a short digest taken as the
// whole session. A directory opens and seeks, then fails to read (EISDIR).
func TestBuildReadErrorIsAnError(t *testing.T) {
	if _, err := Build("claude", t.TempDir(), 0, MaxDigest); err == nil {
		t.Fatal("a failed read made a digest")
	}
}
