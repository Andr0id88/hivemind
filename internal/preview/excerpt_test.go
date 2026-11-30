package preview

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExcerptReadableMarkdownWithoutActiveContent(t *testing.T) {
	src := []byte("# Review\n\nA **clear** [decision](https://example.invalid) &amp; ![diagram](https://example.invalid/private.png).\n\n<script>secretScript()</script>\n\n<img src=x onerror=secretEvent()>\n\n- Keep `code`\n- Next step\n\n```go\nfmt.Println(1)\n```\n")
	got := Excerpt(src)
	for _, want := range []string{"Review A clear decision & diagram.", "Keep code", "Next step", "fmt.Println(1)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	for _, bad := range []string{"secretScript", "secretEvent", "https://", "<img", "<script", "**"} {
		if strings.Contains(got, bad) {
			t.Errorf("unsafe or unreadable %q in %q", bad, got)
		}
	}
}

func TestExcerptUnicodeBoundAndWhitespace(t *testing.T) {
	got := Excerpt([]byte(strings.Repeat("ø界 ", 400)))
	if !utf8.ValidString(got) || utf8.RuneCountInString(got) != ExcerptRunes+1 || !strings.HasSuffix(got, "…") {
		t.Fatalf("invalid bounded Unicode excerpt: %q", got)
	}
	if got := Excerpt([]byte("one\n\ntwo\t three\x01")); got != "one two three" {
		t.Fatalf("whitespace: %q", got)
	}
	if got := Excerpt([]byte("\n\n")); got != "" {
		t.Fatalf("empty: %q", got)
	}
}
