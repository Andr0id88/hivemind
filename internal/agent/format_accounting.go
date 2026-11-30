package agent

import (
	"encoding/json"
	"math"
	"strconv"
)

// Supplementary records are validated, not added to per-call usage. Their
// cumulative/billing/context figures are not interchangeable with token totals.
// A positive record without supported per-call usage in the same file warns.
func accountingObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var out map[string]json.RawMessage
	err := json.Unmarshal(raw, &out)
	return out, err == nil && out != nil
}
func nonnegativeNumber(raw json.RawMessage, integer bool) (positive, valid bool) {
	if len(raw) == 0 || raw[0] == '"' {
		return false, false
	}
	v, err := strconv.ParseFloat(string(raw), 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) || v < 0 || integer && math.Trunc(v) != v {
		return false, false
	}
	return v > 0, true
}
func accountingCounters(raw json.RawMessage, required []string, names ...string) (positive, valid bool) {
	values, ok := accountingObject(raw)
	if !ok {
		return false, false
	}
	for _, name := range required {
		if _, ok := values[name]; !ok {
			return false, false
		}
	}
	known := false
	for _, name := range names {
		if v, exists := values[name]; exists {
			p, ok := nonnegativeNumber(v, true)
			if !ok {
				return false, false
			}
			positive = positive || p
			known = true
		}
	}
	return positive, known
}

var codexCounters = []string{"input_tokens", "cached_input_tokens", "cache_write_input_tokens", "output_tokens", "reasoning_output_tokens", "total_tokens"}

func codexSupplement(raw json.RawMessage) (positive, valid bool) {
	p, ok := accountingObject(raw)
	if !ok {
		return false, false
	}
	for _, key := range []string{"usage", "turn_token_usage", "thread_token_usage"} {
		v, ok := accountingCounters(p[key], []string{"input_tokens", "output_tokens", "total_tokens"}, codexCounters...)
		if !ok {
			return false, false
		}
		positive = positive || v
	}
	return positive, true
}
func claudeSupplement(raw json.RawMessage) (positive, valid bool) {
	p, ok := accountingObject(raw)
	if !ok {
		return false, false
	}
	if cost, exists := p["totalCostUSD"]; exists {
		positive, ok = nonnegativeNumber(cost, false)
		if !ok {
			return false, false
		}
	}
	models, ok := accountingObject(p["modelUsage"])
	if !ok {
		return false, false
	}
	for _, usage := range models {
		v, ok := accountingCounters(usage, nil, "inputTokens", "outputTokens", "thinkingTokens", "cacheReadInputTokens", "cacheCreationInputTokens", "cacheCreationEphemeral5mInputTokens", "cacheCreationEphemeral1hInputTokens")
		if !ok {
			return false, false
		}
		positive = positive || v
	}
	return positive, true
}
func copilotSupplement(raw json.RawMessage) (positive, valid bool) {
	p, ok := accountingObject(raw)
	if !ok {
		return false, false
	}
	positive, ok = nonnegativeNumber(p["totalNanoAiu"], true)
	if !ok {
		return false, false
	}
	if premium, exists := p["totalPremiumRequests"]; exists {
		v, ok := nonnegativeNumber(premium, false)
		if !ok {
			return false, false
		}
		positive = positive || v
	}
	return positive, true
}
func copilotMessageAccounting(raw json.RawMessage) (positive, valid bool) {
	p, ok := accountingObject(raw)
	if !ok {
		return false, false
	}
	message, ok := accountingObject(p["message"])
	if !ok {
		return false, false
	}
	if output, exists := message["outputTokens"]; exists {
		return nonnegativeNumber(output, true)
	}
	return false, true
}
