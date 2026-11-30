package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	hiverun "github.com/Andr0id88/hivemind/internal/hive"
	"github.com/Andr0id88/hivemind/internal/mcp"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/review"
	"github.com/Andr0id88/hivemind/internal/tasks"
)

// runner is the CLI's Hive runner, as the app builds it: each agent in its
// read-only mode, Copilot's own MCP servers disabled by name.
func runner(c *call) *hiverun.Runner {
	return &hiverun.Runner{Store: filepath.Join(c.paths.Data, "runs"), CopilotServers: func() []string {
		ss, _ := mcp.Read(mcp.HomesOf(agent.ConfigHomes()))
		var out []string
		for _, x := range ss {
			if x.Agent == "copilot" {
				out = append(out, x.Name)
			}
		}
		return out
	}}
}

func setupReview(fs *flag.FlagSet) func(*call) error {
	who := fs.String("agent", "", "the reviewer (default: the one with most room that did not write it)")
	author := fs.String("author", "", "for a directory: the agent that wrote the change")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if len(c.args) != 1 {
			return usagef("review what? hive review <task id | directory>")
		}
		if err := checkHeadless(*who); err != nil {
			return err
		}
		q := review.Request{}
		if t, err := tasks.Open(c.paths.Data).Get(c.args[0]); err == nil {
			d, err := tasks.Open(c.paths.Data).Diff(t.ID)
			if err != nil {
				return err
			}
			text := d.Patch
			if len(d.Untracked) > 0 {
				text += "\n# New files not yet added to git:\n" + strings.Join(d.Untracked, "\n") + "\n"
			}
			q = review.Request{Subject: "task:" + t.ID, Author: t.Agent, Dir: t.Worktree, Purpose: t.Prompt, Diff: text}
		} else {
			dir, err := filepath.Abs(c.args[0])
			if err != nil {
				return err
			}
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				return usagef("%s is neither a task (hive task list) nor a directory", c.args[0])
			}
			// Without the author, the router could pick the agent that wrote it.
			if *author == "" {
				return usagef("which agent wrote the changes in %s? --author %s", dir, strings.Join(agent.IDs, "|"))
			}
			if err := checkAgent(*author); err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if _, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--verify", "-q", "HEAD").Output(); err != nil {
				return fmt.Errorf("%s is not in a git repository with a commit to compare against", dir)
			}
			// The directory's own changes, as the reviewer, running there, sees them.
			out, err := exec.CommandContext(ctx, "git", "-C", dir, "diff", "HEAD", "--relative").Output()
			if err != nil {
				return err
			}
			text := string(out)
			if untracked, _ := exec.CommandContext(ctx, "git", "-C", dir, "ls-files", "--others", "--exclude-standard").Output(); len(strings.TrimSpace(string(untracked))) > 0 {
				text += "\n# New files not yet added to git:\n" + string(untracked)
			}
			q = review.Request{Subject: "dir:" + dir, Author: *author, Dir: dir, Diff: text}
		}
		r := runner(c)
		q.Reviewer = *who
		if q.Reviewer == "" {
			h, err := overview.Open(c.paths)
			if err != nil {
				return err
			}
			ov, err := h.Build(context.Background(), time.Now(), h.Probe(context.Background()), nil)
			h.Close()
			if err != nil {
				return err
			}
			var why string
			if q.Reviewer, why = review.Reviewer(ov.Agents, q.Author, r.Runnable); q.Reviewer == "" {
				fmt.Fprintln(c.err, "hive:", why)
				return errNoAgent
			}
			fmt.Fprintf(c.err, "reviewer: %s: %s\n", agent.DisplayName(q.Reviewer), why)
		}
		rs := review.New(r, c.paths.Data)
		stop := catch()
		defer stop.done()
		rv, err := rs.Start(q)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.err, "reviewing with %s (read-only; this spends its quota; Ctrl-C stops it)…\n", agent.DisplayName(q.Reviewer))
		// Ctrl-C stops the reviewer too: it runs in a process group of its
		// own, and would otherwise go on spending quota after hive exits.
		stop.on(func() { r.Cancel(rv.RunID) })
		v := rs.Wait(rv)
		if *asJSON {
			return writeJSON(c.out, v)
		}
		fmt.Fprintln(c.out, v.Output)
		if v.Error != "" {
			fmt.Fprintln(c.err, "hive:", v.Error)
			return errSilent
		}
		fmt.Fprintf(c.err, "findings saved in %s\n", v.Handoff)
		return nil
	}
}
