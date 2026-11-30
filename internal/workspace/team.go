package workspace

import (
	"fmt"
	"strconv"
	"strings"
)

// PrepareTeam makes a new window containing inert placeholders. No agent is
// started until the caller has saved every brief and handoff relationship.
// Failure removes only this new window, never an existing user pane.
func (w *Workspace) PrepareTeam(dir, name string, labels []string) (panes []string, err error) {
	if len(labels) < 2 || len(labels) > 8 {
		return nil, fmt.Errorf("a team needs between two and eight roles")
	}
	first, err := w.RunID(Place{Where: Window, Dir: dir, Name: name, Command: "sleep 86400"})
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = w.DiscardTeam(first)
		}
	}()
	panes = append(panes, first)
	for i := 1; i < len(labels); i++ {
		axis, target := "-h", first
		if i >= 2 {
			axis, target = "-v", panes[1]
		}
		out, e := w.output("split-window", axis, "-t", target, "-c", Literal(dir), "-P", "-F", "#{pane_id}", "sleep 86400")
		if e != nil {
			return nil, e
		}
		panes = append(panes, strings.TrimSpace(out))
		// Rebalance placeholders after each split, so splitting many roles
		// never repeatedly halves the same tiny pane. The final layout keeps
		// the lead on the left and tiles specialists to the right.
		if err = w.run("select-layout", "-t", first, "tiled"); err != nil {
			return nil, err
		}
	}
	width, err := w.output("display-message", "-p", "-t", first, "#{window_width}")
	if err != nil {
		return nil, err
	}
	cols, err := strconv.Atoi(strings.TrimSpace(width))
	if err != nil {
		return nil, err
	}
	for _, args := range [][]string{
		{"set-option", "-w", "-t", first, "automatic-rename", "off"},
		{"set-option", "-w", "-t", first, "main-pane-width", strconv.Itoa(cols * 3 / 5)},
		{"select-layout", "-t", first, "main-vertical"},
		{"set-option", "-w", "-t", first, "pane-border-status", "top"},
		{"set-option", "-w", "-t", first, "pane-border-format", " #{@hivemind_role} "},
		// A CLI launch/auth failure stays visible instead of losing its pane.
		{"set-option", "-w", "-t", first, "remain-on-exit", "on"},
	} {
		if err = w.run(args...); err != nil {
			return nil, err
		}
	}
	for i, pane := range panes {
		if err = w.run("set-option", "-p", "-t", pane, "@hivemind_role", labels[i]); err != nil {
			return nil, err
		}
	}
	return panes, nil
}

// StartTeamPane replaces only a placeholder returned by PrepareTeam.
func (w *Workspace) StartTeamPane(pane, command string) error {
	return w.run("respawn-pane", "-k", "-t", pane, command)
}

// DiscardTeam is only for rolling back a window before any agents start.
func (w *Workspace) DiscardTeam(pane string) error { return w.run("kill-window", "-t", pane) }
