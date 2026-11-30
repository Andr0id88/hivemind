package services

import (
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/contextwindow"
	"time"
)

func (s *InboxService) contextReadings(items []attention.Item, now time.Time) {
	if s.hub == nil || s.hub.Store == nil {
		return
	}
	for i := range items {
		item := &items[i]
		observation := contextwindow.Read(item.Agent, s.hub.Store.SessionFile(item.Agent, item.Session), item.Session, item.StartedAt, now)
		if item.Agent == "claude" {
			statusline := contextwindow.Statusline(s.hub.Paths.Tap, item.Session, item.StartedAt, now)
			observation = contextwindow.Combine(observation, statusline, item.StartedAt, now)
			if statusline.Error != "" {
				observation.Error = statusline.Error
			}
		}
		item.Context = &observation
	}
}
