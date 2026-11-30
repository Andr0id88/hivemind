package knowledge

import "github.com/Andr0id88/hivemind/internal/onesource"

func (l *Library) History(scope, path string) (onesource.History, error) {
	if _, err := l.entry(scope, path); err != nil {
		return onesource.History{}, err
	}
	return l.Engine.History(path)
}
func (l *Library) HistoryVersion(scope, path, id string) (onesource.Document, error) {
	if _, err := l.entry(scope, path); err != nil {
		return onesource.Document{}, err
	}
	return l.Engine.HistoryVersion(path, id)
}
