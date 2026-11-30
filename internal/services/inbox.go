package services

import (
	"context"
	"os/exec"
	"reflect"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/attention"
	"github.com/Andr0id88/hivemind/internal/notify"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

// InboxEvent tells the window the inbox changed.
const InboxEvent = "inbox:changed"

func init() { application.RegisterEvent[struct{}](InboxEvent) }

// InboxService is which running agents need the user: asking permission,
// or done with their turn. A desktop notification, when turned on, says
// when one starts to.
type InboxService struct {
	hub      *overview.Hub
	sessions *SessionsService
	prefs    *prefs.Prefs
	notifier *notify.Notifier
	kinds    func() notify.Kinds // which notifications are on, read each look
	emit     func()
	collect  func(now time.Time) []attention.Item

	refreshing sync.Mutex // one refresh at a time: an older look never lands after a newer one
	mu         sync.Mutex
	looked     bool // the first look is done: what waits from then on is new
	items      []attention.Item
}

func NewInboxService(hub *overview.Hub, sessions *SessionsService, p *prefs.Prefs) *InboxService {
	s := &InboxService{hub: hub, sessions: sessions, prefs: p, notifier: notify.New(notify.Gate(notifySend, func() bool { return notifyAllowed(p, windowFocused.Load(), time.Now()) })),
		kinds: func() notify.Kinds { return notifyKinds(p) },
		emit: func() {
			if app := application.Get(); app != nil {
				app.Event.Emit(InboxEvent, struct{}{})
			}
		}}
	s.collect = func(now time.Time) []attention.Item {
		return attention.Collect(s.hub.Store, s.sessions.lives(), now, true, s.hub.Paths.Data)
	}
	return s
}

// notifyKinds is what the notify settings (Settings view or config.toml's
// [notify]) turn on; the inbox's old switch is notify.waiting's fallback.
func notifyKinds(p *prefs.Prefs) notify.Kinds {
	v := settings.New(p, userconfig.DefaultPath()).State().Values
	on := func(k string) bool { b, _ := v[k].Value.(bool); return b }
	pct, _ := v["notify.quota_min_pct"].Value.(int)
	return notify.Kinds{Waiting: on("notify.waiting"), TaskDone: on("notify.task_done"),
		Quota: on("notify.quota"), QuotaMinPct: float64(pct)}
}

// notifyAllowed is whether a notification may be shown now: not in the
// quiet hours, and not while the window has focus if notify.when_focused
// is off.
func notifyAllowed(p *prefs.Prefs, focused bool, now time.Time) bool {
	v := settings.New(p, userconfig.DefaultPath()).State().Values
	str := func(k string) string { s, _ := v[k].Value.(string); return s }
	if notify.Quiet(str("notify.quiet_start"), str("notify.quiet_end"), now) {
		return false
	}
	if when, _ := v["notify.when_focused"].Value.(bool); !when && focused {
		return false
	}
	return true
}

func notifySend(title, body string) {
	if _, err := exec.LookPath("notify-send"); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	exec.CommandContext(ctx, "notify-send", "--app-name=Hivemind", title, body).Run()
}

func (s *InboxService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			s.refresh(time.Now())
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

// refresh reads every running session again, tells the window when what
// needs the user changed, and notifies about each one that newly does.
func (s *InboxService) refresh(now time.Time) {
	s.refreshing.Lock()
	defer s.refreshing.Unlock()
	items := append([]attention.Item{}, s.collect(now)...)
	s.contextReadings(items, now)
	s.mu.Lock()
	changed := len(items) != len(s.items)
	for i, it := range items {
		if !changed && (s.items[i].Agent != it.Agent || s.items[i].Session != it.Session || s.items[i].State != it.State || s.items[i].Activity != it.Activity || !reflect.DeepEqual(s.items[i].Context, it.Context)) {
			changed = true
		}
	}
	s.looked, s.items = true, items
	s.mu.Unlock()
	if changed {
		s.emit()
	}
	// Once a wait has lasted notify.Grace, and never for what already
	// waited when the app started.
	s.notifier.Waiting(s.kinds(), items, now)
}

// Get is every running session with its status, those needing the user first.
func (s *InboxService) Get() []attention.Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.looked {
		s.mu.Unlock()
		s.refresh(time.Now())
		s.mu.Lock()
	}
	return append([]attention.Item{}, s.items...)
}
