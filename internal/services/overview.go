// Package services holds the Wails services the frontend calls. The frontend
// calls them by name (Call.ByName("github.com/Andr0id88/github.com/Andr0id88/hivemind/internal/services.OverviewService.Get")),
// so a rename here is a rename there.
package services

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/overview"
)

const (
	// debounce gathers a burst of writes -- an agent streaming a reply --
	// into one scan.
	debounce = 500 * time.Millisecond
	// fallback rescans on a timer too, in case a watch was missed or could
	// not be added.
	fallback = 30 * time.Second
)

// OverviewService keeps the cache current while the app runs and serves the
// Overview to the frontend.
type OverviewService struct {
	hub *overview.Hub

	mu      sync.Mutex
	probes  map[string]agent.Probe
	report  *ingest.Report
	scanned time.Time

	kick   chan struct{}
	cancel context.CancelFunc
	// emit tells the window a scan found something new.
	emit func()
	// notice is something the status bar should say, or "".
	notice func() string
}

// ChangedEvent tells the window to fetch the Overview again: a scan read
// something new. The window used to poll every few seconds instead.
const ChangedEvent = "overview:changed"

func init() { application.RegisterEvent[struct{}](ChangedEvent) }

func NewOverviewService(hub *overview.Hub) *OverviewService {
	return &OverviewService{hub: hub, kick: make(chan struct{}, 1), emit: func() {
		if app := application.Get(); app != nil {
			app.Event.Emit(ChangedEvent, struct{}{})
		}
	}}
}

// ServiceStartup probes the binaries, runs the first scan and starts watching.
func (s *OverviewService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	ctx, s.cancel = context.WithCancel(context.Background())
	go func() {
		probes := s.hub.Probe(ctx)
		s.mu.Lock()
		s.probes = probes
		s.mu.Unlock()
		// The cards say "checking…" until this lands.
		if s.emit != nil {
			s.emit()
		}
	}()
	go s.loop(ctx)
	s.poke()
	return nil
}

func (s *OverviewService) ServiceShutdown() error {
	if s.cancel != nil {
		s.cancel()
	}
	return s.hub.Close()
}

func (s *OverviewService) poke() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

func (s *OverviewService) scan(ctx context.Context) {
	// A long scan (the first, or after the cache was rebuilt) refreshes the
	// window as it goes, so the status bar can count it up.
	stop := make(chan struct{})
	defer close(stop)
	if s.emit != nil {
		go func() {
			t := time.NewTicker(500 * time.Millisecond)
			defer t.Stop()
			for {
				select {
				case <-stop:
					return
				case <-t.C:
					if scanning(s.hub.Scanner.Progress(), time.Now()) != nil {
						s.emit()
					}
				}
			}
		}()
	}
	started := time.Now()
	r := s.hub.Scanner.Scan(ctx)
	s.mu.Lock()
	prev := s.report
	s.report, s.scanned = &r, time.Now()
	s.mu.Unlock()
	// Changed: something was read, a file went away, or an agent's error
	// appeared or cleared -- each changes what the Overview shows.
	changed := r.Removed > 0
	for i, a := range r.Agents {
		if a.Err != "" {
			slog.Warn("scan", "agent", a.ID, "error", a.Err)
		}
		changed = changed || a.Read > 0
		if prev != nil && i < len(prev.Agents) && prev.Agents[i].Err != a.Err {
			changed = true
		}
	}
	// A scan the status bar was counting is over: say so, changed or not,
	// or "reading files" would stay up until the next poll.
	shown := time.Since(started) >= showScanAfter
	if (changed || shown) && s.emit != nil {
		s.emit()
	}
}

