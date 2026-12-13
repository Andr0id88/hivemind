// Package overview assembles what the Overview screen and `hive status` show,
// from the store and the adapters' probes. Both render the same Overview, so
// the CLI and the app can never disagree about a number.
package overview

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/agent/antigravity"
	"github.com/Andr0id88/hivemind/internal/agent/claude"
	"github.com/Andr0id88/hivemind/internal/agent/codex"
	"github.com/Andr0id88/hivemind/internal/agent/copilot"
	"github.com/Andr0id88/hivemind/internal/agent/opencode"
	"github.com/Andr0id88/hivemind/internal/ingest"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/tap"
)

// Paths are where Hivemind keeps its own files.
type Paths struct {
	Data     string // $XDG_DATA_HOME/hivemind
	Cache    string // cache.db, disposable
	Tap      string // claude-quota.jsonl, the only record of Claude's quota
	TapState string
	Settings string // Claude Code's settings.json, which the tap edits
}

func DefaultPaths() Paths {
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		h, _ := os.UserHomeDir()
		data = filepath.Join(h, ".local", "share")
	}
	data = filepath.Join(data, "hivemind")
	claudeHome := os.Getenv("CLAUDE_CONFIG_DIR")
	if claudeHome == "" {
		h, _ := os.UserHomeDir()
		claudeHome = filepath.Join(h, ".claude")
	}
	return Paths{
		Data:     data,
		Cache:    filepath.Join(data, "cache.db"),
		Tap:      filepath.Join(data, "claude-quota.jsonl"),
		TapState: filepath.Join(data, "tap-state.json"),
		Settings: filepath.Join(claudeHome, "settings.json"),
	}
}

// Hub is the store, the scanner and the adapters, wired once.
type Hub struct {
	Paths   Paths
	Store   *store.Store
	Scanner *ingest.Scanner
}

// Adapters are the agents whose sessions are read, in registry order; tap
// is the Claude statusline tap's file.
func Adapters(tap string) []agent.Adapter {
	return adapters(Paths{Tap: tap})
}

func adapters(p Paths) []agent.Adapter {
	oc := opencode.New()
	if p.Data != "" {
		oc.Runs = filepath.Join(p.Data, "runs")
	}
	return []agent.Adapter{claude.New(p.Tap), codex.New(), copilot.New(), antigravity.New(), oc}
}

// QuotaFrom is where an agent's limits are read from, as the overview says
// it: QuotaNotAvailable for an agent that keeps none (agent.Unsupported
// says why), "" for an agent not known here.
func QuotaFrom(id string) string {
	switch id {
	case "claude":
		return "statusline tap"
	case "codex", "copilot":
		return "session files"
	case "gemini", "opencode":
		return QuotaNotAvailable
	}
	return ""
}

// QuotaNotAvailable is QuotaFrom for an agent that reports no limits.
const QuotaNotAvailable = "not available"

// Open opens the cache and the agents' adapters.
func Open(p Paths) (*Hub, error) {
	st, err := store.Open(p.Cache)
	if err != nil {
		return nil, err
	}
	sc := ingest.New(st, adapters(p)...)
	return &Hub{Paths: p, Store: st, Scanner: sc}, nil
}

// OpenReadOnly is a Hub on the cache as it is, for a reader that must
// never change it: no cache is made, none migrated, and one from another
// version is an error (store.ErrOtherSchema). Its scanner must not be run.
func OpenReadOnly(p Paths) (*Hub, error) {
	st, err := store.OpenReadOnly(p.Cache)
	if err != nil {
		return nil, err
	}
	return &Hub{Paths: p, Store: st, Scanner: ingest.New(st, adapters(p)...)}, nil
}

func (h *Hub) Close() error { return h.Store.Close() }

// Rebuild deletes the cache and opens a fresh one.
func (h *Hub) Rebuild() error {
	h.Store.Close()
	for _, s := range []string{"", "-wal", "-shm"} {
		os.Remove(h.Paths.Cache + s)
	}
	nh, err := Open(h.Paths)
	if err != nil {
		return err
	}
	*h = *nh
	return nil
}

