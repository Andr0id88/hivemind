package main

import (
	"context"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/attention"
	hiverun "github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/live"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/record"
	"github.com/Andr0id88/hivemind/internal/route"
	"github.com/Andr0id88/hivemind/internal/search"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/tasks"
	"github.com/Andr0id88/hivemind/internal/worklist"
)

// openScanned is the store, brought up to date with the agents' files first
// (incrementally: only what changed is read).
func openScanned(c *call) (*overview.Hub, error) {
	h, err := overview.Open(c.paths)
	if err != nil {
		return nil, err
	}
	h.Scanner.Scan(context.Background())
	return h, nil
}

func agentFlag(fs *flag.FlagSet) *string {
	return fs.String("agent", "", "only this agent: "+strings.Join(agent.IDs, ", "))
}

func checkAgent(id string) error {
	if id == "" {
		return nil
	}
	for _, a := range agent.IDs {
		if a == id {
			return nil
		}
	}
	return usagef("no agent %q; the agents are %s", id, strings.Join(agent.IDs, ", "))
}

// agentList names every agent for usage text: "claude, codex or copilot".
func agentList(last string) string {
	ids := agent.IDs
	return strings.Join(ids[:len(ids)-1], ", ") + last + ids[len(ids)-1]
}

type sessionRow struct {
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	Project string    `json:"project"`
	Title   string    `json:"title"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
	Prompts int       `json:"prompts"`
	Fav     bool      `json:"fav"`   // a favourite (the app's), listed first
	Short   bool      `json:"short"` // short or automated; only with --all
}

// Lines start with agent and session id, so `awk '{print $1, $2}'` after
// fzf gives exactly what `hive sessions resume` takes.
func setupSessionsList(fs *flag.FlagSet) func(*call) error {
	who := agentFlag(fs)
	limit := fs.Int("limit", 50, "at most this many, 1-1000")
	all := fs.Bool("all", false, "include short and automated sessions (two prompts or fewer, reviews, Codex's own runs)")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if err := checkAgent(*who); err != nil {
			return err
		}
		if *limit < 1 || *limit > 1000 {
			return usagef("--limit is 1 to 1000")
		}
		h, err := openScanned(c)
		if err != nil {
			return err
		}
		defer h.Close()
		rows, err := h.Store.Sessions(*who, *limit)
		if err != nil {
			return err
		}
		// The app's order: its favourites first, your work, then the short.
		favs := worklist.OpenMarks(filepath.Join(c.paths.Data, "marks.json")).Favs(worklist.SessionFavs)
		lookup := func(a, id string) (store.SessionInfo, bool) { x, ok, _ := h.Store.SessionOf(a, id); return x, ok }
		scope := func(x store.SessionInfo) bool { return *who == "" || x.Agent == *who }
		out := []sessionRow{}
		for _, e := range worklist.Arrange(rows, favs, lookup, scope) {
			if e.Short && !*all {
				continue
			}
			r := e.SessionInfo
			out = append(out, sessionRow{Agent: r.Agent, Session: r.ID, Project: r.Project, Title: r.Title, First: r.First, Last: r.Last, Prompts: r.Prompts, Fav: e.Fav, Short: e.Short})
		}
		if *asJSON {
			return writeJSON(c.out, out)
		}
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, r := range out {
			title := oneLine(r.Title, 70)
			if r.Fav {
				title = "★ " + title
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Agent, r.Session, when(r.Last), plural(r.Prompts, "prompt"), short(r.Project), title)
		}
		return w.Flush()
	}
}

type hitRow struct {
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	Project string    `json:"project"`
	Title   string    `json:"title"`
	At      time.Time `json:"at"`
	Prompt  string    `json:"prompt"`
}

func setupSessionsSearch(fs *flag.FlagSet) func(*call) error {
	who := agentFlag(fs)
	limit := fs.Int("limit", 30, "at most this many, 1-500")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if err := checkAgent(*who); err != nil {
			return err
		}
		q := strings.TrimSpace(strings.Join(c.args, " "))
		if q == "" {
			return usagef("search what? hive sessions search <query>")
		}
		if *limit < 1 || *limit > 500 {
			return usagef("--limit is 1 to 500")
		}
		h, err := openScanned(c)
		if err != nil {
			return err
		}
		defer h.Close()
		rows, err := h.Store.AllPrompts()
		if err != nil {
			return err
		}
		titles, err := h.Store.Titles()
		if err != nil {
			return err
		}
		// The agent filter goes before the search, not after its limit: one
		// busy agent must not crowd another's matches out.
		var items []search.Item
		for _, r := range rows {
			if *who == "" || r.Agent == *who {
				items = append(items, search.Item{Agent: r.Agent, Session: r.Session, Project: r.Project, Title: titles[r.Agent+"/"+r.Session], Text: r.Text, At: r.At})
			}
		}
		var out []hitRow
		for _, hit := range search.New(items).Search(q, *limit) {
			out = append(out, hitRow{Agent: hit.Item.Agent, Session: hit.Item.Session, Project: hit.Item.Project,
				Title: hit.Item.Title, At: hit.Item.At, Prompt: oneLine(hit.Item.Text, 300)})
			if len(out) == *limit {
				break
			}
		}
		if *asJSON {
			if out == nil {
				out = []hitRow{}
			}
			return writeJSON(c.out, out)
		}
		if len(out) == 0 {
			fmt.Fprintln(c.err, "nothing matches")
			return errSilent
		}
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, r := range out {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Agent, r.Session, when(r.At), short(r.Project), oneLine(r.Prompt, 90))
		}
		return w.Flush()
	}
}

type sessionDetail struct {
	sessionRow
	Resume     string       `json:"resume"`
	PromptList []promptLine `json:"promptList"`
}

type promptLine struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

func sessionArgs(c *call) (string, string, error) {
	if len(c.args) != 2 {
		return "", "", usagef("%s needs <agent> <session>", c.path)
	}
	if err := checkAgent(c.args[0]); err != nil {
		return "", "", err
	}
	return c.args[0], c.args[1], nil
}

func loadSession(c *call, cached bool) (sessionDetail, error) {
	a, id, err := sessionArgs(c)
	if err != nil {
		return sessionDetail{}, err
	}
	open := openScanned
	if cached { // the cache as it is, read-only: a preview, run on every cursor move
		open = func(c *call) (*overview.Hub, error) { return overview.OpenReadOnly(c.paths) }
	}
	h, err := open(c)
	if err != nil {
		return sessionDetail{}, err
	}
	defer h.Close()
	ps, err := h.Store.SessionPrompts(a, id)
	if err != nil {
		return sessionDetail{}, err
	}
	if len(ps) == 0 {
		return sessionDetail{}, fmt.Errorf("no %s session %s (hive sessions list --agent %s)", a, id, a)
	}
	titles, _ := h.Store.Titles()
	d := sessionDetail{sessionRow: sessionRow{Agent: a, Session: id, Project: ps[0].Project, Title: titles[a+"/"+id],
		First: ps[0].At, Last: ps[len(ps)-1].At, Prompts: len(ps)}}
	for _, p := range ps {
		d.PromptList = append(d.PromptList, promptLine{At: p.At, Text: p.Text})
	}
	d.Resume = launch.Resume(a, id, d.Project).Shell()
	return d, nil
}

func setupSessionsShow(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	noScan := fs.Bool("no-scan", false, "read the cache as it is, without looking for new sessions first")
	return func(c *call) error {
		d, err := loadSession(c, *noScan)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, d)
		}
		title := d.Title
		if title == "" {
			title = oneLine(d.PromptList[0].Text, 80)
		}
		fmt.Fprintf(c.out, "%s\n%s · %s · %s · last %s\nresume: %s\n\n", c.color.bold(title), d.Agent, d.Project, plural(d.Prompts, "prompt"), when(d.Last), d.Resume)
		for i, p := range d.PromptList {
			fmt.Fprintf(c.out, "%s %s\n%s\n\n", c.color.dim(fmt.Sprintf("#%d", i+1)), c.color.dim(when(p.At)), p.Text)
		}
		return nil
	}
}

func setupSessionsResume(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		d, err := loadSession(c, false)
		if err != nil {
			return err
		}
		fmt.Fprintln(c.out, d.Resume)
		return nil
	}
}

// setupRoute is the router's pick, as Hive's auto uses it; exit 3 when no
// agent is installed, so a script can tell "none" from a failure.
func setupRoute(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	work := fs.String("for", "", "the task it is for: the agents' track record for that kind of work counts too")
	repo := fs.String("repo", ".", "with --for: the repository, for its language")
	return func(c *call) error {
		if *work == "" && *repo != "." {
			return usagef("--repo is for --for: hive route --for \"<the task>\" --repo <dir>")
		}
		h, err := overview.Open(c.paths)
		if err != nil {
			return err
		}
		defer h.Close()
		ctx := context.Background()
		rep := h.Scanner.Scan(ctx)
		ov, err := h.Build(ctx, time.Now(), h.Probe(ctx), &rep)
		if err != nil {
			return err
		}
		found := map[string]bool{}
		for _, a := range ov.Agents {
			found[a.ID] = a.Found
		}
		// As auto picks for a headless run: never an agent without one.
		avail := func(id string) bool { return found[id] && hiverun.Supports(id) }
		d := route.Pick(ov.Agents, avail)
		if *work != "" {
			// As the board picks for a terminal: never one it cannot launch.
			avail := func(id string) bool { return found[id] && launch.Supports(id) }
			ts, err := tasks.Open(c.paths.Data).List()
			if err != nil {
				return err
			}
			since, _ := time.Parse(time.RFC3339Nano, prefs.Open(filepath.Join(c.paths.Data, "prefs.json")).All()["record.since"])
			dir, _ := filepath.Abs(*repo)
			d = route.PickFor(ov.Agents, avail, record.FromTasks(ts, since), route.Work{Kind: record.Kind(*work), Lang: record.RepoLang(dir)})
		}
		if *asJSON {
			if err := writeJSON(c.out, d); err != nil {
				return err
			}
		} else {
			if d.Agent != "" {
				fmt.Fprintln(c.out, c.color.bold(d.Agent))
			}
			fmt.Fprintln(c.out, d.Why)
			w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
			for _, cand := range d.Candidates {
				fmt.Fprintf(w, "  %s\t%s\t%s\n", cand.Agent, cand.TierName, cand.Note)
			}
			w.Flush()
		}
		if d.Agent == "" {
			return errNoAgent
		}
		return nil
	}
}

// when is "14:58" today, "Tue 09:12" this week, else "3 Sep".
func when(t time.Time) string {
	t = t.Local()
	now := time.Now()
	switch {
	case t.Year() == now.Year() && t.YearDay() == now.YearDay():
		return t.Format("15:04")
	case now.Sub(t) < 6*24*time.Hour:
		return t.Format("Mon 15:04")
	}
	return t.Format("2 Jan")
}

// short is a path from the home directory, as a shell prompt shows it.
func short(p string) string {
	if h := agent.ConfigHomes().Home; h != "" && strings.HasPrefix(p, h) {
		return "~" + strings.TrimPrefix(p, h)
	}
	return p
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// setupInbox is the app's inbox: which running agents wait for the user.
// It reads processes and the end of each session's file; nothing is written.
// running is every agent session running now, with what it is doing, from
// the cache as it is: the caller scans first if it needs fresh data.
func running(h *overview.Hub) ([]attention.Item, error) {
	recent, err := h.Store.Sessions("", 200)
	if err != nil {
		return nil, err
	}
	var cands []live.Candidate
	for _, r := range recent {
		cands = append(cands, live.Candidate{Agent: r.Agent, ID: r.ID, Project: r.Project, Last: r.Last})
	}
	return attention.Collect(h.Store, live.Match(live.Scan(), live.Panes(), cands), time.Now(), false, h.Paths.Data), nil
}

func setupInbox(fs *flag.FlagSet) func(*call) error {
	all := fs.Bool("all", false, "every running session, working ones too")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		h, err := openScanned(c)
		if err != nil {
			return err
		}
		defer h.Close()
		items, err := running(h)
		if err != nil {
			return err
		}
		out := []attention.Item{}
		for _, it := range items {
			if *all || it.NeedsYou() {
				out = append(out, it)
			}
		}
		if *asJSON {
			return writeJSON(c.out, out)
		}
		if len(out) == 0 {
			fmt.Fprintln(c.out, "nothing needs you")
			return nil
		}
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, it := range out {
			why := it.Why
			if it.State == attention.Working && it.Activity != "" {
				why = it.Activity
			}
			if !it.Exact && it.State == attention.Permission {
				why += " (no output for a while; a guess)"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", it.Agent, it.Session, ago(it.Since), short(it.Project), why)
		}
		return w.Flush()
	}
}

// checkHeadless is checkAgent for a command that starts a headless run: an
// agent declared without one is refused with the reason, before any work.
func checkHeadless(id string) error {
	if err := checkAgent(id); err != nil || id == "" {
		return err
	}
	if !hiverun.Supports(id) {
		if why := agent.Why(id, agent.CapHeadless); why != "" {
			return usagef("%s", why)
		}
		return usagef("%s has no read-only headless run", agent.DisplayName(id))
	}
	return nil
}
