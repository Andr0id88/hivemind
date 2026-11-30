package services

import (
	"time"

	"github.com/Andr0id88/hivemind/internal/analytics"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/waste"
)

// AnalyticsService is the Analytics view.
type AnalyticsService struct{ hub *overview.Hub }

func NewAnalyticsService(hub *overview.Hub) *AnalyticsService { return &AnalyticsService{hub: hub} }

// Report is the last days of usage (7 or 30 from the view; 1-90 accepted).
func (s *AnalyticsService) Report(days int) (analytics.Report, error) {
	return s.ReportProject(days, "")
}
func (s *AnalyticsService) ReportProject(days int, project string) (analytics.Report, error) {
	if days < 1 || days > 90 {
		days = 7
	}
	return analytics.BuildProject(s.hub.Store, days, time.Now(), project)
}

// Markdown is the same report as `hive report` writes it, for copying.
func (s *AnalyticsService) Markdown(days int) (string, error) { return s.MarkdownProject(days, "") }
func (s *AnalyticsService) MarkdownProject(days int, project string) (string, error) {
	r, err := s.ReportProject(days, project)
	if err != nil {
		return "", err
	}
	return analytics.Markdown(r), nil
}

// WasteView is a wasteful session, with its title.
type WasteView struct {
	waste.Session
	Title string `json:"title"`
}

// Waste is the sessions of the last days with waste in them, the worst
// first: from the usage and commands in the store, no agent runs.
func (s *AnalyticsService) Waste(days int) ([]WasteView, error) { return s.WasteProject(days, "") }
func (s *AnalyticsService) WasteProject(days int, project string) ([]WasteView, error) {
	if days < 1 || days > 90 {
		days = 7
	}
	since := time.Now().AddDate(0, 0, -days)
	us, err := s.hub.Store.UsageSince(since)
	if err != nil {
		return nil, err
	}
	cmds, err := s.hub.Store.Commands(store.CommandQuery{Since: since, Limit: 200_000})
	if err != nil {
		return nil, err
	}
	titles, _ := s.hub.Store.Titles()
	out := []WasteView{}
	for _, w := range waste.Find(us, cmds, pricing.Default()) {
		if !projectMatch(w.Project, project) {
			continue
		}
		out = append(out, WasteView{Session: w, Title: titles[w.Agent+"/"+w.Session]})
		if len(out) == 30 {
			break
		}
	}
	return out, nil
}
