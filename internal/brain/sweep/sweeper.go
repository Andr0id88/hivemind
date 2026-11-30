package sweep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/store"
)

// Settings is what the sweep reads from the app's settings.
type Settings struct {
	On        bool
	Idle      time.Duration
	PerHour   int
	Retention time.Duration // cleanupPeriodDays, for the warning
	// CatchAll are the vault folders sessions land in whatever they are
	// about ("" the root): a session there may choose a project folder.
	CatchAll []string
}

// Sessions is the part of the store the sweep needs.
type Sessions interface {
	Sessions(agentID string, limit int) ([]store.SessionInfo, error)
	SessionFile(agentID, session string) string
}

// Sweeper reads finished sessions one at a time and writes what they
// taught to the vault.
type Sweeper struct {
	State  *File
	Store  Sessions
	Runner Runner
	Vault  func() (*brain.Vault, error)
	// Folder is the vault folder of a session's directory ("" the root);
	// ok false when it has none, and the session is read as a catch-all.
	Folder func(v *brain.Vault, project string) (folder string, ok bool)
	// Maps are Claude Code's memory folders in the vault: the project
	// folders a catch-all session is offered. Nil offers none.
	Maps     func(v *brain.Vault) []brain.Mapping
	Settings func() Settings
	Now      func() time.Time
	// Lock is held while candidates are written and committed: the lock a
	// manual accept or undo holds. Nil is no lock.
	Lock sync.Locker
	// Changed, when set, is called after a Tick that recorded a session or
	// changed a candidate.
	Changed func()
	// LockFile is the lock that makes this the one sweeper of its data
	// dir (see sole); "" for none.
	LockFile string

	lockMu   sync.Mutex
	lockF    *os.File // held: the open, locked LockFile
	other    bool     // the last try found another process holding it
	released bool

	errMu   sync.Mutex
	lastErr string // the last Tick's error
}

// Status is the sweep at a glance.
type Status struct {
	On      bool      `json:"on"`
	Last    time.Time `json:"last"`
	Queued  int       `json:"queued"`
	Failed  int       `json:"failed"`
	Nothing int       `json:"nothing"` // sessions where the model proposed nothing (or the pre-filter found too little)
	Done    int       `json:"done"`
	// Dropped is the proposals the checks threw out, in all sessions;
	// DroppedSessions the sessions whose proposals were all thrown out;
	// DropReasons the dropped by why (sessions from before it was kept
	// have none).
	Dropped         int            `json:"dropped"`
	DroppedSessions int            `json:"droppedSessions"`
	DropReasons     map[string]int `json:"dropReasons"`
	Running         int            `json:"running"`
	CostUSD         float64        `json:"costUsd"`
	AtRisk          int            `json:"atRisk"`       // unswept sessions within 7 days of pruning
	Applied         int            `json:"applied"`      // candidates the sweep wrote to the vault
	Waiting         int            `json:"waiting"`      // pending candidates held back: the changes in a file they touch could not be saved first
	LastError       string         `json:"lastError"`    // the last Tick's error, "" once one goes through
	OtherSweeper    bool           `json:"otherSweeper"` // another Hivemind on this machine holds the sweep's lock
}

var backoff = []time.Duration{time.Hour, 6 * time.Hour, 24 * time.Hour}

// cutoff is read once from an optional .vaultupdate-state.json in the vault,
// a {"last_sweep":"YYYY-MM-DD"} file that an external or manual sweep can
// write. Sessions before that date are treated as already swept. The file
// is ignored when absent, and then every session is a candidate.
func cutoff(vault string) time.Time {
	b, err := os.ReadFile(filepath.Join(vault, ".vaultupdate-state.json"))
	if err != nil {
		return time.Time{}
	}
	var s struct {
		LastSweep string `json:"last_sweep"`
	}
	if json.Unmarshal(b, &s) != nil {
		return time.Time{}
	}
	t, _ := time.ParseInLocation("2006-01-02", s.LastSweep, time.Local)
	return t
}

