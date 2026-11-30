package copilot

func (*parser) FormatKind() string { return "copilot-events" }

// FormatKind is the envelope of the event logs format diagnostics check.
func (*Adapter) FormatKind() string { return (*parser)(nil).FormatKind() }

// Command envelopes were already decoded and matched by Line. Avoid decoding
// megabytes of tool output a second time solely to classify the same record.
func (p *parser) FormatValidated() bool { return p.formatValidated }
