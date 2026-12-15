// Command hive is Hivemind's command line: the same overview, sessions and
// analytics the app shows, as text or JSON, and the statusline tap.
// `hive help` lists the commands; every one has --help with examples.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/analytics"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/paste"
	"github.com/Andr0id88/hivemind/internal/quota"
	"github.com/Andr0id88/hivemind/internal/tap"
	"github.com/Andr0id88/hivemind/internal/update"
	"github.com/Andr0id88/hivemind/internal/version"
)

// The table. Order is the order `hive help` lists them in.
var commands []*command

func init() {
	commands = []*command{
		{Name: "checkpoint", Summary: "Private automatic-checkpoint hook protocol for reviewed task sessions", Sub: []*command{
			{Name: "protocol", Summary: "Print the supported checkpoint hook protocol", Examples: []string{"hive checkpoint protocol"}, Setup: setupCheckpointProtocol},
			{Name: "hook", Summary: "Capture a reviewed session checkpoint; failure blocks its prompt", Examples: []string{"hive checkpoint hook --help"}, Setup: setupCheckpointHook},
		}},
		{Name: "sync", Summary: "Sync enabled shared instructions; optionally keep watching in the background", Examples: []string{"hive sync", "hive sync --watch", "hive sync --json"}, Setup: setupSync},
		{Name: "team", Args: "<task>", Summary: "Start a lead and two specialists in one tmux window (spends quota)",
			Examples: []string{"hive team --dir ~/repo/app build a keyboard-first project picker", "hive team --lead codex --review codex --experience codex --role2 testing fix intermittent reconnect failures"},
			Setup:    setupTeam},
		{Name: "status", Aliases: []string{"st", "quota"}, Summary: "Quota and today's usage for every agent",
			Examples: []string{"hive status", "hive status --json | jq '.agents[] | {id, windows}'", "hive status --rebuild",
				"set -g status-right '#(hive status --tmux) %H:%M'  # in ~/.tmux.conf"},
			Setup: setupStatus},
		{Name: "pick", Aliases: []string{"p"}, Args: "[query]", Summary: "Pick any agent's session with fzf and resume it in its directory",
			Examples: []string{"hive pick", "hive pick tap --agent codex", "hive pick --repo . --print"},
			Setup:    setupPick},
		{Name: "sessions", Aliases: []string{"s"}, Summary: "Every agent's sessions, and every prompt you typed in them",
			Sub: []*command{
				{Name: "list", Aliases: []string{"ls"}, Summary: "Sessions, most recently active first",
					Examples: []string{"hive sessions", "hive sessions list --agent codex --limit 20", "hive sessions list --json | jq -r '.[].project' | sort -u"},
					Setup:    setupSessionsList},
				{Name: "search", Aliases: []string{"find", "f"}, Args: "<query>", Summary: "Fuzzy-search every prompt (fzf syntax: 'exact ^prefix !not)",
					Examples: []string{"hive sessions search kubectl delete", "hive s f \"'helm upgrade\" --agent claude",
						"hive s f tap --json | jq -r '.[] | \"\\(.agent) \\(.session)\"' | fzf"},
					Setup: setupSessionsSearch},
				{Name: "show", Aliases: []string{"get"}, Args: "<agent> <session>", Summary: "One session's prompts and how to resume it",
					Examples: []string{"hive sessions show claude 5f1c…", "hive sessions show codex 0199a… --json"},
					Setup:    setupSessionsShow},
				{Name: "resume", Args: "<agent> <session>", Summary: "Print the shell command that resumes a session",
					Examples: []string{"hive sessions resume claude 5f1c…", "eval \"$(hive sessions resume codex 0199a…)\"",
						"hive sessions list | fzf | awk '{print $1, $2}' | xargs hive sessions resume"},
					Setup: setupSessionsResume},
			}},
		{Name: "task", Summary: "Work in a git worktree of its own, merged back or discarded", Sub: []*command{
			{Name: "list", Aliases: []string{"ls"}, Summary: "Open tasks", Examples: []string{"hive task", "hive task list --all --json"}, Setup: setupTaskList},
			{Name: "start", Args: "<prompt>", Summary: "A new branch and worktree; prints the command that starts the agent there",
				Examples: []string{"hive task start fix the flaky login test", "eval \"$(hive task start --agent codex --repo ~/repo/x add a --dry-run flag)\""},
				Setup:    setupTaskStart},
			{Name: "diff", Args: "<id>", Summary: "What the task changed against where it started", Examples: []string{"hive task diff 74a98c6478a2 | less"}, Setup: setupTaskDiff},
			{Name: "check", Args: "<id>", Summary: "Run the required repository check in its task worktree", Examples: []string{"hive task check 74a98c6478a2"}, Setup: setupTaskCheck},
			{Name: "checks", Args: "<id>", Summary: "Read recorded check evidence without running commands", Examples: []string{"hive task checks 74a98c6478a2 --json"}, Setup: setupTaskChecks},
			{Name: "merge", Args: "<id>", Summary: "Into its base branch: fast-forward or a merge commit, never a force", Examples: []string{"hive task merge 74a98c6478a2"}, Setup: setupTaskMerge},
			{Name: "discard", Args: "<id>", Summary: "Delete its worktree and branch, after listing what that loses", Examples: []string{"hive task discard 74a98c6478a2", "hive task discard 74a98c6478a2 --yes 3f9a0c1d2e4b5a6f"}, Setup: setupTaskDiscard},
		}},
		{Name: "issue", Summary: "Prepare local GitHub issue drafts for review in Workspace → Issues", Sub: []*command{
			{Name: "draft", Summary: "Save an issue draft from an agent session; does not publish to GitHub", Examples: []string{"hive issue draft --repo . --title 'Fix keyboard focus' --body-file /tmp/issue.md", "hive issue draft --title 'Improve project picker' --body-file - --json"}, Setup: setupIssueDraft},
		}},
		{Name: "board", Summary: "The task board: work queued for the agents, dispatched by the app", Sub: []*command{
			{Name: "list", Aliases: []string{"ls"}, Summary: "The board and its state", Examples: []string{"hive board", "hive board list --json"}, Setup: setupBoardList},
			{Name: "add", Args: "<prompt>", Summary: "Queue work; the router picks the agent when it runs, unless pinned",
				Examples: []string{"hive board add fix the flaky login test", "hive board add --agent codex --repo ~/repo/x add a --dry-run flag"}, Setup: setupBoardAdd},
			{Name: "start", Summary: "Start dispatching (spends quota as tasks run)", Examples: []string{"hive board start"}, Setup: setupBoardSwitch(true)},
			{Name: "pause", Summary: "Stop dispatching; running tasks go on", Examples: []string{"hive board pause"}, Setup: setupBoardSwitch(false)},
			{Name: "remove", Args: "<id>", Summary: "Take a queued, failed or done item off", Examples: []string{"hive board remove 3f9a0c1d2e4b"}, Setup: setupBoardRemove},
		}},
		{Name: "prompts", Summary: "Saved prompts: Markdown files with {{blanks}}, in prompts.dir", Sub: []*command{
			{Name: "list", Aliases: []string{"ls"}, Summary: "Each saved prompt, its target and blanks; broken files with the reason",
				Examples: []string{"hive prompts", "hive prompts list --json | jq -r '.[].id'"}, Setup: setupPromptsList},
			{Name: "fill", Args: "<id>", Summary: "Print a prompt with its blanks filled; a blank with no value is an error",
				Examples: []string{"hive prompts fill review-branch --set branch=fix/x", "hive prompts fill debug --set symptom=\"login 500s\" | wl-copy"}, Setup: setupPromptsFill},
		}},
		{Name: "review", Args: "<task id | directory>", Summary: "Have a change reviewed by an agent other than the one that wrote it (spends quota)",
			Examples: []string{"hive review 74a98c6478a2", "hive review . --author claude", "hive review ~/repo/x --agent codex --json | jq -r .output"},
			Setup:    setupReview},
		{Name: "commands", Aliases: []string{"cmds"}, Args: "[query]", Summary: "Every shell command any agent ran: which one, where, when, how it ended (masked)",
			Examples: []string{"hive commands kubectl delete", "hive commands --risky", "hive cmds \"git push\" --agent codex --json | jq -r '.[].dir'",
				"hive commands -- rm -rf        # -- before a query that starts with -"},
			Setup: setupCommands},
		{Name: "council", Args: "<question>", Summary: "Ask every installed agent, read-only and at once, then one compares the answers (spends quota)",
			Examples: []string{"hive council why does the login test flake", "hive council --dir ~/repo/x \"sqlite or bolt for the cache?\" --json | jq -r .synthesis.output"},
			Setup:    setupCouncil},
		{Name: "handover", Summary: "Hand a task to another agent in a pane beside this one, and wait for its result", Sub: []*command{
			{Name: "start", Args: "<task>", Summary: "Brief the partner beside this pane; --wait for its result (spends quota)",
				Examples: []string{"hive handover --to codex \"make three dark background images for the Settings view\" --wait",
					"hive handover --to claude --file internal/x.go \"review x.go for races\" --wait --json | jq .result"},
				Setup: setupHandoverStart},
			{Name: "wait", Args: "<id>", Summary: "Wait again for a handover that timed out", Examples: []string{"hive handover wait h-20261003-182000-1a2b3c4d"}, Setup: setupHandoverWait},
		}},
		{Name: "inbox", Summary: "Running agents that need you: asking permission, or done with their turn",
			Examples: []string{"hive inbox", "hive inbox --all", "hive inbox --json | jq -r '.[] | \"\\(.agent) \\(.why)\"'"},
			Setup:    setupInbox},
		{Name: "digest", Summary: "Local daily or weekly standup Markdown, without prompt text", Examples: []string{"hive digest", "hive digest --day 2026-10-01", "hive digest --week > standup.md"}, Setup: setupDigest},
		{Name: "report", Summary: "Where the tokens went, as markdown or JSON",
			Examples: []string{"hive report", "hive report --days 30 --out ~/tokens.md", "hive report --json | jq .total"},
			Setup:    setupReport},
		{Name: "route", Summary: "Which agent has the most room left, and why (what Workspace tools choose automatically)",
			Examples: []string{"hive route", "agent=$(hive route --json | jq -r .agent)", "hive route --for \"fix the flaky login test\" --repo ~/repo/x"},
			Setup:    setupRoute},
		{Name: "tap", Summary: "Record Claude Code's quota from its statusline", Sub: []*command{
			{Name: "status", Summary: "Whether the tap is on, and what it is chained in front of",
				Examples: []string{"hive tap", "hive tap status --json"}, Setup: setupTapStatus},
			{Name: "enable", Summary: "Chain the recorder in front of your statusline; it looks the same afterwards",
				Examples: []string{"hive tap enable"}, Setup: setupTap("enable")},
			{Name: "disable", Summary: "Put the original statusline command back, exactly",
				Examples: []string{"hive tap disable"}, Setup: setupTap("disable")},
		}},
		{Name: "hook", Summary: "Opt in to exact Claude notification state; preserve existing hooks", Sub: []*command{
			{Name: "status", Summary: "Inspect the notification integration without changing settings", Examples: []string{"hive hook status --json"}, Setup: setupHookStatus},
			{Name: "enable", Summary: "Add notification and progress hooks, with backups", Examples: []string{"hive hook enable"}, Setup: setupHook("enable")},
			{Name: "disable", Summary: "Remove only unchanged Hivemind notification hooks", Examples: []string{"hive hook disable"}, Setup: setupHook("disable")},
			{Name: "record", Summary: "Record a bounded session state from hook input, without message text", Examples: []string{"hive hook record < notification.json"}, Setup: setupHookRecord},
		}},
		{Name: "paste", Summary: "Save the image on the clipboard for an agent and print its path",
			Examples: []string{"hive paste", "claude \"what is wrong in $(hive paste)\"", "hive paste --clear"},
			Setup:    setupPaste},
		{Name: "preview", Args: "<file>...", Summary: "View local images, Markdown, text, logs, diffs and source files in Hivemind. Pick images with --pick --wait",
			Examples: []string{"hive preview /tmp/screenshot.png", "hive preview notes/design.md app.log main.go", "hive preview --pick --wait out/*.png"},
			Setup:    setupPreview},
		{Name: "update", Summary: "Update hive and hivemind to the newest release",
			Examples: []string{"hive update --check", "hive update"}, Setup: setupUpdate},
		{Name: "completion", Args: "bash|zsh", Summary: "Shell completion, session ids included",
			Examples: []string{"source <(hive completion bash)        # in ~/.bashrc", "source <(hive completion zsh)         # in ~/.zshrc"},
			Setup:    setupCompletion},
		{Name: "version", Summary: "The version of this hive", Examples: []string{"hive version", "hive version --json"}, Setup: setupVersion},
		{Name: "help", Args: "[command]", Summary: "This list, or one command's help", Examples: []string{"hive help", "hive help sessions search"},
			Setup: setupHelp},
		{Name: "ingest", Hidden: true, Args: "claude", Summary: "Run by the statusline; reads stdin", Setup: setupIngest},
		{Name: "__complete", Hidden: true, Summary: "What the completion scripts ask", Setup: setupComplete},
	}
}

