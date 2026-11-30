package claude

func (transcriptParser) FormatKind() string { return "claude-transcript" }

// FormatKind is the envelope of the transcripts format diagnostics check.
func (*Adapter) FormatKind() string { return transcriptParser{}.FormatKind() }