// due is the oldest finished session that needs a look, and its file.
func (s *Sweeper) due(st *State, cfg Settings, now time.Time) (store.SessionInfo, string, bool, error) {
	ss, err := s.Store.Sessions("", 5000)
	if err != nil {
		return store.SessionInfo{}, "", false, err
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].Last.Before(ss[j].Last) })
	for _, x := range ss {
		if x.Automated || now.Sub(x.Last) < cfg.Idle {
			continue
		}
		k := Key(x.Agent, x.ID)
		if !st.Cutoff.IsZero() && x.Last.Before(st.Cutoff) {
			if st.Sessions[k] == nil {
				st.Sessions[k] = &Session{Agent: x.Agent, ID: x.ID, Status: "skipped", Last: x.Last}
			}
			continue
		}
		file := s.Store.SessionFile(x.Agent, x.ID)
		if file == "" {
			continue
		}
		ext, err := extent(x.Agent, file)
		if err != nil {
			continue
		}
		cur := st.Sessions[k]
		switch {
		case cur == nil:
		case cur.Status == "skipped":
			continue
		case cur.Status == "failed":
			if cur.NextTry.IsZero() || now.Before(cur.NextTry) {
				continue
			}
		case ext <= cur.Size && cur.File == file:
			continue // swept, and it has not grown (Offset stops short of a half-written last line)
		}
		return x, file, true, nil
	}
	return store.SessionInfo{}, "", false, nil
}

// ranLastHour counts the runs that reached the model in the last hour:
// the free pre-filter does not use up the throttle.
func (s *Sweeper) ranLastHour(st *State, now time.Time) int {
	n := 0
	for _, x := range st.Sessions {
		if x.Model && now.Sub(x.SweptAt) < time.Hour {
			n++
		}
	}
	return n
}

// Tick sweeps at most one session, then writes what is pending to the
// vault; worked says whether it looked at a session. Its error is kept for
// Status until a Tick goes through; stopping with the app is no error.
func (s *Sweeper) Tick(ctx context.Context) (bool, error) {
	worked, err := s.tick(ctx)
	if ctx.Err() == nil {
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		s.errMu.Lock()
		was := s.lastErr
		s.lastErr = msg
		s.errMu.Unlock()
		if msg != was && s.Changed != nil {
			s.Changed() // Learn shows the error, or stops showing it
		}
	}
	return worked, err
}

func (s *Sweeper) tick(ctx context.Context) (bool, error) {
	cfg := s.Settings()
	if !cfg.On {
		return false, nil
	}
	was := s.otherSweeps()
	mine, err := s.sole()
	if err != nil {
		return false, err
	}
	if !mine {
		if !was && s.otherSweeps() && s.Changed != nil {
			s.Changed() // Learn says another sweeps
		}
		return false, nil
	}
	if was && s.Changed != nil {
		s.Changed() // took over: Learn stops saying another sweeps
	}
	if err := s.migrate(); err != nil {
		return false, err
	}
	v, err := s.Vault()
	if err != nil {
		return false, err
	}
	worked, err := s.sweepOne(ctx, cfg, v)
	if ctx.Err() != nil {
		return worked, err
	}
	// Also when nothing was due: a candidate held back (its snapshot
	// commit failed) is tried again.
	applied, aerr := s.apply()
	if err == nil {
		err = aerr
	}
	if (worked || applied) && s.Changed != nil {
		s.Changed()
	}
	return worked, err
}

// stateVersion is the state's current version; see migrate.
const stateVersion = 2

// migrate brings an older state up to date, once. Version 2: v0.10.0 threw
// out nearly every proposal for a topic that was not a slug, and a session
// that was "dropped" is never read again; each is forgotten, so it is due
// again and read from the start.
func (s *Sweeper) migrate() error {
	st, err := s.State.Read()
	if err != nil || st.Version >= stateVersion {
		return err
	}
	return s.State.Update(func(st *State) error {
		if st.Version < 2 {
			for k, x := range st.Sessions {
				if x.Status == "dropped" {
					delete(st.Sessions, k)
				}
			}
		}
		st.Version = stateVersion
		return nil
	})
}

