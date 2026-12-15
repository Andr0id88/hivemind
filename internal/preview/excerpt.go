package preview

import (
	"html"
	"strings"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

const ExcerptRunes = 360

// Excerpt is a plain-text glimpse of the immutable Markdown snapshot. Raw HTML
// is omitted, links/images contribute only their labels, and no resource loads.
// Callers must render this as text, never as HTML.
func Excerpt(src []byte) string {
	root := md.Parser().Parse(text.NewReader(src))
	var out strings.Builder
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if out.Len() > ExcerptRunes*8 {
			return ast.WalkStop, nil
		}
		if !entering {
			if n.Type() == ast.TypeBlock {
				out.WriteByte(' ')
			}
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.HTMLBlock, *ast.RawHTML:
			return ast.WalkSkipChildren, nil
		case *ast.Text:
			out.Write(node.Segment.Value(src))
			if node.SoftLineBreak() || node.HardLineBreak() {
				out.WriteByte(' ')
			}
		case *ast.String:
			out.Write(node.Value)
		case *ast.AutoLink:
			out.Write(node.Label(src))
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			lines := n.Lines()
			for i := 0; i < lines.Len() && out.Len() <= ExcerptRunes*8; i++ {
				line := lines.At(i)
				out.Write(line.Value(src))
				out.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	return TextExcerpt(html.UnescapeString(out.String()))
}

// TextExcerpt preserves literal markup and entity names in source files.
func TextExcerpt(value string) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return ' '
		}
		return r
	}, value)
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) > ExcerptRunes {
		return string(runes[:ExcerptRunes]) + "…"
	}
	return value
}