func jsonFlag(fs *flag.FlagSet) *bool {
	return fs.Bool("json", false, "print JSON, for jq and scripts")
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func setupStatus(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	rebuild := fs.Bool("rebuild", false, "delete the cache and rescan everything")
	noProbe := fs.Bool("no-probe", false, "skip asking each binary for its version")
	line := fs.Bool("line", false, "one short line for a status bar, from the cache as it is (never scans)")
	tmux := fs.Bool("tmux", false, "--line with tmux colours, for status-right")
	return func(c *call) error {
		if len(c.args) > 0 {
			return usagef("status takes no arguments")
		}
		if *line || *tmux {
			if *rebuild || *asJSON {
				return usagef("--line and --tmux take no other flags")
			}
			return statusLine(c, *tmux)
		}
		h, err := overview.Open(c.paths)
		if err != nil {
			return err
		}
		defer h.Close()
		if *rebuild {
			if err := h.Rebuild(); err != nil {
				return err
			}
		}
		ctx := context.Background()
		rep := h.Scanner.Scan(ctx)
		var probes map[string]agent.Probe
		if !*noProbe {
			probes = h.Probe(ctx)
		}
		ov, err := h.Build(ctx, time.Now(), probes, &rep)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, ov)
		}
		printText(c, ov, probes != nil)
		return nil
	}
}