// sweepOne reads the oldest due session, if any, and records what it found.
func (s *Sweeper) sweepOne(ctx context.Context, cfg Settings, v *brain.Vault) (bool, error) {
	now := s.Now()
	var err error
	var pick store.SessionInfo
	var file string
	var ok bool
	var prev Session
	err = s.State.Update(func(st *State) error {
		if !st.Started {
			st.Started, st.Cutoff = true, cutoff(v.Root)
		}
		if s.ranLastHour(st, now) >= cfg.PerHour {
			return nil
		}
		var err error
		pick, file, ok, err = s.due(st, cfg, now)
		if ok {
			if cur := st.Sessions[Key(pick.Agent, pick.ID)]; cur != nil {
				prev = *cur
			}
		}
		return err
	})
	if err != nil || !ok {
		return false, err
	}
	from := prev.Offset
	if prev.File != file {
		from = 0
	}
	size, _ := extent(pick.Agent, file) // before reading, so growth during the run is seen next time
	d, err := Build(pick.Agent, file, from, MaxDigest)
	if errors.Is(err, agent.ErrRetry) {
		return recorded(s.busy(pick, file, prev, now, err))
	}
	if err != nil {
		return recorded(s.fail(pick, file, prev, now, false, 0, err))
	}
	if !d.Worth() {
		return recorded(s.finish(pick, file, d.End, size, now, false, 0, nil, nil))
	}
	c, err := s.context(v, cfg, pick, d)
	if err != nil {
		return recorded(s.fail(pick, file, prev, now, false, 0, err))
	}
	ans, err := s.Runner.Run(ctx, Prompt(d, c))
	if err != nil && ctx.Err() != nil {
		// The app is stopping: not the session's failure. It stays due, with
		// no backoff step and no throttle count; only a cost is kept.
		if ans.CostUSD > 0 {
			s.keepCost(pick, ans.CostUSD)
		}
		return false, ctx.Err()
	}
	if err != nil {
		return recorded(s.fail(pick, file, prev, now, true, ans.CostUSD, err))
	}
	ps, err := Parse(ans.JSON)
	if err != nil {
		return recorded(s.fail(pick, file, prev, now, true, ans.CostUSD, err))
	}
	keep, why := Check(ps, d, c, v, pick.Agent, pick.ID, now)
	return recorded(s.finish(pick, file, d.End, size, now, true, ans.CostUSD, keep, why))
}

// recorded is Tick's result once the outcome was written down. A run whose
// outcome could not be recorded is not work done: the caller must not go
// round again and pay for the same session twice.
func recorded(err error) (bool, error) { return err == nil, err }

func (s *Sweeper) context(v *brain.Vault, cfg Settings, x store.SessionInfo, d Digest) (Context, error) {
	folder, mapped := s.Folder(v, x.Project)
	c := Context{Folder: folder, Related: v.RelatedNotes(d.Text, 5)}
	if (!mapped || slices.Contains(cfg.CatchAll, c.Folder)) && s.Maps != nil {
		c.Choices = choices(v, s.Maps(v), c.Folder)
	}
	if n := v.Note("MEMORY.md"); n != nil {
		c.RootIndex = n.Text()
	}
	if c.Folder != "" {
		if n := v.Note(c.Folder + "/MEMORY.md"); n != nil {
			c.ProjectIndex = n.Text()
		}
	}
	st, err := s.State.Read()
	if err != nil {
		return c, err
	}
	for i := len(st.Candidates) - 1; i >= 0; i-- {
		switch x := st.Candidates[i]; x.State {
		case "open", "pending":
			c.Open = append(c.Open, x.Description)
		case "dismissed", "undone":
			if len(c.Dismissed) < 20 {
				c.Dismissed = append(c.Dismissed, x.Description)
			}
		}
	}
	return c, nil
}

