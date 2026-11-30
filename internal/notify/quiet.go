package notify

import "time"

// Quiet is whether now is inside the quiet hours start–end ("HH:MM", local
// time). A range may cross midnight (22:00–07:00); either end empty, or
// both the same, is never quiet.
func Quiet(start, end string, now time.Time) bool {
	s, err1 := time.Parse("15:04", start)
	e, err2 := time.Parse("15:04", end)
	if err1 != nil || err2 != nil {
		return false
	}
	at := now.Hour()*60 + now.Minute()
	from, to := s.Hour()*60+s.Minute(), e.Hour()*60+e.Minute()
	switch {
	case from == to:
		return false
	case from < to:
		return at >= from && at < to
	default:
		return at >= from || at < to
	}
}

// Gate sends through send only while allow says so. What it drops was
// still told: the Notifier marks a notification before sending it, so a
// warning held back in quiet hours does not arrive in a burst after.
func Gate(send func(title, body string), allow func() bool) func(title, body string) {
	return func(title, body string) {
		if allow() {
			send(title, body)
		}
	}
}
