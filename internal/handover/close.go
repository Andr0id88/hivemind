package handover

// CloseDecision says whether a finished handover closes its partner's pane,
// and why not when it does not.
type CloseDecision struct {
	Close  bool   `json:"close"`
	Reason string `json:"reason,omitempty"`
}

// DecideClose closes the pane only when the partner finished and its
// conversation can be resumed later; anything else leaves it open so no work
// or conversation is lost.
func DecideClose(status Status, keep bool, conversation string) CloseDecision {
	switch {
	case status == Closed:
		return CloseDecision{Reason: "closed before it finished"}
	case status != Done:
		return CloseDecision{Reason: "still running"}
	case keep:
		return CloseDecision{Reason: "kept with --keep"}
	case conversation == "":
		return CloseDecision{Reason: "conversation ID not found; pane left open so the conversation is not lost"}
	}
	return CloseDecision{Close: true}
}
