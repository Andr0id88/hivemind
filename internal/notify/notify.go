// Package notify decides which desktop notifications to send: an agent
// waiting for me, a headless run that ended (Hive, a review, a council, a
// pipeline step), an agent on pace to run out of quota
// before its window resets. Each is sent once; nothing says what a prompt
// said, since notifications show on a shared screen.
package notify

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/quota"
)

// Kinds are the notifications turned on.
type Kinds struct {
	Waiting  bool // an agent asks for permission, or its turn is over
	TaskDone bool // a run (a board task, a review, a council) ended
	Quota    bool // on pace to run out before the window resets
	// QuotaMinPct keeps a quota warning back until the window is at least
	// this full: an early forecast is noisy.
	QuotaMinPct float64
}

func (k Kinds) Any() bool { return k.Waiting || k.TaskDone || k.Quota }

// Grace is how long an agent waits before I am told: a prompt answered at
// once is no news.
const Grace = 5 * time.Second

// Notifier remembers what it has said.
type Notifier struct {
	send func(title, body string)

	mu       sync.Mutex
	start    time.Time            // waiting: the first look; a wait begun before it is old
	since    map[string]time.Time // waiting: when each wait was first seen
	told     map[string]time.Time // waiting: waits notified (or old), and when last seen
	runsSeen bool
	ended    map[string]bool // runs already over
	quota    map[string]bool // window and reset already warned about
}

// New sends with send(title, body). The body is markup to dunst and GNOME,
// so text in it is escaped.
func New(send func(title, body string)) *Notifier {
	return &Notifier{send: send, since: map[string]time.Time{}, told: map[string]time.Time{},
		ended: map[string]bool{}, quota: map[string]bool{}}
}

// forget is how long a wait that no look shows any more is remembered: a
// session can drop out of one look (its file unreadable for a moment) and
// be the same wait when it comes back.
const forget = 10 * time.Minute

// escape keeps the body text for dunst's and GNOME's markup: & < > only, as
// both read &#39; literally.
var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// Waiting is told every look at the running sessions. A wait is a
// session in a state since a moment: it is notified once it has lasted
// Grace, and once only, even if it drops out of a look and comes back. A
// wait that began before the first look (the app was not running) is not
// news, whenever a scan first shows it.
func (n *Notifier) Waiting(on Kinds, items []attention.Item, now time.Time) {
	n.mu.Lock()
	if n.start.IsZero() {
		n.start = now
	}
	since := map[string]time.Time{}
	var due []attention.Item
	for _, it := range items {
		if !it.NeedsYou() {
			continue
		}
		k := it.Agent + "/" + it.Session + "/" + string(it.State) + "@" + it.Since.UTC().Format(time.RFC3339)
		if _, ok := n.told[k]; ok {
			n.told[k] = now
			continue
		}
		if !it.Since.IsZero() && it.Since.Before(n.start) || now.Equal(n.start) {
			n.told[k] = now // already waiting when Hivemind looked first
			continue
		}
		s, seen := n.since[k]
		if !seen {
			s = now
		}
		since[k] = s
		if now.Sub(s) >= Grace {
			n.told[k] = now
			due = append(due, it)
		}
	}
	n.since = since
	for k, last := range n.told {
		if now.Sub(last) > forget {
			delete(n.told, k)
		}
	}
	n.mu.Unlock()
	if !on.Waiting {
		return
	}
	for _, it := range due {
		// The repository, not the session's title: a title is often a
		// summary of the prompt.
		n.send(agent.DisplayName(it.Agent)+" needs you", escape(it.Why+"\n"+filepath.Base(it.Project)))
	}
}

// Runs is told the runs as they are. Each one that ends is notified once,
// with its kind and repository, never its prompt.
func (n *Notifier) Runs(on Kinds, runs []hive.Run) {
	n.mu.Lock()
	first := !n.runsSeen
	n.runsSeen = true
	var due []hive.Run
	for _, r := range runs {
		if r.Status == hive.Running || n.ended[r.ID] {
			continue
		}
		n.ended[r.ID] = true
		if !first && r.Status != hive.Cancelled { // a cancel is my own doing
			due = append(due, r)
		}
	}
	n.mu.Unlock()
	if !on.TaskDone {
		return
	}
	for _, r := range due {
		n.send(fmt.Sprintf("%s %s", agent.DisplayName(r.Agent), r.Status), escape(kind(r.Why)+" · "+filepath.Base(r.Dir)))
	}
}

// kind is what started a run, in a few words: its note is for the run's
// page (a routing explanation is a sentence), not for a notification.
func kind(why string) string {
	switch {
	case strings.HasPrefix(why, "review of "):
		return "a review"
	case why == "council synthesis":
		return "the council's synthesis"
	case why == "council":
		return "a council answer"
	case strings.HasPrefix(why, "pipeline "):
		return "a pipeline step"
	}
	return "a run"
}

// Quota warns once per window and reset when the forecast says the window
// runs out before it resets.
func (n *Notifier) Quota(on Kinds, ov overview.Overview, now time.Time) {
	if !on.Quota {
		return
	}
	for _, a := range ov.Agents {
		for _, w := range a.Windows {
			f := w.Forecast
			// A live window only: an old reading's pace is no news, and one
			// already used up says nothing about "at this pace".
			if w.State != quota.Live || !f.Enough || !f.BeforeReset || f.Exhausts == nil || w.ResetsAt == nil || !f.Exhausts.After(now) {
				continue
			}
			// Below the floor it is not told yet: it may warn once full enough.
			if w.UsedPct < on.QuotaMinPct {
				continue
			}
			k := a.ID + "/" + w.Name + "@" + w.ResetsAt.UTC().Format(time.RFC3339)
			n.mu.Lock()
			told := n.quota[k]
			n.quota[k] = true
			n.mu.Unlock()
			if told {
				continue
			}
			left := f.Exhausts.Sub(now).Round(time.Minute)
			n.send(a.Name+" is running out", escape(fmt.Sprintf("%s at %.0f%%: at this pace it is used up in %s, before it resets at %s",
				w.Label, w.UsedPct, left, w.ResetsAt.Local().Format("15:04"))))
		}
	}
}
