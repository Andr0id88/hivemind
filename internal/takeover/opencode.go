package takeover

import (
	"path/filepath"
	"strings"

	"github.com/Andr0id88/hivemind/internal/agent/opencode"
)

// readOpencode is an opencode session's last reply and the files its write
// and edit calls changed, read from its database through the opencode
// package; relative paths are the session's folder's. Only the reply's own
// text is read: tool output, commands and reasoning never are. A database
// that cannot be read, or a session it does not hold, is an error, never a
// handoff without its last message.
func readOpencode(path, dir string) (Summary, error) {
	ses, err := opencode.ReadSession(path)
	if err != nil {
		return Summary{}, err
	}
	s := Summary{From: "opencode", Dir: dir}
	seen := map[string]bool{}
	var lastErr error
	for _, m := range ses.Messages {
		if m.Type != "assistant" {
			continue
		}
		if t, err := opencode.ReplyTextChecked(m); err != nil || t != "" {
			s.Last, lastErr = t, err
		}
		for _, p := range m.Parts {
			if p.Type != "tool" {
				continue
			}
			t, err := opencode.ParseTool(m, p)
			if err != nil || !t.CompletedWrite() {
				continue
			}
			f := t.File
			if !filepath.IsAbs(f) && ses.Directory != "" {
				f = filepath.Join(ses.Directory, f)
			}
			if filepath.IsAbs(f) && dir != "" {
				if r, err := filepath.Rel(dir, f); err == nil && !strings.HasPrefix(r, "..") {
					f = r
				}
			}
			if !seen[f] {
				seen[f] = true
				s.Files = append(s.Files, f)
			}
		}
	}
	if lastErr != nil {
		return Summary{}, lastErr
	}
	return s, nil
}
