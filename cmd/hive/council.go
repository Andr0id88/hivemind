package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/council"
	"github.com/Andr0id88/hivemind/internal/overview"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
)

func setupCouncil(fs *flag.FlagSet) func(*call) error {
	dir := fs.String("dir", ".", "where the agents run, read-only")
	synth := fs.String("synth", "", "who writes the synthesis (default: the one with most room)")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		q := strings.TrimSpace(strings.Join(c.args, " "))
		if q == "" {
			return usagef(`ask what? hive council "<question>"`)
		}
		if err := checkAgent(*synth); err != nil {
			return err
		}
		if err := checkHeadless(*synth); err != nil {
			return usagef("%s cannot write the synthesis: %s", agent.DisplayName(*synth), strings.TrimPrefix(err.Error(), "hive: "))
		}
		d, err := filepath.Abs(*dir)
		if err != nil {
			return err
		}
		if st, err := os.Stat(d); err != nil || !st.IsDir() {
			return usagef("%s is not a directory", *dir)
		}
		r := runner(c)
		h, err := overview.Open(c.paths)
		if err != nil {
			return err
		}
		ov, err := h.Build(context.Background(), time.Now(), h.Probe(context.Background()), nil)
		h.Close()
		if err != nil {
			return err
		}
		// The window's Agent menu runs this command too: its council.leave_out
		// and council.include settings apply here as they do there.
		st := settings.New(prefs.Open(filepath.Join(c.paths.Data, "prefs.json")), userconfig.DefaultPath())
		ask, who, why := council.Plan(ov.Agents, r.Available, st.List("council.leave_out"), st.List("council.include"))
		if len(ask) < 2 {
			fmt.Fprintln(c.err, "hive: a council needs two agents or more installed and not left out (Settings, Agents)")
			return errSilent
		}
		if *synth != "" {
			if !r.Available(*synth) {
				fmt.Fprintf(c.err, "hive: %s is not installed, so it cannot write the synthesis\n", agent.DisplayName(*synth))
				return errSilent
			}
			who, why = *synth, "you picked it"
		}
		if who == "" {
			fmt.Fprintln(c.err, "hive: no agent to write the synthesis:", why)
			return errSilent
		}
		names := make([]string, len(ask))
		for i, a := range ask {
			names[i] = agent.DisplayName(a)
		}
		fmt.Fprintf(c.err, "asking %s, then %s writes a synthesis: %d runs, read-only, each spends quota (%s; Ctrl-C stops them)…\n",
			strings.Join(names, ", "), agent.DisplayName(who), council.Runs(ask), why)
		cs := council.New(r, c.paths.Data)
		stop := catch()
		defer stop.done()
		cn, err := cs.Start(council.Request{Question: q, Dir: d, Agents: ask, Synth: who, SynthWhy: why})
		if err != nil {
			return err
		}
		stop.on(func() { cs.Cancel(cn.ID) })
		return printCouncil(c, cs.Wait(cn), *asJSON)
	}
}

// printCouncil writes the answers and the synthesis; it fails when there is
// no finished synthesis, with --json too, so a script can tell.
func printCouncil(c *call, v council.View, asJSON bool) error {
	ok := v.Synthesis.RunID != "" && v.Status == "done"
	if asJSON {
		if err := writeJSON(c.out, v); err != nil || ok {
			return err
		}
		return errSilent
	}
	{
		for _, s := range v.Seats {
			fmt.Fprintf(c.out, "## %s (%s)\n\n%s\n\n", agent.DisplayName(s.Agent), s.Status, strings.TrimSpace(s.Output+"\n"+s.Error))
		}
		if v.Synthesis.RunID == "" {
			fmt.Fprintln(c.err, "hive: no synthesis:", v.Note)
			return errSilent
		}
		fmt.Fprintf(c.out, "## Synthesis by %s\n\n%s\n", agent.DisplayName(v.Synthesis.Agent), strings.TrimSpace(v.Synthesis.Output+"\n"+v.Synthesis.Error))
		if !ok {
			if v.Note != "" {
				fmt.Fprintln(c.err, "hive:", v.Note)
			}
			return errSilent
		}
		return nil
	}
}
