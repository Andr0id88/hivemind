// Package shell quotes words for a POSIX shell.
package shell

import "strings"

// Quote leaves a word that needs no quoting as it is and single-quotes the
// rest, so a command shown to the user stays readable.
func Quote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:@%+", r))
	}) < 0 {
		return s
	}
	return QuoteAll(s)
}

// QuoteAll always single-quotes. For text written into config files, where
// the exact bytes must not depend on the word.
func QuoteAll(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Join quotes each word with Quote and joins them with spaces.
func Join(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		q[i] = Quote(a)
	}
	return strings.Join(q, " ")
}
