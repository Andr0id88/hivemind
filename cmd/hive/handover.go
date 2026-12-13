package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/handover"
	"github.com/Andr0id88/hivemind/internal/launch"
	"github.com/Andr0id88/hivemind/internal/prefs"
	"github.com/Andr0id88/hivemind/internal/settings"
	"github.com/Andr0id88/hivemind/internal/userconfig"
	"github.com/Andr0id88/hivemind/internal/workspace"
)

type stringsFlag []string

func (s *stringsFlag) String() string     { return strings.Join(*s, ",") }
func (s *stringsFlag) Set(v string) error { *s = append(*s, v); return nil }

// inHivemind is whether this runs in a pane of Hivemind's own tmux: a
// handover splits the pane it is called from, and never one of another
// tmux server's.
func inHivemind(ws *workspace.Workspace) bool {
	sock, _, _ := strings.Cut(os.Getenv("TMUX"), ",")
	return os.Getenv("TMUX_PANE") != "" && sock != "" && filepath.Base(sock) == ws.Socket
}

type partnerFile struct {
	Agent        string `json:"agent"`
	Pane         string `json:"pane"`
	Dir          string `json:"dir,omitempty"`          // where the partner works
	Conversation string `json:"conversation,omitempty"` // recorded when it finishes
}

// handoverTargets are the agents that can take a handover: the partner
// writes into the handover directory, which some agents cannot be given.
func handoverTargets() []string {
	var ids []string
	for _, id := range agent.IDs {
		if launch.CheckAddDirs(id) == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

func handoverTargetList() string {
	ids := handoverTargets()
	if len(ids) < 2 {
		return strings.Join(ids, "")
	}
	return strings.Join(ids[:len(ids)-1], ", ") + " or " + ids[len(ids)-1]
}

func setupHandoverStart(fs *flag.FlagSet) func(*call) error {
	to := fs.String("to", "", "the agent to hand over to: "+handoverTargetList())
	model := fs.String("model", "", "its model; empty for its own choice")
	var files stringsFlag
	fs.Var(&files, "file", "a file the partner should look at (repeatable)")
	wait := fs.Bool("wait", false, "wait for the result")
	keep := fs.Bool("keep", false, "leave the partner's pane open when it finishes")
	timeout := fs.Duration("timeout", 60*time.Minute, "how long --wait waits")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		task := strings.TrimSpace(strings.Join(c.args, " "))
		switch {
		case *to == "":
			return usagef("hand over to whom? --to %s", strings.Join(handoverTargets(), "|"))
		case !slices.Contains(agent.IDs, *to):
			return usagef("no agent %q: %s", *to, handoverTargetList())
		case launch.CheckAddDirs(*to) != nil:
			return usagef("%s cannot take a handover: %v; hand over to %s", agent.DisplayName(*to), launch.CheckAddDirs(*to), handoverTargetList())
		case task == "":
			return usagef(`hand over what? hive handover --to %s "<task>"`, *to)
		case *timeout <= 0:
			return usagef("--timeout must be positive")
		}
		ws := workspace.Default()
		if !inHivemind(ws) {
			return usagef("run this from a pane in Hivemind's terminal: the partner opens beside it")
		}
		if !runner(c).Available(*to) {
			return fmt.Errorf("%s is not installed: %w", agent.DisplayName(*to), errNoAgent)
		}
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		abs := make([]string, len(files))
		for i, f := range files {
			if abs[i], err = filepath.Abs(f); err != nil {
				return err
			}
		}
		from := ""
		if os.Getenv("CLAUDECODE") == "1" {
			from = "claude"
		}
		r := handover.Request{From: from, To: *to, Model: *model, Dir: dir, Task: task, Files: abs}
		h, err := handover.Start(filepath.Join(c.paths.Data, "handovers"), r, time.Now())
		if err != nil {
			return err
		}
		st := settings.New(prefs.Open(filepath.Join(c.paths.Data, "prefs.json")), userconfig.DefaultPath())
		pane, err := handover.Open(handover.Place{WS: ws, Pane: os.Getenv("TMUX_PANE"), Opens: st.String("pair.opens"),
			Prompts: filepath.Join(c.paths.Data, "prompts"), PairsBook: filepath.Join(c.paths.Data, "pairs.json")}, r, h)
		if err != nil {
			return err
		}
		partner := partnerFile{Agent: *to, Pane: pane, Dir: dir}
		pf, _ := json.Marshal(partner)
		if err := os.WriteFile(filepath.Join(h.Dir, "partner.json"), pf, 0o600); err != nil {
			return err
		}
		if !*wait {
			res := handover.Result{ID: h.ID, Dir: h.Dir, Agent: *to, Pane: pane, Status: "started", Files: []string{}}
			if *asJSON {
				return writeJSON(c.out, res)
			}
			fmt.Fprintf(c.out, "Handed to %s in pane %s: %s\nWait for it: hive handover wait %s\n", agent.DisplayName(*to), pane, h.Dir, h.ID)
			return nil
		}
		return waitAndReport(c, ws, h, partner, *keep, *timeout, *asJSON)
	}
}

func setupHandoverWait(fs *flag.FlagSet) func(*call) error {
	timeout := fs.Duration("timeout", 60*time.Minute, "how long to wait")
	keep := fs.Bool("keep", false, "leave the partner's pane open when it finishes")
	asJSON := jsonFlag(fs)
	return func(c *call) error {
		if len(c.args) != 1 {
			return usagef("wait for which handover? hive handover wait <id>")
		}
		if *timeout <= 0 {
			return usagef("--timeout must be positive")
		}
		h, err := handover.Load(filepath.Join(c.paths.Data, "handovers"), c.args[0])
		if err != nil {
			return usagef("%v", err)
		}
		b, err := os.ReadFile(filepath.Join(h.Dir, "partner.json"))
		if err != nil {
			return err
		}
		var pf partnerFile
		if err := json.Unmarshal(b, &pf); err != nil {
			return err
		}
		return waitAndReport(c, workspace.Default(), h, pf, *keep, *timeout, *asJSON)
	}
}

func waitAndReport(c *call, ws *workspace.Workspace, h handover.Handover, pf partnerFile, keep bool, timeout time.Duration, asJSON bool) error {
	who, pane := pf.Agent, pf.Pane
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	if !asJSON {
		fmt.Fprintf(c.err, "Waiting for %s in pane %s (Ctrl C stops waiting; it goes on)…\n", agent.DisplayName(who), pane)
	}
	r := handover.Wait(ctx, h, handover.PaneAlive(ws, pane), 2*time.Second)
	r.Agent, r.Pane = who, pane
	// Handovers started before the folder was recorded match in the current
	// folder; that guess is used for matching only, never written back.
	dir := pf.Dir
	if dir == "" {
		dir, _ = os.Getwd()
	}
	if since, err := handover.Started(h); err != nil {
		r.PaneNote = "could not tell when the handover began; pane left open"
	} else {
		settlePane(&r, dir, keep, pf.Conversation, newPaneCloser(c, ws, who, pane, dir, since))
	}
	if err := rememberConversation(h.Dir, pf, r.Conversation); err != nil {
		r.Warning = strings.TrimSpace(r.Warning + " Could not record the conversation in partner.json: " + err.Error())
	}
	if asJSON {
		if err := writeJSON(c.out, r); err != nil {
			return err
		}
	} else {
		printHandover(c, r)
	}
	if r.Status != handover.Done {
		return errSilent
	}
	return nil
}

func printHandover(c *call, r handover.Result) {
	switch r.Status {
	case handover.Done:
		fmt.Fprintf(c.out, "%s finished: %s\n", agent.DisplayName(r.Agent), r.Dir)
	case handover.Closed:
		fmt.Fprintf(c.out, "%s's pane closed before it finished: %s\n", agent.DisplayName(r.Agent), r.Dir)
	case handover.Timeout:
		fmt.Fprintf(c.out, "Still running in pane %s. Wait again: hive handover wait %s\n", r.Pane, r.ID)
	}
	if r.PaneClosed {
		fmt.Fprintf(c.out, "Closed pane %s. Resume: %s\n", r.Pane, r.Resume)
	} else if r.Status == handover.Done && r.PaneNote != "" {
		fmt.Fprintf(c.out, "Pane %s left open: %s\n", r.Pane, r.PaneNote)
	}
	if r.Warning != "" {
		fmt.Fprintln(c.out, c.color.warn(r.Warning))
	}
	if !r.Result.Empty() {
		fmt.Fprintln(c.out, r.Result.Markdown(2))
	}
	for _, f := range r.Files {
		fmt.Fprintln(c.out, f)
	}
}
