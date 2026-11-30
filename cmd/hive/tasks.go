package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

func taskStore(c *call) *tasks.Store { return tasks.Open(c.paths.Data) }

func setupTaskStart(fs *flag.FlagSet) func(*call) error {
	who := fs.String("agent", "claude", "the agent to run it")
	repo := fs.String("repo", "", "a directory in the repository (default: this one)")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if err := checkAgent(*who); err != nil || *who == "" {
			return usagef("--agent is one of %s", strings.Join(agent.IDs, ", "))
		}
		prompt := strings.TrimSpace(strings.Join(c.args, " "))
		if prompt == "" {
			return usagef("what should it do? hive task start <prompt>")
		}
		// Relative to where hive runs, as a shell user means it.
		dir, err := filepath.Abs(*repo)
		if err != nil {
			return err
		}
		home, _ := os.UserHomeDir()
		if strings.HasPrefix(*repo, "~") {
			if dir, err = launch.ResolveDir(*repo, home); err != nil {
				return err
			}
		}
		t, err := taskStore(c).Start(dir, *who, prompt, "")
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, t)
		}
		// The command line that starts the agent in the worktree, for eval
		// or the user's own terminal; the app opens it in its workspace.
		argv := append(launch.InteractiveArgv(*who), launch.FirstPrompt(*who, t.Prompt)...)
		fmt.Fprintf(c.err, "task %s on %s, worktree %s\n", t.ID, t.Branch, t.Worktree)
		fmt.Fprintln(c.out, "cd "+shell.Quote(t.Worktree)+" && "+shell.Join(argv))
		return nil
	}
}

func setupTaskList(fs *flag.FlagSet) func(*call) error {
	all := fs.Bool("all", false, "merged and discarded ones too")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		ts, err := taskStore(c).List()
		if err != nil {
			return err
		}
		var out []tasks.Task
		for _, t := range ts {
			if *all || t.State == tasks.Active || t.Leftover {
				out = append(out, t)
			}
		}
		if *asJSON {
			if out == nil {
				out = []tasks.Task{}
			}
			return writeJSON(c.out, out)
		}
		if len(out) == 0 {
			fmt.Fprintln(c.out, "no tasks (hive task start <prompt>)")
			return nil
		}
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, t := range out {
			state := string(t.State)
			if t.Leftover {
				state += " (worktree or branch left; hive task discard cleans it up)"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", t.ID, t.Agent, t.Branch, state, oneLine(t.Title, 60))
		}
		return w.Flush()
	}
}

func taskID(c *call) (string, error) {
	if len(c.args) != 1 {
		return "", usagef("%s needs a task id (hive task list)", c.path)
	}
	return c.args[0], nil
}

func setupTaskDiff(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		id, err := taskID(c)
		if err != nil {
			return err
		}
		d, err := taskStore(c).Diff(id)
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, d)
		}
		fmt.Fprintf(c.err, "%s, %s%s\n", plural(len(d.Commits), "commit"), plural(len(d.Files), "changed file"), map[bool]string{true: ", uncommitted work", false: ""}[d.Dirty])
		fmt.Fprintln(c.out, d.Patch)
		return nil
	}
}

func setupTaskMerge(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		id, err := taskID(c)
		if err != nil {
			return err
		}
		// The CLI merges what is there when it runs: there is no earlier view to pin to.
		r, err := taskStore(c).Merge(id, "")
		if err != nil {
			return err
		}
		fmt.Fprintf(c.out, "merged (%s) into %s\n", r.How, r.Into)
		return nil
	}
}

func setupTaskDiscard(fs *flag.FlagSet) func(*call) error {
	yes := fs.String("yes", "", "the fingerprint the listing printed: delete exactly that")
	return func(c *call) error {
		id, err := taskID(c)
		if err != nil {
			return err
		}
		s := taskStore(c)
		l, err := s.Losses(id)
		if err != nil {
			return err
		}
		if *yes == "" {
			fmt.Fprintf(c.out, "discarding deletes the worktree and branch, and with them:\n")
			for _, x := range l.Commits {
				fmt.Fprintln(c.out, "  commit   "+x)
			}
			for _, x := range l.Uncommitted {
				fmt.Fprintln(c.out, "  file     "+x)
			}
			for _, x := range l.Ignored {
				fmt.Fprintln(c.out, "  ignored  "+x)
			}
			if len(l.Commits)+len(l.Uncommitted)+len(l.Ignored) == 0 {
				fmt.Fprintln(c.out, "  nothing that is not in its base branch")
			}
			fmt.Fprintf(c.out, "to discard exactly this: hive task discard %s --yes %s\n", id, l.Fingerprint)
			return errSilent
		}
		if err := s.Discard(id, *yes); err != nil {
			return err
		}
		fmt.Fprintln(c.out, "discarded")
		return nil
	}
}