type Forecast struct {
	Enough      bool       `json:"enough"`
	PerHour     float64    `json:"perHour"`
	Exhausts    *time.Time `json:"exhausts,omitempty"`
	BeforeReset bool       `json:"beforeReset"`
}

type Window struct {
	Name       string      `json:"name"`  // the key: "7d", "codex_bengalfox · 5h"
	Label      string      `json:"label"` // what to show: "7d", "GPT-5.3-Codex-Spark · 5h"
	State      quota.State `json:"state"`
	UsedPct    float64     `json:"usedPct"`
	ObservedAt time.Time   `json:"observedAt"`
	ResetsAt   *time.Time  `json:"resetsAt,omitempty"`
	Pace       float64     `json:"pace"` // -1 when unknown
	Unlimited  bool        `json:"unlimited"`
	Used       int64       `json:"used"`
	Limit      int64       `json:"limit"`
	Forecast   Forecast    `json:"forecast"`
}

type Today struct {
	Tokens       int64   `json:"tokens"` // input + output + cache writes
	CacheReadPct float64 `json:"cacheReadPct"`
	Sessions     int     `json:"sessions"`
	Turns        int     `json:"turns"` // prompts typed
}

type Agent struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Found bool   `json:"found"`
	// Probed says whether Found is known yet: the probe runs each binary's
	// --version once at start, and until it answers "not found" would be a
	// guess.
	Probed    bool   `json:"probed"`
	Binary    string `json:"binary"`
	Version   string `json:"version"`
	Plan      string `json:"plan"`
	QuotaFrom string `json:"quotaFrom"`
	// QuotaReason is why an agent shows no limits at all, "" for an agent
	// whose limits are read.
	QuotaReason   string   `json:"quotaReason,omitempty"`
	Windows       []Window `json:"windows"`
	Today         Today    `json:"today"`
	Skipped       int      `json:"skipped"`
	FormatWarning string   `json:"formatWarning,omitempty"`
	Err           string   `json:"error,omitempty"`
}

type Session struct {
	Agent   string    `json:"agent"`
	ID      string    `json:"id"`
	Project string    `json:"project"`
	Model   string    `json:"model"`
	Last    time.Time `json:"last"`
	Calls   int       `json:"calls"`
	Tokens  int64     `json:"tokens"`
}

type Overview struct {
	GeneratedAt time.Time   `json:"generatedAt"`
	Agents      []Agent     `json:"agents"`
	Daily       []store.Day `json:"daily"` // oldest first, every day present
	Recent      []Session   `json:"recent"`
	TapEnabled  bool        `json:"tapEnabled"`
}

// StaleFamily is how long a reset per-model limit stays on the Overview.
const StaleFamily = 14 * 24 * time.Hour

// Days is how many days the daily chart covers.
const Days = 14

// Build reads the store as it is now; call Scanner.Scan first for fresh data.
// probes and report may be nil, which leaves the binary details empty.
func (h *Hub) Build(ctx context.Context, now time.Time, probes map[string]agent.Probe, report *ingest.Report) (Overview, error) {
	return h.BuildProject(ctx, now, probes, report, "")
}

