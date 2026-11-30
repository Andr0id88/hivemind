package codex

func (*parser) FormatKind() string { return "codex-rollout" }

// FormatKind is the envelope of the rollouts format diagnostics check.
func (*Adapter) FormatKind() string { return (*parser)(nil).FormatKind() }

// Command envelopes were already decoded and matched by Line. Avoid decoding
// megabytes of tool output a second time solely to classify the same record.
func (p *parser) FormatValidated() bool { return p.formatValidated }
