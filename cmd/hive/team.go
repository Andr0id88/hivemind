package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Andr0id88/hivemind/internal/shell"
	"github.com/Andr0id88/hivemind/internal/team"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

func setupTeam(fs *flag.FlagSet) func(*call) error {
	dir := fs.String("dir", "", "project directory; default is the current directory")
	lead := fs.String("lead", "claude", "implementation agent: "+handoverTargetList())
	review := fs.String("review", "codex", "first specialist agent")
	experience := fs.String("experience", "claude", "second specialist agent")
	role1 := fs.String("role1", "quality", "first specialist: quality, experience, testing or performance")
	role2 := fs.String("role2", "experience", "second specialist role")
	leadModel := fs.String("lead-model", "", "lead model; empty for agent default")
	reviewModel := fs.String("review-model", "", "first specialist model")
	experienceModel := fs.String("experience-model", "", "second specialist model")
	var specialists stringsFlag
	fs.Var(&specialists, "specialist", "add role=agent or role=agent:model (repeatable; architecture, docs, delivery, testing, performance)")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		goal := strings.TrimSpace(strings.Join(c.args, " "))
		if goal == "" {
			return usagef("give the team a task: hive team [options] <task>")
		}
		d := *dir
		if d == "" {
			var err error
			d, err = os.Getwd()
			if err != nil {
				return err
			}
		}
		ws := workspace.Default()
		l := team.Launcher{WS: ws, Data: c.paths.Data}
		members := []team.Member{
			{Role: "lead", Agent: *lead, Model: *leadModel},
			{Role: *role1, Agent: *review, Model: *reviewModel},
			{Role: *role2, Agent: *experience, Model: *experienceModel},
		}
		for _, spec := range specialists {
			role, who, ok := strings.Cut(spec, "=")
			if !ok || role == "" || who == "" {
				return usagef("--specialist needs role=agent[:model]")
			}
			agent, model, _ := strings.Cut(who, ":")
			members = append(members, team.Member{Role: role, Agent: agent, Model: model})
		}
		t, err := l.Start(team.Request{Dir: d, Goal: goal, Members: members})
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSON(c.out, t)
		}
		fmt.Fprintf(c.out, "Team %s · %s\n", t.ID, t.Dir)
		for _, m := range t.Members {
			fmt.Fprintf(c.out, "  %-12s %-8s %s\n", m.Role, m.Agent, m.Pane)
		}
		fmt.Fprintf(c.out, "Brief and reports: %s\nAttach: %s\n", t.Handoffs, shell.Join([]string{"tmux", "-L", ws.Socket, "attach-session", "-t", ws.Session}))
		if t.Warning != "" {
			fmt.Fprintf(c.err, "Team created with warnings: %s\nInspect its panes before launching another team.\n", t.Warning)
		}
		return nil
	}
}
