package issues

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Brief is the user's reviewed scope for one issue, kept with its local queue
// entry and task. Issue prose alone cannot silently substitute for acceptance.
type Brief struct {
	Scope      string `json:"scope"`
	Acceptance string `json:"acceptance"`
	Checks     string `json:"checks"`
}

func (b Brief) Validate() error {
	for _, field := range []struct{ name, value string }{{"scope", b.Scope}, {"acceptance criteria", b.Acceptance}, {"completion checks", b.Checks}} {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("provide %s before starting issue work", field.name)
		}
		if len(field.value) > 16000 {
			return fmt.Errorf("%s exceeds 16000 bytes", field.name)
		}
	}
	return nil
}
func ReviewedPrompt(i Issue, b Brief) (string, error) {
	if err := b.Validate(); err != nil {
		return "", err
	}
	if strings.TrimSpace(i.URL) == "" || i.Number < 1 {
		return "", errors.New("issue identity is missing")
	}
	return Prompt(i) + fmt.Sprintf("\n\nReviewed scope:\n%s\n\nAcceptance criteria:\n%s\n\nCompletion checks:\n%s\n\nPrepare committed, reviewable work. Hivemind must independently run the configured required check before integration. An agent's claim or review is not passing check evidence. Do not merge, push, publish, comment on or close the issue automatically. Report blockers and anything not verified.\n", strings.TrimSpace(b.Scope), strings.TrimSpace(b.Acceptance), strings.TrimSpace(b.Checks)), nil
}

func Revision(i Issue) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%s\x00%s", i.Number, i.Title, i.Body, i.UpdatedAt.UTC().Format(time.RFC3339Nano))))
	return hex.EncodeToString(sum[:])
}
