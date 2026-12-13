package analytics

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/corrections"
	"github.com/Andr0id88/hivemind/internal/pricing"
	"github.com/Andr0id88/hivemind/internal/store"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

type DigestRange struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Days int       `json:"days"`
}

func DigestPeriod(day string, week bool, now time.Time) (DigestRange, error) {
	local := now.Location()
	endDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, local).AddDate(0, 0, -1)
	if day != "" {
		parsed, err := time.ParseInLocation("2006-01-02", day, local)
		if err != nil {
			return DigestRange{}, errors.New("day must be YYYY-MM-DD")
		}
		endDay = parsed
	}
	if endDay.After(now) {
		return DigestRange{}, errors.New("day cannot be in the future")
	}
	days := 1
	if week {
		days = 7
	}
	return DigestRange{From: endDay.AddDate(0, 0, 1-days), To: endDay.AddDate(0, 0, 1), Days: days}, nil
}

type DigestGroup struct {
	Project                                 string
	Agent                                   string
	Sessions                                int
	Tokens, CacheReads                      int64
	Cost                                    float64
	PricedCalls, UnpricedCalls, Corrections int
}
type DigestTask struct{ Project, Agent, Title, Event string }
type DigestFile struct {
	Project, Path string
	Writes        int
}

// Digest is deliberately metadata-only. Prompt and command bodies are never
// retained in this structure or passed to its renderer.
type Digest struct {
	Range                DigestRange
	Groups               []DigestGroup
	Tasks                []DigestTask
	Files                []DigestFile
	PriceAsOf, PriceFrom string
}

