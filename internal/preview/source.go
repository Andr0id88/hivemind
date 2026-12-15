package preview

import (
	"bytes"
	"html"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Only explicitly supported text files enter the document path. The extension
// selects a fixed lexer, never a renderer or resource supplied by the file.
func documentMIME(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return "text/markdown"
	case ".txt", ".log", ".json", ".jsonl", ".yaml", ".yml", ".toml", ".diff", ".patch",
		".go", ".py", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".svelte", ".vue",
		".rs", ".sh", ".bash", ".zsh", ".fish", ".rb", ".php", ".pl", ".lua",
		".c", ".h", ".cc", ".hh", ".cpp", ".hpp", ".cs", ".java", ".kt", ".swift",
		".html", ".htm", ".css", ".scss", ".xml", ".sql", ".tf", ".hcl", ".ini", ".conf":
		return "text/plain"
	}
	switch strings.ToLower(filepath.Base(path)) {
	case "makefile", "dockerfile", "containerfile", "go.mod":
		return "text/plain"
	}
	return ""
}

// RE2 keeps scanning linear even for incomplete strings and comments. Named
// captures double as a closed list of style names, independent of input bytes.
const (
	quoted   = "(?P<str>\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|\x60[^\x60]*\x60)"
	literals = `(?P<num>\b(?:0x[\da-fA-F]+|\d+(?:\.\d+)?|true|false|null|nil|None|True|False)\b)`
	keywords = `(?P<key>\b(?:as|async|await|break|case|catch|class|const|continue|def|defer|do|else|enum|export|extends|fn|for|from|func|function|go|if|impl|import|in|interface|let|match|mod|mut|new|package|private|pub|public|range|return|static|struct|switch|throw|try|type|use|var|while|with|yield)\b)`
)

var (
	sourceTokens = regexp.MustCompile(strings.Join([]string{`(?P<comment>//[^\n]*|/\*(?s:.*?)\*/|#[^\n]*)`, quoted, literals, keywords, `(?P<tag></?[a-zA-Z][\w:-]*|\$[\w]+)`}, "|"))
	configTokens = regexp.MustCompile(strings.Join([]string{`(?P<comment>#[^\n]*)`, `(?P<key>\b[\w.-]+[ \t]*[:=]|\[[\w.-]+\])`, quoted, literals}, "|"))
	sqlTokens    = regexp.MustCompile(strings.Join([]string{`(?P<comment>--[^\n]*|/\*(?s:.*?)\*/)`, quoted, literals, `(?i)(?P<key>\b(?:select|update|delete|insert|into|from|where|group|order|by|join|left|right|as|on|create|table|values|set|limit|and|or)\b)`}, "|"))
	diffTokens   = regexp.MustCompile(`(?m)^(?:(?P<key>(?:@@|diff |index |\+\+\+ |--- ).*)|(?P<add>\+.*)|(?P<del>-.*))`)
	logTokens    = regexp.MustCompile(`(?i)\b(?:(?P<del>fatal|error|panic)|(?P<num>warn|warning)|(?P<key>info)|(?P<comment>trace|debug))\b`)
)

func lexer(path string) *regexp.Regexp {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt":
		return nil
	case ".log":
		return logTokens
	case ".diff", ".patch":
		return diffTokens
	case ".yaml", ".yml", ".toml", ".json", ".jsonl", ".ini", ".conf", ".hcl", ".tf":
		return configTokens
	case ".sql":
		return sqlTokens
	}
	return sourceTokens
}

// Source is rendered only by Doc. Limit both the CPU budget and the number
// of spans the webview must lay out. The remaining text is always included.
func Source(path string, src []byte) string {
	// Normalize before inserting markup. A span between CR and LF would
	// make the browser turn one line ending into two.
	if bytes.Contains(src, []byte("\r\n")) {
		src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	}
	const maxHighlightBytes, maxTokens = 256 << 10, 12000
	var b strings.Builder
	b.WriteString(`<pre class="preview-source"><code>`)
	pos := 0
	if re := lexer(path); re != nil {
		limit := min(len(src), maxHighlightBytes)
		for limit > 0 && limit < len(src) && !utf8.RuneStart(src[limit]) {
			limit--
		}
		names := re.SubexpNames()
		for _, match := range re.FindAllSubmatchIndex(src[:limit], maxTokens) {
			for i, name := range names {
				if name == "" || match[2*i] < 0 {
					continue
				}
				b.WriteString(html.EscapeString(string(src[pos:match[0]])))
				b.WriteString(`<span class="tok-` + name + `">`)
				b.WriteString(html.EscapeString(string(src[match[0]:match[1]])))
				b.WriteString("</span>")
				pos = match[1]
				break
			}
		}
	}
	b.WriteString(html.EscapeString(string(src[pos:])))
	b.WriteString("</code></pre>")
	return b.String()
}
