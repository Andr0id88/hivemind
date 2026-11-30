package services

import (
	"errors"
	"fmt"
	"github.com/Andr0id88/hivemind/internal/analytics"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"time"
)

func (s *AnalyticsService) Budgets(project string) (analytics.BudgetReport, error) {
	c := userconfig.Load(userconfig.DefaultPath())
	if c.Error != "" {
		return analytics.BudgetReport{}, errors.New(c.Error)
	}
	if len(c.Budgets) == 0 {
		return analytics.BuildBudgets(s.hub.Store, nil, c.Budgets, time.Now(), project)
	}
	ts, err := tasks.Open(s.hub.Paths.Data).List()
	if err != nil {
		return analytics.BudgetReport{}, fmt.Errorf("read task records: %w", err)
	}
	return analytics.BuildBudgets(s.hub.Store, ts, c.Budgets, time.Now(), project)
}
