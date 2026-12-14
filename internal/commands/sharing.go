package commands

import (
	"net/netip"
	"regexp"
	"strings"
)

// SharingMarker is deliberately visible in both the review and saved Markdown.
const SharingMarker = "[MASKED]"

var privateBlock = regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(?:-----END [A-Z ]*PRIVATE KEY-----|$)`)
var networkWord = regexp.MustCompile(`[A-Za-z0-9_:][A-Za-z0-9_.:%-]*`)
var hostName = regexp.MustCompile(`(?i)^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z][a-z0-9-]{1,62}\.?$`)
var structuredSecret = regexp.MustCompile(`(?im)(["']?(?:password|passwd|token|secret|api[_-]?key|access[_-]?key|private[_-]?key|client[_-]?secret)["']?\s*:\s*)(` + doubleQuotedValue + `|'[^'\n]*'|[^\s,}]+)`)
var hostCommand = regexp.MustCompile(`(?i)(\b(?:ssh|sftp|ping|ping6|traceroute|tracepath|nslookup|dig)\s+)[a-z0-9][a-z0-9_.:-]*`)
var urlAuthority = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/\s]+`)
var sshHost = regexp.MustCompile(`(@)[a-zA-Z0-9][a-zA-Z0-9_.-]*`)
var namedHost = regexp.MustCompile(`(?i)(\b(?:host(?:name)?|server|endpoint)\s*[=:]\s*["']?)[^\s"',;]+`)

// MaskForSharing extends the command index's credential rules with network
// identifiers and PEM keys. Deliberately conservative: dotted filenames may
// also be hidden. Pattern matching cannot identify arbitrary unnamed secrets;
// the user reviews the exact masked document before saving it.
func MaskForSharing(s string) string {
	s = privateBlock.ReplaceAllString(s, SharingMarker)
	s = strings.ReplaceAll(Mask(s), dots, SharingMarker)
	if strings.Contains(s, ":") {
		s = structuredSecret.ReplaceAllString(s, "${1}"+SharingMarker)
	}
	s = hostCommand.ReplaceAllString(s, "${1}"+SharingMarker)
	if strings.Contains(s, "://") {
		s = urlAuthority.ReplaceAllString(s, "${1}"+SharingMarker)
	}
	s = sshHost.ReplaceAllString(s, "${1}"+SharingMarker)
	if strings.ContainsAny(s, ":=") {
		s = namedHost.ReplaceAllString(s, "${1}"+SharingMarker)
	}
	if !strings.ContainsAny(s, ".:") {
		return s
	}
	return networkWord.ReplaceAllStringFunc(s, func(word string) string {
		candidate := strings.TrimRight(word, ".")
		// All address forms and dotted hostnames contain a dot or colon.
		// Avoid building parse errors for every word of ordinary prose.
		if !strings.ContainsAny(candidate, ".:") {
			return word
		}
		if _, err := netip.ParseAddr(candidate); err == nil {
			return SharingMarker
		}
		// A hostname may carry a port; IPv6 was handled above.
		host, _, found := strings.Cut(candidate, ":")
		if found {
			if _, err := netip.ParseAddrPort(candidate); err == nil {
				return SharingMarker
			}
			if _, err := netip.ParseAddr(host); err == nil {
				return SharingMarker
			}
		}
		if hostName.MatchString(host) {
			return SharingMarker
		}
		return word
	})
}
