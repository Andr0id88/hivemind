package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/brain"
	"github.com/Andr0id88/hivemind/internal/brain/commit"
	"github.com/Andr0id88/hivemind/internal/brain/sweep"
	"github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// SweepEvent tells the window the sweep found or changed something.
const SweepEvent = "brain:sweep"

func init() { application.RegisterEvent[struct{}](SweepEvent) }

func (s *BrainService) sweepFile() *sweep.File {
	return &sweep.File{Path: filepath.Join(s.data(), "brain-sweep.json")}
}

// hiveRunner runs an extraction as a claude -p with no tools at all, prompt
// on stdin, in dir: a directory of its own that is emptied before each run,
// so even a tool the flags missed would find nothing to read there. The run
// is ephemeral: its prompt (the whole digest) is not kept, and it is not a
// run the Hive view lists or the notifier tells of.
type hiveRunner struct {
	r     *hive.Runner
	dir   string
	model func() string
	usd   func() float64
}

func (h hiveRunner) Run(ctx context.Context, prompt string) (sweep.Answer, error) {
	if h.r == nil {
		return sweep.Answer{}, errors.New("no runner")
	}
	if err := os.RemoveAll(h.dir); err != nil {
		return sweep.Answer{}, err
	}
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return sweep.Answer{}, err
	}
	// --tools "" takes away every built-in tool; checked by hand on
	// 2026-10-07 that --json-schema still answers in structured_output.
	run, err := h.r.StartWhy(hive.Spec{Agent: "claude", Dir: h.dir, Prompt: prompt, Stdin: true, Model: h.model(), Ephemeral: true,
		Extra: []string{"--tools", "", "--no-session-persistence", "--json-schema", sweep.Schema,
			"--max-budget-usd", strconv.FormatFloat(h.usd(), 'f', 2, 64)}}, "brain sweep")
	if err != nil {
		return sweep.Answer{}, err
	}
	run, err = h.r.Wait(ctx, run.ID)
	if err != nil {
		if ctx.Err() != nil {
			// The app is stopping: stop the paid run too, rather than leave
			// it running with nobody to read its answer. Its cost is lost
			// with it (claude prints the cost only at the end), so 0.
			h.r.Cancel(run.ID)
			return sweep.Answer{}, fmt.Errorf("stopped with the app: %w", ctx.Err())
		}
		return sweep.Answer{CostUSD: run.CostUSD}, err
	}
	if run.Status != hive.Done {
		why := run.Error
		if why == "" {
			why = fmt.Sprintf("the run ended %s (exit %d)", run.Status, run.ExitCode)
		}
		return sweep.Answer{CostUSD: run.CostUSD}, errors.New(why)
	}
	// Amendment 7: without structured_output the run failed; its free text
	// is not parsed instead.
	if b := bytes.TrimSpace(run.Structured); len(b) == 0 || string(b) == "null" {
		return sweep.Answer{CostUSD: run.CostUSD}, errors.New("the answer has no structured output")
	}
	return sweep.Answer{JSON: []byte(run.Structured), CostUSD: run.CostUSD}, nil
}

// retention is Claude Code's cleanupPeriodDays, else its default of 30.
func retention() time.Duration {
	days := 30
	if b, err := os.ReadFile(filepath.Join(agent.ConfigHomes().Claude, "settings.json")); err == nil {
		var s struct {
			Days *int `json:"cleanupPeriodDays"`
		}
		if json.Unmarshal(b, &s) == nil && s.Days != nil && *s.Days > 0 {
			days = *s.Days
		}
	}
	return time.Duration(days) * 24 * time.Hour
}

