package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"text/tabwriter"

	"github.com/Andr0id88/hivemind/internal/board"
)

// The CLI queues and switches; the app's engine dispatches.
func boardEngine(c *call) *board.Engine {
	return board.New(filepath.Join(c.paths.Data, "board.json"), board.Deps{})
}

func setupBoardList(fs *flag.FlagSet) func(*call) error {
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		b, err := boardEngine(c).Get()
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, b)
		}
		state := "paused"
		if b.Started {
			state = "started"
		}
		if b.Stopped != "" {
			state += " (" + b.Stopped + ")"
		}
		fmt.Fprintf(c.err, "board %s, %d at a time; the Hivemind app dispatches\n", state, b.Concurrency)
		w := tabwriter.NewWriter(c.out, 0, 2, 2, ' ', 0)
		for _, it := range b.Items {
			who := it.Agent
			if who == "" {
				who = "auto"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", it.ID, it.State, who, oneLine(it.Prompt, 60), it.Note)
		}
		return w.Flush()
	}
}

func setupBoardAdd(fs *flag.FlagSet) func(*call) error {
	who := fs.String("agent", "", "pin an agent (default: the router chooses when it runs)")
	repo := fs.String("repo", "", "a directory in the repository (default: this one)")
	return func(c *call) error {
		if err := checkAgent(*who); err != nil {
			return err
		}
		prompt := strings.TrimSpace(strings.Join(c.args, " "))
		if prompt == "" {
			return usagef("what should it do? hive board add <prompt>")
		}
		dir, err := filepath.Abs(*repo)
		if err != nil {
			return err
		}
		it, err := boardEngine(c).Add(board.Item{Prompt: prompt, Repo: dir, Agent: *who})
		if err != nil {
			return err
		}
		fmt.Fprintln(c.out, it.ID)
		return nil
	}
}

func setupBoardSwitch(on bool) func(*flag.FlagSet) func(*call) error {
	return func(fs *flag.FlagSet) func(*call) error {
		return func(c *call) error { return boardEngine(c).SetStarted(on) }
	}
}

func setupBoardRemove(fs *flag.FlagSet) func(*call) error {
	return func(c *call) error {
		if len(c.args) != 1 {
			return usagef("remove which? hive board remove <id>")
		}
		return boardEngine(c).Remove(c.args[0])
	}
}
