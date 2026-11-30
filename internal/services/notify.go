package services

import (
	"context"
	"os/exec"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/notify"
	"github.com/Andr0id88/hivemind/internal/overview"
)

// NotifyService watches what ends and what runs out: a headless run (Hive,
// a review, a council, a pipeline step) that ended, and an agent on pace to use up its quota
// before the window resets. Waiting agents are the inbox's to watch.
type NotifyService struct {
	notifier *notify.Notifier
	kinds    func() notify.Kinds
	runs     func() []hive.Run
	overview func() (overview.Overview, error)
	lookPath func(string) (string, error)
}

func NewNotifyService(hub *overview.Hub, runner *hive.Runner, inbox *InboxService) *NotifyService {
	return &NotifyService{
		notifier: inbox.notifier,
		kinds:    inbox.kinds,
		runs:     func() []hive.Run { return runner.List(500) },
		overview: func() (overview.Overview, error) { return hub.Build(context.Background(), time.Now(), nil, nil) },
		lookPath: exec.LookPath,
	}
}

func (s *NotifyService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for i := 0; ; i++ {
			s.step(time.Now(), i%12 == 0) // the forecast once a minute
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

// step looks at the runs, and at the forecast when quota is due.
func (s *NotifyService) step(now time.Time, quota bool) {
	k := s.kinds()
	// Runs are looked at even while off, so turning it on later does not
	// announce every run that ended before.
	s.notifier.Runs(k, s.runs())
	if quota && k.Quota {
		if ov, err := s.overview(); err == nil {
			s.notifier.Quota(k, ov, now)
		}
	}
}

// Problem is why notifications that are on cannot be shown, or "".
func (s *NotifyService) Problem() string {
	if !s.kinds().Any() {
		return ""
	}
	if _, err := s.lookPath("notify-send"); err != nil {
		return "notifications are on, but notify-send is not installed"
	}
	return ""
}