func (s *OverviewService) loop(ctx context.Context) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		slog.Warn("no file watching; rescanning on a timer only", "error", err)
	} else {
		defer w.Close()
		for _, root := range s.roots() {
			addTree(w, root)
		}
		// hive tap enable/disable edits these, outside every watched tree.
		w.Add(filepath.Dir(s.hub.Paths.Settings))
		if err := w.Add(opencodeWatch()); err != nil {
			slog.Debug("watch", "dir", opencodeWatch(), "error", err)
		}
	}
	ocDir := opencodeWatch()
	var events chan fsnotify.Event
	if w != nil {
		events = w.Events
	}
	tick := time.NewTicker(fallback)
	defer tick.Stop()
	var timer *time.Timer
	var fire <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
			s.scan(ctx)
		case <-tick.C:
			s.scan(ctx)
		case ev, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if ignoredEvent(ev.Name, ocDir) {
				continue
			}
			if ev.Name == s.hub.Paths.Settings || ev.Name == s.hub.Paths.TapState {
				if s.emit != nil {
					s.emit() // the tap's state is read at Get time; nothing to scan
				}
				if ev.Name == s.hub.Paths.Settings {
					continue
				}
			}
			if ev.Has(fsnotify.Create) {
				if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
					addTree(w, ev.Name) // Codex makes a folder a day
				}
			}
			if timer == nil {
				timer = time.NewTimer(debounce)
			} else {
				timer.Reset(debounce)
			}
			fire = timer.C
		case <-fire:
			fire = nil
			s.scan(ctx)
		}
	}
}

// roots are the directories the agents write to, plus Hivemind's own for
// the tap file. Missing ones are skipped; the timer still covers them.
func (s *OverviewService) roots() []string {
	h, _ := os.UserHomeDir()
	env := func(k, def string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return def
	}
	return []string{
		filepath.Join(env("CLAUDE_CONFIG_DIR", filepath.Join(h, ".claude")), "projects"),
		filepath.Join(env("CODEX_HOME", filepath.Join(h, ".codex")), "sessions"),
		filepath.Join(env("COPILOT_HOME", filepath.Join(h, ".copilot")), "session-state"),
		// Only conversations/: the rest of agy's folder (brain, cache,
		// presence) changes often and holds nothing that is read.
		filepath.Join(agent.ConfigHomes().Antigravity, "conversations"),
		s.hub.Paths.Data,
	}
}

// opencodeWatch is opencode's data folder, watched on its own rather than
// as a tree: its sessions are all in opencode.db, and the rest of the
// folder (logs, snapshots, caches) changes often and holds nothing read.
func opencodeWatch() string { return agent.ConfigHomes().OpencodeData }

// ignoredEvent is a change in opencode's data folder to anything but its
// database and the database's write-ahead log, the files its sessions
// are read from.
func ignoredEvent(name, opencodeDir string) bool {
	if filepath.Dir(name) != opencodeDir {
		return false
	}
	db := opencode.Path(opencodeDir)
	return name != db && name != db+"-wal"
}

func addTree(w *fsnotify.Watcher, root string) {
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			if err := w.Add(p); err != nil {
				slog.Debug("watch", "dir", p, "error", err)
			}
		}
		return nil
	})
}

// Status is the Overview plus what the status bar needs.
type Status struct {
	overview.Overview
	LastScan *time.Time       `json:"lastScan,omitempty"`
	Scanning *ingest.Progress `json:"scanning,omitempty"` // a scan that is taking a while
	Notice   string           `json:"notice,omitempty"`   // e.g. notifications on but not deliverable
}

// showScanAfter is how long a scan runs before the status bar shows it: a
// warm scan is over in a fraction of a second, and would only flicker.
const showScanAfter = time.Second

// scanning is a running scan's progress once it has taken a while, or nil.
func scanning(p ingest.Progress, now time.Time) *ingest.Progress {
	if !p.Running || now.Sub(p.Started) < showScanAfter {
		return nil
	}
	return &p
}

// Get returns the Overview as of now.
func (s *OverviewService) Get() (Status, error) {
	return s.GetProject("")
}

func (s *OverviewService) GetProject(project string) (Status, error) {
	s.mu.Lock()
	probes, report, scanned := s.probes, s.report, s.scanned
	s.mu.Unlock()
	ov, err := s.hub.BuildProject(context.Background(), time.Now(), probes, report, project)
	st := Status{Overview: ov, Scanning: scanning(s.hub.Scanner.Progress(), time.Now())}
	if s.notice != nil {
		st.Notice = s.notice()
	}
	if !scanned.IsZero() {
		st.LastScan = &scanned
	}
	return st, err
}