// BuildProject scopes recorded usage while retaining account-wide quotas and
// installation/scan status. A directory includes its descendants.
func (h *Hub) BuildProject(ctx context.Context, now time.Time, probes map[string]agent.Probe, report *ingest.Report, project string) (Overview, error) {
	loc := time.Local
	ov := Overview{GeneratedAt: now.UTC()}
	if st, err := tap.Status(h.Paths.Settings, h.Paths.TapState); err == nil {
		ov.TapEnabled = st.Enabled
	}
	diagnostics, err := h.Store.FormatStats()
	if err != nil {
		return ov, err
	}
	midnight := startOfDay(now, loc)
	for _, a := range h.Scanner.Adapters() {
		ag := Agent{ID: a.ID(), Name: a.Name(), QuotaFrom: QuotaFrom(a.ID()), QuotaReason: agent.Why(a.ID(), agent.CapQuota),
			FormatWarning: diagnostics[a.ID()].Warning()}
		if p, ok := probes[a.ID()]; ok {
			ag.Found, ag.Binary, ag.Version, ag.Probed = p.Found, p.Binary, p.Version, true
		}
		if report != nil {
			for _, r := range report.Agents {
				if r.ID == a.ID() {
					ag.Skipped, ag.Err = r.Skipped, r.Err
				}
			}
		}
		latest, err := h.Store.Latest(a.ID())
		if err != nil {
			return ov, err
		}
		for _, q := range latest {
			// A per-model limit not used for a while, and reset since, is
			// clutter: the main limit always shows.
			if agent.Family(q.Window) != "" && quota.StateOf(&q, now) == quota.Reset && now.Sub(q.ObservedAt) > StaleFamily {
				continue
			}
			if q.Plan != "" {
				ag.Plan = q.Plan
			}
			w, err := h.window(a.ID(), q, now)
			if err != nil {
				return ov, err
			}
			ag.Windows = append(ag.Windows, w)
		}
		tot, err := h.Store.SinceInProject(a.ID(), midnight, project)
		if err != nil {
			return ov, err
		}
		turns, err := h.Store.TurnsSinceInProject(a.ID(), midnight, project)
		if err != nil {
			return ov, err
		}
		ag.Today = Today{Tokens: tot.Input + tot.Output + tot.CacheWrite, Sessions: tot.Sessions, Turns: turns}
		if in := tot.Input + tot.CacheRead + tot.CacheWrite; in > 0 {
			ag.Today.CacheReadPct = 100 * float64(tot.CacheRead) / float64(in)
		}
		ov.Agents = append(ov.Agents, ag)
	}

	first := midnight.AddDate(0, 0, -(Days - 1))
	days, err := h.Store.DailyInProject(first, loc, project)
	if err != nil {
		return ov, err
	}
	ov.Daily = fillDays(days, first, Days, loc)

	recent, err := h.Store.RecentInProject(8, project)
	if err != nil {
		return ov, err
	}
	for _, s := range recent {
		ov.Recent = append(ov.Recent, Session(s))
	}
	return ov, nil
}

func (h *Hub) window(agentID string, q agent.Quota, now time.Time) (Window, error) {
	label := q.Label
	if label == "" {
		label = q.Window
	}
	w := Window{
		Name: q.Window, Label: label, State: quota.StateOf(&q, now), UsedPct: q.UsedPct, ObservedAt: q.ObservedAt,
		Pace: quota.Pace(q.Window, q.ResetsAt, now), Unlimited: q.Unlimited, Used: q.Used, Limit: q.Limit,
	}
	if !q.ResetsAt.IsZero() {
		r := q.ResetsAt
		w.ResetsAt = &r
	}
	if w.State == quota.Reset || q.Unlimited {
		return w, nil
	}
	since := q.ObservedAt.Add(-quota.Length(q.Window))
	if quota.Length(q.Window) == 0 {
		since = q.ObservedAt.Add(-24 * time.Hour)
	}
	snaps, err := h.Store.Snapshots(agentID, q.Window, since)
	if err != nil {
		return w, err
	}
	f := quota.Forecast(snaps, now)
	w.Forecast = Forecast{Enough: f.Enough, PerHour: f.PerHour, BeforeReset: f.BeforeReset}
	if f.Enough {
		e := f.Exhausts
		w.Forecast.Exhausts = &e
	}
	return w, nil
}

func startOfDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// fillDays returns n consecutive days from first, with the store's totals
// where there were any and zeros elsewhere, so a chart has a bar per day.
func fillDays(days []store.Day, first time.Time, n int, loc *time.Location) []store.Day {
	have := map[string]store.Day{}
	for _, d := range days {
		have[d.Date] = d
	}
	out := make([]store.Day, 0, n)
	for i := range n {
		date := first.AddDate(0, 0, i).In(loc).Format(time.DateOnly)
		d, ok := have[date]
		if !ok {
			d = store.Day{Date: date, Tokens: map[string]int64{}}
		}
		out = append(out, d)
	}
	return out
}

// Probe asks every adapter what it found. It runs the binaries' --version
// (except Copilot's, see package copilot), so callers cache it.
func (h *Hub) Probe(ctx context.Context) map[string]agent.Probe {
	out := map[string]agent.Probe{}
	for _, a := range h.Scanner.Adapters() {
		out[a.ID()] = a.Probe(ctx)
	}
	return out
}
