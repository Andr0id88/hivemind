package analytics

import (
	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"sort"
	"time"
)

type BudgetReport struct {
	From         time.Time          `json:"from"`
	To           time.Time          `json:"to"`
	Repositories []RepositoryBudget `json:"repositories"`
	PriceAsOf    string             `json:"priceAsOf"`
}

type RepositoryBudget struct {
	Project       string        `json:"project"`
	Unit          string        `json:"unit"`
	Limit         float64       `json:"limit"`
	Used          float64       `json:"used"`
	UsedPct       float64       `json:"usedPct"`
	ElapsedPct    float64       `json:"elapsedPct"`
	UnpricedCalls int           `json:"unpricedCalls"`
	Forecast      quota.Outlook `json:"forecast"`
	Reached       bool          `json:"reached"`
	Warning       bool          `json:"warning"`
}

func BudgetWeek(now time.Time) (time.Time, time.Time) {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start = start.AddDate(0, 0, -(int(start.Weekday())+6)%7)
	return start, start.AddDate(0, 0, 7)
}

// BuildBudgets uses the same forecast as quota cards. Cumulative observations
// are sampled hourly from the first recorded call, with a final observation
// at now. Uniform sampling avoids weighting a burst by its number of calls.
// No zero-usage history is invented before the first indexed observation.
func BuildBudgets(st *store.Store, ts []tasks.Task, limits map[string]userconfig.Budget, now time.Time, scope string) (BudgetReport, error) {
	start, end := BudgetWeek(now)
	r := BudgetReport{From: start, To: end, Repositories: []RepositoryBudget{}, PriceAsOf: pricing.Default().AsOf}
	if len(limits) == 0 {
		return r, nil
	}
	repo := func(path string) string {
		best, result := "", path
		for _, t := range ts {
			if t.Worktree != "" && projectWithin(path, t.Worktree) && len(t.Worktree) > len(best) {
				best = t.Worktree
				result = t.Repo
			}
		}
		return result
	}
	scope = repo(scope)
	us, err := st.UsageSince(start)
	if err != nil {
		return r, err
	}
	sort.Slice(us, func(i, j int) bool { return us[i].At.Before(us[j].At) })
	byRepo := map[string][]agent.Usage{}
	for _, u := range us {
		if u.At.After(now) || !u.At.Before(end) {
			continue
		}
		path, best := repo(u.Project), ""
		for root := range limits {
			if projectWithin(path, root) && len(root) > len(best) {
				best = root
			}
		}
		if best != "" {
			byRepo[best] = append(byRepo[best], u)
		}
	}
	for root, b := range limits {
		// A selected subdirectory shows its owning repository's complete budget.
		if scope != "" && !projectWithin(root, scope) && !projectWithin(scope, root) {
			continue
		}
		row := RepositoryBudget{Project: root, Unit: "tokens", Limit: float64(b.Tokens), ElapsedPct: 100 * float64(now.Sub(start)) / float64(end.Sub(start))}
		if b.USD > 0 {
			row.Unit = "usd"
			row.Limit = b.USD
		}
		values := byRepo[root]
		type point struct {
			at    time.Time
			value float64
		}
		points := []point{}
		for _, u := range values {
			value := float64(u.Input + u.Output + u.CacheWrite)
			if row.Unit == "usd" {
				if !Costed(u.Agent) {
					continue // a token-only call is not a sample of spending
				}
				cost, priced := pricing.Default().Cost(u)
				if u.Agent != "claude" || !priced {
					row.UnpricedCalls++
					value = 0
				} else {
					value = cost
				}
			}
			row.Used += value
			points = append(points, point{u.At, row.Used})
		}
		row.UsedPct = 100 * row.Used / row.Limit
		if len(points) > 0 {
			snaps := []agent.Quota{}
			index := 0
			sample := func(at time.Time) {
				for index+1 < len(points) && !points[index+1].at.After(at) {
					index++
				}
				snaps = append(snaps, agent.Quota{Window: "7d", ObservedAt: at, ResetsAt: end, UsedPct: 100 * points[index].value / row.Limit})
			}
			for at := points[0].at; at.Before(now); at = at.Add(time.Hour) {
				sample(at)
			}
			sample(now)
			row.Forecast = quota.Forecast(snaps, now)
		}
		row.Reached = row.Used >= row.Limit
		row.Warning = row.Reached || (row.Forecast.Enough && row.Forecast.BeforeReset)
		r.Repositories = append(r.Repositories, row)
	}
	sort.Slice(r.Repositories, func(i, j int) bool { return r.Repositories[i].Project < r.Repositories[j].Project })
	return r, nil
}
