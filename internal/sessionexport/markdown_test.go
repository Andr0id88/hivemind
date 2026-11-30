package sessionexport

import (
	"strings"
	"testing"
	"time"
)

func TestMaskedChronologyAndStatus(t *testing.T) {
	zero, fail := 0, 7
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p, err := Render(Session{Agent: "codex", ID: "s", Project: "/repo/build.example.invalid", Entries: []Entry{{At: at.Add(time.Second), Kind: "answer", Text: "token=secret-result"}, {At: at, Kind: "prompt", Text: "Check 192.0.2.1\n```\n<script>bad</script>"}, {At: at, Kind: "command", Text: "true", Exit: &zero}, {At: at, Kind: "command", Text: "false", Exit: &fail}, {At: at, Kind: "command", Text: "unknown"}, {At: at, Kind: "command", Text: "blocked", Blocked: true}, {At: at, Kind: "tool", Tool: "shell", Text: "</pre></details><script>bad</script> host=runner", Failed: true}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"build.example.invalid", "192.0.2.1", "secret-result", "host=runner", "<script>bad</script> host"} {
		if strings.Contains(p.Markdown, raw) {
			t.Errorf("unmasked %q", raw)
		}
	}
	for _, want := range []string{"Exit code: 0", "Exit code: 7", "Exit status unavailable", "Blocked before execution", "<details>", "&lt;/pre&gt;", "````text", "[MASKED]"} {
		if !strings.Contains(p.Markdown, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Index(p.Markdown, "## Prompt") > strings.Index(p.Markdown, "## Assistant message") {
		t.Fatal("not chronological")
	}
	if p.Masked != 4 {
		t.Fatalf("masked %d", p.Masked)
	}
}