// probed says whether the binaries were looked for; without it, "not found"
// would be a claim nobody checked.
func printText(c *call, ov overview.Overview, probed bool) {
	now := ov.GeneratedAt
	w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
	for _, a := range ov.Agents {
		head := c.color.bold(a.Name)
		if a.Version != "" {
			head += "  " + a.Version
		}
		if a.Plan != "" {
			head += "  (" + a.Plan + ")"
		}
		if probed && !a.Found {
			head += "  " + c.color.dim("not found")
		}
		fmt.Fprintln(w, head)
		if len(a.Windows) == 0 {
			hint := "no quota observed yet"
			if a.QuotaReason != "" {
				hint = a.QuotaReason
			} else if a.ID == "claude" && !ov.TapEnabled {
				hint += " (run: hive tap enable)"
			}
			fmt.Fprintf(w, "  %s\n", c.color.dim(hint))
		}
		for _, win := range a.Windows {
			fmt.Fprintf(w, "  %s\t%s\t%s\t%s\n", win.Label, used(win), resets(win, now), outlook(c, win))
		}
		if a.QuotaReason != "" {
			// No limits to measure against: the turns typed are the usage.
			fmt.Fprintf(w, "  today\t%s tokens\t%s\t%s\n", human(a.Today.Tokens), plural(a.Today.Sessions, "session"), plural(a.Today.Turns, "turn"))
		} else {
			fmt.Fprintf(w, "  today\t%s tokens\t%s\t\n", human(a.Today.Tokens), plural(a.Today.Sessions, "session"))
		}
		if a.Err != "" {
			fmt.Fprintf(w, "  error\t%s\t\t\n", a.Err)
		}
	}
	w.Flush()
}

