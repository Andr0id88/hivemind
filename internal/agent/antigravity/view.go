package antigravity

import (
	"errors"
	"fmt"

	"github.com/Andr0id88/hivemind/internal/agent"
)

// ErrBeingWritten is a conversation agy kept writing through every copy
// attempt. It wraps agent.ErrRetry, so callers that retry still see it.
var ErrBeingWritten = fmt.Errorf("Gemini is writing this conversation right now; try again in a moment: %w", agent.ErrRetry)

// ReadForView reads a conversation for something a person looks at or
// hands on (the timeline, a session export, a takeover, a brain sweep
// digest). It is ReadConversation, except that a read that collided with
// agy's writing is ErrBeingWritten with nothing read, so no caller can
// mistake it for an empty conversation.
func ReadForView(path string) (Conversation, error) {
	c, err := ReadConversation(path)
	if errors.Is(err, agent.ErrRetry) {
		return Conversation{}, ErrBeingWritten
	}
	return c, err
}