// finish records a swept session: "done" when it found something, else
// "dropped" when the model proposed something the checks all threw out,
// else "nothing".
func (s *Sweeper) finish(x store.SessionInfo, file string, end, size int64, now time.Time, model bool, cost float64, keep []*Candidate, why map[string]int) error {
	return s.State.Update(func(st *State) error {
		k := Key(x.Agent, x.ID)
		cur := st.Sessions[k]
		if cur == nil {
			cur = &Session{Agent: x.Agent, ID: x.ID}
			st.Sessions[k] = cur
		}
		cur.File, cur.Offset, cur.Size, cur.SweptAt, cur.Last, cur.Model = file, end, size, now, x.Last, model
		cur.Reason, cur.Attempts, cur.NextTry = "", 0, time.Time{}
		cur.CostUSD += cost
		have := map[string]bool{}
		for _, c := range st.Candidates {
			have[c.ID] = true
		}
		found := len(keep)
		for _, c := range keep {
			if have[c.ID] {
				continue // a dismissed one never comes back
			}
			if like(st.Candidates, c, "undone") != nil {
				// The user took it back once: saying it again is not new.
				found--
				cur.drop("undone")
				continue
			}
			if m := mergeInto(st.Candidates, c); m != nil {
				m.Sessions = append(m.Sessions, c.Session)
				continue
			}
			st.Candidates = append(st.Candidates, c)
		}
		cur.Found += found
		for r, n := range why {
			for range n {
				cur.drop(r)
			}
		}
		switch {
		case cur.Found > 0:
			cur.Status = "done"
		case cur.Dropped > 0:
			cur.Status = "dropped"
		default:
			cur.Status = "nothing"
		}
		return nil
	})
}

// mergeInto is the open or pending candidate that says nearly what c says.
func mergeInto(cs []*Candidate, c *Candidate) *Candidate {
	return like(cs, c, "open", "pending")
}

// like is the candidate in one of states that says nearly what c says.
func like(cs []*Candidate, c *Candidate, states ...string) *Candidate {
	for _, o := range cs {
		if slices.Contains(states, o.State) && brain.Similar(o.Description, c.Description) >= 0.75 {
			return o
		}
	}
	return nil
}

func (s *Sweeper) fail(x store.SessionInfo, file string, prev Session, now time.Time, model bool, cost float64, cause error) error {
	return s.State.Update(func(st *State) error {
		k := Key(x.Agent, x.ID)
		cur := st.Sessions[k]
		if cur == nil {
			cur = &Session{Agent: x.Agent, ID: x.ID, File: file, Offset: prev.Offset}
			st.Sessions[k] = cur
		}
		cur.CostUSD += cost // a failed run costs money too
		cur.Status, cur.Reason, cur.SweptAt, cur.Last, cur.Model = "failed", cause.Error(), now, x.Last, model
		cur.Attempts++
		cur.NextTry = time.Time{}
		if cur.Attempts <= len(backoff) {
			cur.NextTry = now.Add(backoff[cur.Attempts-1])
		}
		return nil
	})
}

// busy records a session its agent was writing while it was read: shown
// as failed with the reason, and tried again after busyRetry without using
// up a backoff step.
func (s *Sweeper) busy(x store.SessionInfo, file string, prev Session, now time.Time, cause error) error {
	return s.State.Update(func(st *State) error {
		k := Key(x.Agent, x.ID)
		cur := st.Sessions[k]
		if cur == nil {
			cur = &Session{Agent: x.Agent, ID: x.ID, File: file, Offset: prev.Offset}
			st.Sessions[k] = cur
		}
		cur.Status, cur.Reason, cur.SweptAt, cur.Last, cur.Model = "failed", cause.Error(), now, x.Last, false
		cur.NextTry = now.Add(busyRetry)
		return nil
	})
}

// keepCost adds what an interrupted run cost to its session, leaving its
// status as it was; a session not yet swept is recorded as queued.
func (s *Sweeper) keepCost(x store.SessionInfo, cost float64) error {
	return s.State.Update(func(st *State) error {
		k := Key(x.Agent, x.ID)
		cur := st.Sessions[k]
		if cur == nil {
			cur = &Session{Agent: x.Agent, ID: x.ID, Status: "queued"}
			st.Sessions[k] = cur
		}
		cur.CostUSD += cost
		return nil
	})
}

