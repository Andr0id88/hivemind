package preview

import (
	"strings"
	"testing"
)

func TestMarkdownDropsRawHTMLAndScripts(t *testing.T) {
	out, err := Markdown([]byte("# T\n\n<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[x](javascript:alert(1))\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "onerror", "javascript:"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q survived:\n%s", bad, out)
		}
	}
	if !strings.Contains(out, "<h1") {
		t.Errorf("no heading:\n%s", out)
	}
}

func TestMarkdownRendersTables(t *testing.T) {
	out, err := Markdown([]byte("| a | b |\n|---|---|\n| 1 | 2 |\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "<table>") || !strings.Contains(out, "<td>2</td>") {
		t.Errorf("no table:\n%s", out)
	}
}

func TestMarkdownImagesAreTheirAltText(t *testing.T) {
	out, err := Markdown([]byte("![a hexagon pattern](/home/u/secret.png)\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "<img") || strings.Contains(out, "secret.png") || !strings.Contains(out, "a hexagon pattern") {
		t.Errorf("image not replaced by its alt text:\n%s", out)
	}
}

func TestMarkdownNoJavascriptHrefInAnyForm(t *testing.T) {
	for _, in := range []string{
		"[x](JaVaScRiPt:alert(1))",
		"<javascript:alert(1)>",
		"javascript:alert(1)",
		"[x](vbscript:msgbox(1))",
		"[x](data:text/html,<b>hi</b>)",
		"[x]: JaVaScRiPt:alert(1)\n\n[x]",
	} {
		out, err := Markdown([]byte(in + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		l := strings.ToLower(out)
		for _, bad := range []string{`href="javascript:`, `href="vbscript:`, `href="data:`} {
			if strings.Contains(l, bad) {
				t.Errorf("%q: %q in output:\n%s", in, bad, out)
			}
		}
	}
}

func TestMarkdownLinkSchemeAllowlist(t *testing.T) {
	for _, in := range []string{
		"[x](data:image/png;base64,AA)",
		"<data:image/png;base64,AA>",
		"[x](ms-msdt:foo)",
		"[x](intent:foo)",
		"[x](./notes.md)",
		"[x](#frag)",
	} {
		out, err := Markdown([]byte(in + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{`href="data:`, `ms-msdt:`, `intent:`, `./notes.md`, `href="#`} {
			if strings.Contains(out, bad) {
				t.Errorf("%q: %q in output:\n%s", in, bad, out)
			}
		}
	}
	for in, want := range map[string]string{
		"[x](https://example.com/a?b=c)": `href="https://example.com/a?b=c"`,
		"[x](HTTP://example.com)":        `href="HTTP://example.com"`,
		"<mailto:a@b.c>":                 `href="mailto:a@b.c"`,
		"<a@b.c>":                        `href="mailto:a@b.c"`,
		"see https://example.com now":    `href="https://example.com"`,
	} {
		out, err := Markdown([]byte(in + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%q: want %s in:\n%s", in, want, out)
		}
	}
}