func plural(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}

func used(w overview.Window) string {
	switch {
	case w.Unlimited:
		return fmt.Sprintf("unlimited (%d used)", w.Used)
	case w.State == quota.Reset:
		return "reset since last seen"
	}
	s := fmt.Sprintf("%.0f%%", w.UsedPct)
	if w.Limit > 0 {
		s += fmt.Sprintf(" (%d/%d)", w.Used, w.Limit)
	}
	if w.State == quota.Stale {
		s += " as of " + ago(w.ObservedAt)
	}
	return s
}

func resets(w overview.Window, now time.Time) string {
	if w.ResetsAt == nil {
		return ""
	}
	d := w.ResetsAt.Sub(now)
	if d <= 0 {
		if -d > 6*24*time.Hour { // a weekday alone would read as this week
			return "reset " + w.ResetsAt.Local().Format("2 Jan")
		}
		return "reset " + w.ResetsAt.Local().Format("Mon 15:04")
	}
	return "resets in " + dur(d)
}

// The outlook is the last column, so its colour cannot shift the alignment.
func outlook(c *call, w overview.Window) string {
	f := w.Forecast
	if !f.Enough || f.Exhausts == nil {
		return ""
	}
	if f.BeforeReset {
		return c.color.warn(fmt.Sprintf("! at this pace: limit at %s, %s before reset",
			f.Exhausts.Local().Format("15:04"), dur(w.ResetsAt.Sub(*f.Exhausts))))
	}
	return c.color.ok("ok at this pace")
}

