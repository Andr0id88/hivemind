package userconfig

import (
	"fmt"
	"math"
	"path/filepath"
)

// Budget is exactly one weekly limit, configured by hand. Hivemind never
// writes the configuration file or restricts agents when a limit is reached.
type Budget struct {
	Tokens int64   `json:"tokens" toml:"tokens"`
	USD    float64 `json:"usd" toml:"usd"`
}

func validateBudgets(raw map[string]Budget) (map[string]Budget, error) {
	out := map[string]Budget{}
	for path, b := range raw {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == string(filepath.Separator) {
			return nil, fmt.Errorf("budgets.%s: use a clean absolute repository path", path)
		}
		if b.Tokens < 0 || b.USD < 0 || math.IsNaN(b.USD) || math.IsInf(b.USD, 0) || (b.Tokens > 0) == (b.USD > 0) {
			return nil, fmt.Errorf("budgets.%s: choose exactly one positive tokens or usd limit", path)
		}
		out[path] = b
	}
	return out, nil
}