func BuildDigest(st *store.Store, ts []tasks.Task, period DigestRange, scope string) (Digest, error) {
	if !period.From.Before(period.To) {
		return Digest{}, errors.New("invalid digest period")
	}
	r := Digest{Range: period, PriceAsOf: pricing.Default().AsOf, PriceFrom: pricing.Default().Source}
	in := func(t time.Time) bool { return !t.Before(period.From) && t.Before(period.To) }
	// Worktree paths already recorded by Hivemind map to their main repository.
	repo := func(path string) string {
		best := ""
		result := path
		for _, t := range ts {
			if t.Worktree != "" && projectWithin(path, t.Worktree) && len(t.Worktree) > len(best) {
				best = t.Worktree
				result = t.Repo
			}
		}
		return result
	}
	scope = repo(scope)
	match := func(path string) bool { return scope == "" || projectWithin(path, scope) }
	groups := map[string]*DigestGroup{}
	sessions := map[string]map[string]bool{}
	group := func(path, agentID string) *DigestGroup {
		key := path + "\x00" + agentID
		if groups[key] == nil {
			groups[key] = &DigestGroup{Project: path, Agent: agentID}
			sessions[key] = map[string]bool{}
		}
		return groups[key]
	}
	activity, err := st.ActivityBetween(period.From, period.To)
	if err != nil {
		return r, err
	}
	known := map[string]string{}
	for _, a := range activity {
		if a.Project != "" {
			known[a.Agent+"/"+a.Session] = a.Project
		}
	}
	for _, a := range activity {
		if a.Project == "" {
			a.Project = known[a.Agent+"/"+a.Session]
		}
		path := repo(a.Project)
		if !match(path) {
			continue
		}
		g := group(path, a.Agent)
		if a.Session != "" {
			key := path + "\x00" + a.Agent
			sessions[key][a.Session] = true
			g.Sessions = len(sessions[key])
		}
	}
	usage, err := st.UsageSince(period.From)
	if err != nil {
		return r, err
	}
	for _, u := range usage {
		path := repo(u.Project)
		if !in(u.At) || !match(path) {
			continue
		}
		g := group(path, u.Agent)
		g.Tokens += u.Input + u.Output + u.CacheWrite
		g.CacheReads += u.CacheRead
		if !Costed(u.Agent) {
			continue
		}
		cost, priced := pricing.Default().Cost(u)
		if u.Agent == "claude" && priced {
			g.Cost += cost
			g.PricedCalls++
		} else {
			g.UnpricedCalls++
		}
	}
	prompts, err := st.DigestPrompts(period.From, period.To)
	if err != nil {
		return r, err
	}
	for _, p := range corrections.Each(prompts) {
		path := repo(p.Project)
		if in(p.At) && match(path) {
			group(path, p.Agent).Corrections++
		}
	}
	for _, t := range ts {
		path := repo(t.Repo)
		if !match(path) {
			continue
		}
		if in(t.Created) {
			r.Tasks = append(r.Tasks, DigestTask{path, t.Agent, t.Title, "Started"})
		}
		if t.State == tasks.Merged && in(t.Ended) {
			r.Tasks = append(r.Tasks, DigestTask{path, t.Agent, t.Title, "Merged"})
		}
	}
	writes, err := st.WritesBetween(period.From, period.To)
	if err != nil {
		return r, err
	}
	paths := []string{}
	for _, g := range groups {
		if g.Project != "" {
			paths = append(paths, g.Project)
		}
	}
	for _, t := range ts {
		if t.Repo != "" {
			paths = append(paths, t.Repo)
		}
	}
	files := map[string]*DigestFile{}
	for _, w := range writes {
		path := w.Path
		longest := ""
		for _, t := range ts {
			if t.Worktree != "" && projectWithin(w.Path, t.Worktree) && len(t.Worktree) > len(longest) {
				longest = t.Worktree
				rel, _ := filepath.Rel(t.Worktree, w.Path)
				path = filepath.Join(t.Repo, rel)
			}
		}
		root := ""
		for _, p := range paths {
			if projectWithin(path, p) && len(p) > len(root) {
				root = p
			}
		}
		if !match(root) {
			continue
		}
		display := path
		if root != "" {
			display, _ = filepath.Rel(root, path)
		} else {
			display = filepath.Base(path)
		}
		key := root + "\x00" + display
		if files[key] == nil {
			files[key] = &DigestFile{Project: root, Path: display}
		}
		files[key].Writes++
	}
	for _, g := range groups {
		r.Groups = append(r.Groups, *g)
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		a, b := r.Groups[i], r.Groups[j]
		if a.Project != b.Project {
			return a.Project < b.Project
		}
		return a.Agent < b.Agent
	})
	for _, f := range files {
		r.Files = append(r.Files, *f)
	}
	sort.Slice(r.Files, func(i, j int) bool {
		a, b := r.Files[i], r.Files[j]
		if a.Writes != b.Writes {
			return a.Writes > b.Writes
		}
		return a.Project+a.Path < b.Project+b.Path
	})
	if len(r.Files) > 15 {
		r.Files = r.Files[:15]
	}
	sort.Slice(r.Tasks, func(i, j int) bool {
		a, b := r.Tasks[i], r.Tasks[j]
		return a.Project+a.Event+a.Title < b.Project+b.Event+b.Title
	})
	return r, nil
}
func projectWithin(path, scope string) bool {
	return path == scope || strings.HasPrefix(path, strings.TrimRight(scope, "/")+"/")
}
func digestCell(s string) string {
	return strings.NewReplacer("|", "\\|", "\n", " ", "\r", " ", "`", "'").Replace(s)
}
func DigestMarkdown(r Digest) string {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	label := "daily"
	if r.Range.Days > 1 {
		label = "weekly"
	}
	w("# Hivemind %s digest\n\n%s through %s (%s).\n\n", label, r.Range.From.Format("2006-01-02"), r.Range.To.AddDate(0, 0, -1).Format("2006-01-02"), r.Range.From.Location())
	w("Recorded local activity only. Sessions count distinct agent sessions active during this period. Tokens include input, output and cache writes; cache reads are separate.\n\n")
	paths := []string{}
	for _, g := range r.Groups {
		if g.Project != "" {
			paths = append(paths, g.Project)
		}
	}
	for _, t := range r.Tasks {
		if t.Project != "" {
			paths = append(paths, t.Project)
		}
	}
	names := func(p string) string {
		if p == "" {
			return "Unknown repository"
		}
		return digestCell(Label(p, uniquePaths(paths)))
	}
	w("## Sessions and usage\n\n| Repository | Agent | Sessions | Tokens | Cache reads | Claude API-equivalent | Corrections |\n|---|---|---:|---:|---:|---:|---:|\n")
	for _, g := range r.Groups {
		cost := "Not priced"
		if !Costed(g.Agent) {
			cost = ""
		} else if g.Agent == "claude" && g.PricedCalls > 0 {
			cost = fmt.Sprintf("$%.2f", g.Cost)
			if g.UnpricedCalls > 0 {
				cost += " + unpriced calls"
			}
		}
		w("| %s | %s | %d | %d | %d | %s | %d |\n", names(g.Project), digestCell(agent.DisplayName(g.Agent)), g.Sessions, g.Tokens, g.CacheReads, cost, g.Corrections)
	}
	if len(r.Groups) == 0 {
		w("\nNo indexed session activity in this period.\n")
	}
	w("\nAPI-equivalent estimates use the bundled Claude price table dated %s, not subscription charges. Codex, Copilot and unknown models have no inferred cost.\n", r.PriceAsOf)
	w("\n## Tasks\n\n")
	started, merged := 0, 0
	for _, t := range r.Tasks {
		if t.Event == "Started" {
			started++
		} else {
			merged++
		}
	}
	w("%d started · %d merged.\n\n", started, merged)
	for _, t := range r.Tasks {
		title := t.Title
		if title == "" {
			title = "Untitled task"
		}
		w("- %s: %s · %s · %s\n", t.Event, digestCell(title), names(t.Project), digestCell(agent.DisplayName(t.Agent)))
	}
	w("\n## Files changed most\n\n| Repository | File | Recorded writes |\n|---|---|---:|\n")
	for _, f := range r.Files {
		w("| %s | %s | %d |\n", names(f.Project), digestCell(f.Path), f.Writes)
	}
	if len(r.Files) == 0 {
		w("\nNo indexed file writes in this period.\n")
	}
	w("\nCorrections are detected follow-up corrections, counted without their text. File counts are recorded write operations, not changed lines or commits; failed/refused Claude and Codex writes are excluded by ingestion, while Copilot writes may be incomplete. Only the top 15 files are shown. Repository names come from recorded directories and known task worktrees.\n\nPrices: %s\n", r.PriceFrom)
	return b.String()
}
func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}