// sweepSettings is the sweep's part of the settings; off when there are
// none (tests).
func (s *BrainService) sweepSettings() sweep.Settings {
	if s.st == nil {
		return sweep.Settings{CatchAll: catchAll(defaultCatchAll)}
	}
	return sweep.Settings{On: s.st.Bool("brain.sweep"), Idle: time.Duration(s.st.Int("brain.sweep_idle_hours")) * time.Hour,
		PerHour: s.st.Int("brain.sweep_per_hour"), Retention: retention(),
		CatchAll: catchAll(s.st.String("brain.sweep_catchall_folders"))}
}

// defaultCatchAll is brain.sweep_catchall_folders' default: the vault
// root, where sessions started from the home directory land.
const defaultCatchAll = "."

// catchAll is the folders in a brain.sweep_catchall_folders value: split
// on commas, "." for the vault root.
func catchAll(v string) []string {
	out := []string{}
	for _, f := range strings.Split(v, ",") {
		f = strings.Trim(strings.TrimSpace(f), "/")
		switch f {
		case "":
			continue
		case ".":
			f = ""
		}
		if !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

// sweepModel is brain.sweep_model; empty leaves --model out, so Claude
// Code uses its own default model.
func (s *BrainService) sweepModel() string {
	if s.st == nil {
		return ""
	}
	return strings.TrimSpace(s.st.String("brain.sweep_model"))
}

// sweepBudget is brain.sweep_budget_usd, else the schema's default, so
// --max-budget-usd is never dropped or zero.
func (s *BrainService) sweepBudget() float64 {
	if s.st != nil {
		if f := s.st.Float("brain.sweep_budget_usd"); f > 0 {
			return f
		}
	}
	f, _ := settings.Default("brain.sweep_budget_usd").(float64)
	return f
}

func (s *BrainService) newSweeper() *sweep.Sweeper {
	return &sweep.Sweeper{
		State: s.sweepFile(), Store: s.hub.Store,
		Runner: hiveRunner{r: s.runner, dir: filepath.Join(s.data(), "sweep-run"), model: s.sweepModel, usd: s.sweepBudget},
		Vault:  s.open,
		Folder: func(v *brain.Vault, project string) (string, bool) {
			return brain.Where{Maps: s.maps(v), Vault: v, Owner: s.owner}.Folder(project)
		},
		Maps:     s.maps,
		Settings: s.sweepSettings,
		Now:      time.Now,
		// The sweep's writes and a manual accept or undo take turns.
		Lock: &s.accepting,
		// One process sweeps a data dir: another Hivemind sharing it (a dev
		// hivemind-server beside the app) leaves the sweep to this one.
		LockFile: filepath.Join(s.data(), "brain-sweep.lock"),
		// A session swept or a note written: Learn reads the sweep again.
		Changed: func() {
			if app := application.Get(); app != nil {
				app.Event.Emit(SweepEvent, struct{}{})
			}
		},
	}
}

// lazySweeper is the sweeper, made on first use: the methods work before
// ServiceStartup, and in tests that never start the service.
func (s *BrainService) lazySweeper() *sweep.Sweeper {
	s.sweepMu.Lock()
	defer s.sweepMu.Unlock()
	if s.sweeper == nil {
		s.sweeper = s.newSweeper()
	}
	return s.sweeper
}

// ServiceStartup runs the sweep: a look a minute, one session at a time.
// This loop is the only caller of Tick.
func (s *BrainService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	sw := s.lazySweeper()
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		defer sw.Release() // the sweep's lock goes with the app
		var logged string
		for {
			// A session swept: look again at once, as more may be due; the
			// per-hour throttle bounds it. Nothing due, or an error (no
			// vault, say): wait a minute. Tick tells the window itself
			// (Changed), and Status carries its last error; the log gets
			// each error once, not every minute.
			worked, err := sw.Tick(ctx)
			if err != nil && ctx.Err() == nil && err.Error() != logged {
				slog.Warn("brain sweep", "error", err)
			}
			if logged = ""; err != nil {
				logged = err.Error()
			}
			if worked {
				if ctx.Err() == nil {
					continue
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return nil
}

// SweepCard is a sweep candidate as the Learn tab shows it.
type SweepCard struct {
	sweep.Candidate
	Text    string `json:"text"`    // the note as it would be written (new) or the new body (update)
	Title   string `json:"title"`   // the source session's title
	Project string `json:"project"` // the source session's directory
}

// SweepPlan is what accepting a sweep candidate writes, as its preview
// showed it. Body is the text the preview was made of: the whole note for
// a new one, the new body for an update. SweepAccept makes the plan again
// from Body and refuses when the vault is no longer as New or Update saw it.
type SweepPlan struct {
	Body   string            `json:"body"`
	New    *brain.Plan       `json:"new,omitempty"`
	Update *brain.UpdatePlan `json:"update,omitempty"`
}

func (s *BrainService) SweepStatus() (sweep.Status, error) { return s.lazySweeper().Status() }

// SweepCandidates are the open candidates, newest first.
func (s *BrainService) SweepCandidates() ([]SweepCard, error) {
	st, err := s.sweepFile().Read()
	if err != nil {
		return nil, err
	}
	var open []*sweep.Candidate
	for _, c := range st.Candidates {
		if c.State == "open" {
			open = append(open, c)
		}
	}
	out := []SweepCard{}
	if len(open) == 0 {
		return out, nil
	}
	sort.SliceStable(open, func(i, j int) bool { return open[i].Created.After(open[j].Created) })
	v, err := s.open()
	if err != nil {
		return nil, err
	}
	for _, c := range open {
		card := SweepCard{Candidate: *c}
		if c.Action == "new" {
			var related []string
			for _, n := range v.RelatedNotes(c.Description+" "+c.Body, 2) {
				related = append(related, n.Name)
			}
			card.Text = sweep.NoteText(c, c.Created, related)
		} else if n := v.Note(c.Target); c.Converted && n != nil {
			// Added to the note as it is now, so the diff only adds.
			card.Text = sweep.AppendBody(n.Text(), c)
		} else {
			card.Text = sweep.UpdateBody(c)
		}
		out = append(out, s.withSession(card))
	}
	return out, nil
}

// withSession is card with its source session's title and directory.
func (s *BrainService) withSession(card SweepCard) SweepCard {
	if x, ok, err := s.hub.Store.SessionOf(card.Agent, card.Session); err == nil && ok {
		card.Title, card.Project = x.Title, x.Project
	}
	return card
}

// SweepLog is what the sweep wrote to the vault on its own, as the Learn
// tab lists it. Its cards carry no Text: the note is in the vault.
type SweepLog struct {
	// NoGit: the vault is not its own git repository, so the sweep proposes
	// (SweepCandidates) instead of writing.
	NoGit      bool        `json:"noGit"`
	Added      []SweepCard `json:"added"`      // applied and undone, newest first
	Waiting    []SweepCard `json:"waiting"`    // pending, oldest first: held back (the changes in a file it touches could not be saved first), or not yet written
	NotWritten []SweepCard `json:"notWritten"` // failed, newest first
}

// SweepLog is the sweep's log: what it added, what waits, what it could
// not write. SweepCandidates stays the list of open proposals.
func (s *BrainService) SweepLog() (SweepLog, error) {
	st, err := s.sweepFile().Read()
	if err != nil {
		return SweepLog{}, err
	}
	out := SweepLog{Added: []SweepCard{}, Waiting: []SweepCard{}, NotWritten: []SweepCard{}}
	if v, err := s.open(); err == nil {
		_, err := commit.Dirty(v.Root, nil)
		out.NoGit = errors.Is(err, commit.ErrNoGit)
	}
	for _, c := range st.Candidates {
		card := s.withSession(SweepCard{Candidate: *c})
		switch c.State {
		case "applied", "undone":
			out.Added = append(out.Added, card)
		case "pending":
			out.Waiting = append(out.Waiting, card)
		case "failed":
			out.NotWritten = append(out.NotWritten, card)
		}
	}
	sort.SliceStable(out.Added, func(i, j int) bool { return out.Added[i].AppliedAt.After(out.Added[j].AppliedAt) })
	sort.SliceStable(out.Waiting, func(i, j int) bool { return out.Waiting[i].Created.Before(out.Waiting[j].Created) })
	sort.SliceStable(out.NotWritten, func(i, j int) bool { return out.NotWritten[i].Created.After(out.NotWritten[j].Created) })
	return out, nil
}

// SweepFailures are the sessions whose sweep failed, newest first.
func (s *BrainService) SweepFailures() ([]sweep.Session, error) {
	st, err := s.sweepFile().Read()
	if err != nil {
		return nil, err
	}
	out := []sweep.Session{}
	for _, x := range st.Sessions {
		if x.Status == "failed" {
			out = append(out, *x)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].SweptAt.After(out[j].SweptAt) })
	return out, nil
}

// candidate is the open candidate id.
func (s *BrainService) candidate(id string) (*sweep.Candidate, error) {
	st, err := s.sweepFile().Read()
	if err != nil {
		return nil, err
	}
	for _, c := range st.Candidates {
		if c.ID == id {
			if c.State != "open" {
				return nil, fmt.Errorf("this suggestion is %s already", c.State)
			}
			return c, nil
		}
	}
	return nil, errors.New("no such suggestion")
}

// SweepPreview is what accepting a candidate with body (possibly edited)
// writes: a new note with its MEMORY.md line, or an update with its diff.
func (s *BrainService) SweepPreview(id, body string) (SweepPlan, error) {
	c, err := s.candidate(id)
	if err != nil {
		return SweepPlan{}, err
	}
	v, err := s.open()
	if err != nil {
		return SweepPlan{}, err
	}
	p := SweepPlan{Body: body}
	switch c.Action {
	case "new":
		plan, err := v.Preview(sweep.NotePath(c), body)
		if err != nil {
			return SweepPlan{}, err
		}
		p.New = &plan
	case "update":
		up, err := v.PreviewUpdate(c.Target, body, c.BaseHash)
		if err != nil {
			return SweepPlan{}, err
		}
		p.Update = &up
	default:
		return SweepPlan{}, fmt.Errorf("unknown action %q", c.Action)
	}
	return p, nil
}

// SweepAccept writes a previewed candidate and commits it, alone, to the
// vault's git. Nothing the client sends is written as it stands: the plan
// is made again here from p.Body, at the candidate's own path or target,
// and refused unless it is the text the preview showed (p.New.Text or
// p.Update.Text) and, for an update, the note is still the one
// p.Update.Before was taken of. Once the note is
// written the candidate is accepted and the result is no error: a failed
// commit is in Accepted.Error.
func (s *BrainService) SweepAccept(id string, p SweepPlan) (Accepted, error) {
	c, err := s.candidate(id)
	if err != nil {
		return Accepted{}, err
	}
	v, err := s.open()
	if err != nil {
		return Accepted{}, err
	}
	s.accepting.Lock()
	defer s.accepting.Unlock()
	var files []string
	var verb, held string
	switch {
	case c.Action == "new" && p.New != nil:
		want := sweep.NotePath(c)
		if path.Clean(p.New.Path) != want {
			return Accepted{}, fmt.Errorf("this suggestion goes to %s, not %s", want, p.New.Path)
		}
		again, err := v.Preview(want, p.Body)
		if err != nil {
			return Accepted{}, err
		}
		if again.Text != p.New.Text {
			return Accepted{}, errors.New("the note changed since the preview; look again")
		}
		held = unsaved(v.Root, noteFiles(again))
		plan := *p.New
		plan.Path, plan.Text = want, p.Body
		if err := v.Write(plan); err != nil {
			return Accepted{}, err
		}
		files, verb = noteFiles(plan), "add"
	case c.Action == "update" && p.Update != nil:
		up, err := v.PreviewUpdate(c.Target, p.Body, c.BaseHash)
		if err != nil {
			return Accepted{}, err
		}
		if up.Before != p.Update.Before {
			return Accepted{}, fmt.Errorf("%s changed since the preview; look again", c.Target)
		}
		if up.Text != p.Update.Text {
			return Accepted{}, errors.New("the note changed since the preview; look again")
		}
		held = unsaved(v.Root, []string{up.Path})
		if err := v.WriteUpdate(up); err != nil {
			return Accepted{}, err
		}
		files, verb = []string{up.Path}, "update"
	default:
		return Accepted{}, errors.New("the preview does not match this suggestion; look again")
	}
	acc := commitUnlessHeld(v.Root, files, held, fmt.Sprintf("brain: %s %s (session %s)", verb, c.Slug, short(c.Session)))
	err = s.sweepFile().Update(func(st *sweep.State) error {
		for _, x := range st.Candidates {
			if x.ID == id {
				x.State, x.Commit = "accepted", acc.Commit
			}
		}
		return nil
	})
	if err != nil {
		acc.Error = join(acc.Error, "the note is written, but it could not be marked accepted: "+err.Error())
	}
	return acc, nil
}

// SweepDismiss turns candidates down for good.
func (s *BrainService) SweepDismiss(ids []string) error {
	drop := map[string]bool{}
	for _, id := range ids {
		drop[id] = true
	}
	return s.sweepFile().Update(func(st *sweep.State) error {
		for _, c := range st.Candidates {
			if drop[c.ID] && c.State == "open" {
				c.State = "dismissed"
			}
		}
		return nil
	})
}

// SweepRetry makes a failed session due now; the sweep loop picks it up.
func (s *BrainService) SweepRetry(agent, id string) error { return s.lazySweeper().Retry(agent, id) }

// Undo takes back one of the app's vault commits, as a new commit. A sweep
// suggestion accepted by hand opens again; one the sweep wrote on its own
// becomes undone, so it is never written again, and keeps its path and
// commit for the log.
func (s *BrainService) Undo(sha string) error {
	v, err := s.open()
	if err != nil {
		return err
	}
	s.accepting.Lock()
	defer s.accepting.Unlock()
	full, err := commit.Resolve(v.Root, sha)
	if err != nil {
		return err
	}
	if err := commit.Undo(v.Root, full); err != nil {
		return err
	}
	err = s.sweepFile().Update(func(st *sweep.State) error {
		for _, c := range st.Candidates {
			if !sameCommit(c.Commit, full) {
				continue
			}
			switch c.State {
			case "accepted":
				c.State, c.Commit = "open", ""
			case "applied":
				c.State = "undone"
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("undone, but its suggestion could not be marked: %w", err)
	}
	return nil
}

// sameCommit is whether recorded (a full hash, or at least 7 characters
// of one) names the commit whose full hash is full.
func sameCommit(recorded, full string) bool {
	recorded = strings.ToLower(strings.TrimSpace(recorded))
	return len(recorded) >= 7 && strings.HasPrefix(strings.ToLower(full), recorded)
}

// owner is the repository of a Hivemind worktree from its task, also once
// the worktree is removed: dir is the worktree or a directory in it. ""
// for a directory outside Hivemind's worktrees, or one no task names.
func (s *BrainService) owner(dir string) string {
	root := filepath.Join(s.data(), "worktrees")
	rel, err := filepath.Rel(root, filepath.Clean(dir))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	wt := filepath.Join(root, strings.Split(rel, string(filepath.Separator))[0])
	ts, err := tasks.Open(s.data()).List()
	if err != nil {
		return ""
	}
	for _, t := range ts {
		if t.Worktree != "" && filepath.Clean(t.Worktree) == wt && t.Repo != "" {
			return filepath.Clean(t.Repo)
		}
	}
	return ""
}
