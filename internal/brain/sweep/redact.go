// Package sweep turns finished agent sessions into proposed vault notes:
// a digest of each transcript, read by a tool-less model, checked, and
// kept until the user accepts or dismisses it.
package sweep

import "regexp"

// secrets are replaced before a digest leaves the machine. Hostnames are
// not: the vault holds them already.
var secrets = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----(?:.*?-----END [A-Z ]*PRIVATE KEY-----|.*)`), "[redacted]"},
	{regexp.MustCompile(`(?i)(authorization:\s*)[^'"\n]+`), "${1}[redacted]"},
	{regexp.MustCompile(`(?i)\b([A-Za-z0-9_]*(?:password|passwd|secret|token|api[_-]?key)[A-Za-z0-9_]*=)[^\s'"&]+`), "${1}[redacted]"},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+`), "[redacted]"},
	// Phone numbers: +CC and 8+ digits with spaces, dashes or parentheses,
	// or a bare Norwegian 8-digit mobile (4xxxxxxx, 9xxxxxxx). IPs, versions
	// and dates have dots or are shorter, and stay.
	{regexp.MustCompile(`\+\d{1,3}[\s-]?(?:\(\d{1,4}\)[\s-]?)?\d(?:[\s-]?\d){6,11}\b|\b[49]\d{7}\b`), "[redacted]"},
	{regexp.MustCompile(`\b(?:sk-ant-[A-Za-z0-9_-]{16,}|sk-[A-Za-z0-9]{20,}|gh[pousr]_[A-Za-z0-9]{30,}|glpat-[A-Za-z0-9_-]{20,}|xox[abpr]-[A-Za-z0-9-]{10,}|AKIA[0-9A-Z]{16})`), "[redacted]"},
}

// Redact replaces what looks like a credential.
func Redact(s string) string {
	for _, x := range secrets {
		s = x.re.ReplaceAllString(s, x.with)
	}
	return s
}