func ago(t time.Time) string {
	d := time.Since(t)
	if d < time.Minute {
		return "just now"
	}
	return dur(d) + " ago"
}

func dur(d time.Duration) string {
	d = d.Round(time.Minute)
	days, h, m := int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, h)
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

func human(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func setupReport(fs *flag.FlagSet) func(*call) error {
	week := fs.Bool("week", false, "the last 7 days (the default)")
	days := fs.Int("days", 7, "how many days back, 1-90")
	out := fs.String("out", "", "write to this file instead of stdout")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if *week {
			*days = 7
		}
		if *days < 1 || *days > 90 {
			return usagef("--days is 1 to 90")
		}
		h, err := overview.Open(c.paths)
		if err != nil {
			return err
		}
		defer h.Close()
		h.Scanner.Scan(context.Background())
		r, err := analytics.Build(h.Store, *days, time.Now())
		if err != nil {
			return err
		}
		var text string
		if *asJSON {
			b, err := json.MarshalIndent(r, "", "  ")
			if err != nil {
				return err
			}
			text = string(b) + "\n"
		} else {
			text = analytics.Markdown(r)
		}
		if *out == "" {
			_, err = io.WriteString(c.out, text)
			return err
		}
		if err := os.WriteFile(*out, []byte(text), 0o600); err != nil {
			return err
		}
		fmt.Fprintln(c.err, "wrote", *out)
		return nil
	}
}

