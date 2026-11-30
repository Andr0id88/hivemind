package live

import (
	"os"
	"path/filepath"
	"strings"
)

// Antigravity CLI (agy) exports no conversation id to its own environment:
// ANTIGRAVITY_CONVERSATION_ID appears only in the shell commands it runs,
// and only while one runs. Its cache/last_conversations.json names the
// latest conversation per folder, not per process. What is tied to the
// process is the lock it holds while a conversation is open:
// <root>/presence/<id>.lock, opened and flock'd by agy for as long as that
// conversation is the current one, and released (the file stays) when agy
// exits or /clear starts another. Its conversation databases are not used:
// after /clear agy keeps the old one open beside the new one.
//
// Observed with agy 1.5.9 on 2026-11-15.

// antigravityConversation is the conversation an agy process holds the
// presence lock of: fdDir is its /proc/<pid>/fd, root agy's own directory
// (~/.gemini/antigravity-cli). Exactly one conversation, or "" for none or
// more than one, since a wrong conversation is worse than none.
func antigravityConversation(fdDir, root string) string {
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return "" // gone, or another user's
	}
	presence := filepath.Join(filepath.Clean(root), "presence")
	found := ""
	for _, e := range entries {
		target, err := os.Readlink(filepath.Join(fdDir, e.Name()))
		if err != nil || filepath.Dir(target) != presence {
			continue
		}
		id, ok := strings.CutSuffix(filepath.Base(target), ".lock")
		if !ok || !sessionID.MatchString(id) {
			continue
		}
		if found != "" && found != id {
			return ""
		}
		found = id
	}
	return found
}

// antigravityRoot is agy's directory as /proc/<pid>/fd links name it:
// those links are resolved paths, so a home or ~/.gemini reached through a
// symlink is resolved too. A root that cannot be resolved is used cleaned.
func antigravityRoot(root string) string {
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		return resolved
	}
	return filepath.Clean(root)
}
