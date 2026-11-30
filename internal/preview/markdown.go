package preview

import (
	"bytes"
	"html"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// altText renders an image as its alt text: which local files a document
// may show is not decided, and a document from another agent must not
// make the window load anything.
type altText struct{}

func (altText) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindImage, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			w.WriteString(`<span class="alt">`)
			w.WriteString(html.EscapeString(string(plainText(n, src))))
			w.WriteString(`</span>`)
		}
		return ast.WalkSkipChildren, nil
	})
}

// allowedHref returns dest when its scheme is http, https or mailto and
// otherwise nil. goldmark's own check is a denylist (it lets data:image/png
// through and knows nothing of ms-msdt: or intent:), and relative and
// fragment links go nowhere in the viewer.
func allowedHref(dest []byte) []byte {
	d := strings.TrimSpace(string(dest))
	i := strings.IndexByte(d, ':')
	if i < 0 {
		return nil
	}
	switch strings.ToLower(d[:i]) {
	case "http", "https", "mailto":
		return []byte(d)
	}
	return nil
}

// links renders Link and AutoLink with the scheme allowlist, escaping the
// href the way goldmark does.
type links struct{}

func (links) RegisterFuncs(r renderer.NodeRendererFuncRegisterer) {
	r.Register(ast.KindLink, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			w.WriteString("</a>")
			return ast.WalkContinue, nil
		}
		l := n.(*ast.Link)
		w.WriteString(`<a href="`)
		w.Write(util.EscapeHTML(util.URLEscape(allowedHref(l.Destination), true)))
		w.WriteByte('"')
		if l.Title != nil {
			w.WriteString(` title="`)
			w.Write(util.EscapeHTML(l.Title))
			w.WriteByte('"')
		}
		w.WriteByte('>')
		return ast.WalkContinue, nil
	})
	r.Register(ast.KindAutoLink, func(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		a := n.(*ast.AutoLink)
		url := a.URL(src)
		if a.AutoLinkType == ast.AutoLinkEmail && !bytes.HasPrefix(bytes.ToLower(url), []byte("mailto:")) {
			url = append([]byte("mailto:"), url...)
		}
		w.WriteString(`<a href="`)
		w.Write(util.EscapeHTML(util.URLEscape(allowedHref(url), false)))
		w.WriteString(`">`)
		w.Write(util.EscapeHTML(a.Label(src)))
		w.WriteString("</a>")
		return ast.WalkContinue, nil
	})
}

// plainText collects the text under n, ignoring markup.
func plainText(n ast.Node, src []byte) []byte {
	var b bytes.Buffer
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		default:
			b.Write(plainText(c, src))
		}
	}
	return b.Bytes()
}

// md renders in goldmark's safe mode: raw HTML is omitted and javascript:
// and similar links are emptied. Never add html.WithUnsafe().
var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(altText{}, 100), util.Prioritized(links{}, 100))),
)

// Markdown renders a document to HTML. The source is untrusted.
func Markdown(src []byte) (string, error) {
	var b bytes.Buffer
	if err := md.Convert(src, &b); err != nil {
		return "", err
	}
	return b.String(), nil
}