// Retry makes a failed session due now.
func (s *Sweeper) Retry(agent, id string) error {
	return s.State.Update(func(st *State) error {
		cur := st.Sessions[Key(agent, id)]
		if cur == nil || cur.Status != "failed" {
			return fmt.Errorf("%s is not a failed sweep", id)
		}
		cur.NextTry = s.Now()
		return nil
	})
}

// Status is the sweep at a glance, and how many unswept sessions are
// within a week of the agents deleting them.
func (s *Sweeper) Status() (Status, error) {
	cfg := s.Settings()
	now := s.Now()
	st, err := s.State.Read()
	if err != nil {
		return Status{}, err
	}
	out := Status{On: cfg.On}
	if cfg.On {
		// Taken here too when it is free, so Status says who sweeps
		// before the first Tick.
		if mine, err := s.sole(); err == nil && !mine {
			out.OtherSweeper = s.otherSweeps()
		}
	}
	s.errMu.Lock()
	out.LastError = s.lastErr
	s.errMu.Unlock()
	for _, x := range st.Sessions {
		switch x.Status {
		case "failed":
			out.Failed++
		case "nothing":
			out.Nothing++
		case "done":
			out.Done++
		case "dropped":
			out.DroppedSessions++
		}
		out.Dropped += x.Dropped
		for r, n := range x.DropReasons {
			if out.DropReasons == nil {
				out.DropReasons = map[string]int{}
			}
			out.DropReasons[r] += n
		}
		out.CostUSD += x.CostUSD
		if x.SweptAt.After(out.Last) {
			out.Last = x.SweptAt
		}
	}
	for _, c := range st.Candidates {
		switch {
		case c.State == "applied" && c.Commit != "": // not "already in": that added nothing
			out.Applied++
		case c.State == "pending" && strings.HasPrefix(c.Reason, "waiting:"):
			out.Waiting++
		}
	}
	ss, err := s.Store.Sessions("", 5000)
	if err != nil {
		return out, err
	}
	for _, x := range ss {
		if cur := st.Sessions[Key(x.Agent, x.ID)]; x.Automated || (!st.Cutoff.IsZero() && x.Last.Before(st.Cutoff)) || (cur != nil && cur.Status != "queued") {
			continue
		}
		out.Queued++
		if cfg.Retention > 0 && now.Sub(x.Last) > cfg.Retention-7*24*time.Hour {
			out.AtRisk++
		}
	}
	return out, nil
}

// maxChoices is how many project folders a catch-all session is offered.
const maxChoices = 40

// choices are the vault's project folders that Claude Code maps to a
// project directory that is there, but for the root and the session's own
// folder, by folder: each with the project's directory and its index's
// first line that names a note as a hint. At most maxChoices.
func choices(v *brain.Vault, maps []brain.Mapping, own string) []Choice {
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	var out []Choice
	for _, m := range maps {
		f := m.Folder
		if f == "." || f == "" || f == own || seen[f] || m.Project == "" || !brain.IsMemory(f+"/MEMORY.md") {
			continue
		}
		if fi, err := os.Stat(m.Project); err != nil || !fi.IsDir() {
			continue
		}
		seen[f] = true
		hint := ""
		if n := v.Note(f + "/MEMORY.md"); n != nil {
			for _, l := range strings.Split(n.Text(), "\n") {
				if l = strings.TrimSpace(l); strings.HasPrefix(l, "- ") {
					hint = l
					break
				}
			}
		}
		if len(hint) > 160 {
			hint = strings.ToValidUTF8(hint[:160], "") + "…"
		}
		proj := m.Project
		if home != "" && (proj == home || strings.HasPrefix(proj, home+"/")) {
			proj = "~" + strings.TrimPrefix(proj, home)
		}
		out = append(out, Choice{Folder: f, Project: proj, Hint: hint})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Folder < out[j].Folder })
	if len(out) > maxChoices {
		out = out[:maxChoices]
	}
	return out
}