func setupTapStatus(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		st, err := tap.Status(c.paths.Settings, c.paths.TapState)
		if err != nil {
			return err
		}
		running, _ := os.Executable()
		drift := tap.Drift(st, running, version.Version)
		if *asJSON {
			return writeJSON(c.out, map[string]any{"enabled": st.Enabled, "chainedInFrontOf": st.Original, "hive": st.Hive, "shim": st.Shim, "version": st.Version, "drift": drift})
		}
		if st.Enabled {
			fmt.Fprintf(c.out, "%s, chained in front of: %s\n", c.color.ok("enabled"), orNone(st.Original))
			if st.Shim != "" {
				fmt.Fprintf(c.out, "runs the hive on PATH through %s; falls back to %s\n", st.Shim, st.Hive)
			} else if st.Hive != "" {
				fmt.Fprintf(c.out, "runs %s (enabled by hive %s); hive tap enable moves it onto a shim that follows updates\n", st.Hive, orNone(st.Version))
			}
			if drift != "" {
				fmt.Fprintf(c.out, "%s %s Run hive tap enable from this hive to refresh it.\n", c.color.warn("!"), drift)
			}
		} else {
			fmt.Fprintln(c.out, "disabled")
		}
		return nil
	}
}

func setupTap(verb string) func(*flag.FlagSet) func(*call) error {
	return func(fs *flag.FlagSet) func(*call) error {
		return func(c *call) error {
			if verb == "disable" {
				if err := tap.Disable(c.paths.Settings, c.paths.TapState); err != nil {
					return err
				}
				fmt.Fprintln(c.out, "tap disabled; original statusline restored")
				return nil
			}
			self, err := os.Executable()
			if err != nil {
				return err
			}
			if self, err = filepath.EvalSymlinks(self); err != nil {
				return err
			}
			if strings.Contains(self, "go-build") {
				return fmt.Errorf("refusing to point the statusline at a temporary `go run` binary; install hive first")
			}
			if err := tap.Enable(c.paths.Settings, c.paths.TapState, self); err != nil {
				return err
			}
			fmt.Fprintln(c.out, "tap enabled; your statusline is unchanged. Undo with: hive tap disable")
			return nil
		}
	}
}

func orNone(s string) string {
	if s == "" {
		return "(no previous statusline)"
	}
	return s
}

func setupUpdate(fs *flag.FlagSet) func(*call) error {
	check := fs.Bool("check", false, "only say whether a newer release exists")
	force := fs.Bool("force", false, "install even when this version is the newest")
	return func(c *call) error {
		args := []string{}
		if *check {
			args = append(args, "--check")
		}
		if *force {
			args = append(args, "--force")
		}
		if code := update.Command(args, version.Version, c.out); code != 0 {
			return errSilent
		}
		return nil
	}
}

// setupPaste is the terminal's image paste for any terminal: the file goes
// where the app keeps its pastes, private, and is deleted after a day.
func setupPaste(fs *flag.FlagSet) func(*call) error {
	clear := fs.Bool("clear", false, "delete every pasted image instead")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		dir := filepath.Join(c.paths.Data, "pasted")
		if *clear {
			n := paste.Clean(dir, 0, time.Now())
			if *asJSON {
				return writeJSON(c.out, map[string]int{"removed": n})
			}
			fmt.Fprintf(c.out, "removed %s\n", plural(n, "pasted image"))
			return nil
		}
		paste.Clean(dir, paste.MaxAge, time.Now())
		p, _, err := paste.FromClipboard(dir, time.Now())
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, map[string]string{"path": p})
		}
		fmt.Fprintln(c.out, p)
		return nil
	}
}

func setupVersion(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if *asJSON {
			return writeJSON(c.out, map[string]string{"version": version.Version})
		}
		fmt.Fprintln(c.out, "hive", version.Version)
		return nil
	}
}

func setupIngest(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		// Inside the user's statusline: never fail, never print.
		if len(c.args) > 0 && c.args[0] == "claude" {
			tap.Ingest(os.Stdin, c.paths.Tap, time.Now())
		}
		return nil
	}
}
