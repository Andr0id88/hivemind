package preview

import (
	"html"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHighlightLimitKeepsWholeRunes(t *testing.T) {
	// A comment spanning the budget ends with a partially scanned multi-byte rune.
	source := "//" + strings.Repeat("x", (256<<10)-3) + "ø <img>"
	result := Source("large.go", []byte(source))
	if !utf8.ValidString(result) {
		t.Fatal("highlighted markup splits a Unicode character")
	}
	if got := html.UnescapeString(regexp.MustCompile("<[^>]+>").ReplaceAllString(result, "")); got != source {
		t.Fatal("changed content at the end of a large document")
	}
}

func TestSourceCRLFPreservesLineCount(t *testing.T) {
	for path, sample := range map[string]string{
		"main.go": "// comment\r\nconst n = 2\r\n",
		"change.diff": "-old\r\n+new\r\n",
	} {
		markup := Source(path, []byte(sample))
		// HTML normalizes line endings before interpreting token spans.
		parsed := strings.ReplaceAll(strings.ReplaceAll(markup, "\r\n", "\n"), "\r", "\n")
		got := html.UnescapeString(regexp.MustCompile("<[^>]+>").ReplaceAllString(parsed, ""))
		if got != strings.ReplaceAll(sample, "\r\n", "\n") {
			t.Errorf("%s changed line breaks: %q", path, got)
		}
	}
}
