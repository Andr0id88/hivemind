package commands

// ContainsCredentialMaterial reuses the command index's secret patterns without
// masking private hostnames. Portable backups omit a flagged file rather than
// silently changing its contents. It cannot identify arbitrary unnamed secrets.
func ContainsCredentialMaterial(text string) bool {
	return privateBlock.MatchString(text) || structuredSecret.MatchString(text) || Mask(text) != text
}
